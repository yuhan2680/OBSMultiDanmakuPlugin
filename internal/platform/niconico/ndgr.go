package niconico

import (
	"bufio"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/chat"
	"google.golang.org/protobuf/encoding/protowire"
)

// NDGR wire fields follow the n-air-app/nicolive-comment-protobuf schema
// at ce9ba3c2fcbe4b775247c358dff0d1385b944d2e. Only current segments and
// live messages are consumed. Older backward segments describe an archive.
type field struct {
	data   []byte
	number uint64
	wire   protowire.Type
}
type fields map[protowire.Number]field

func decode(raw []byte) (fields, error) {
	f := make(fields)
	for len(raw) > 0 {
		id, typ, n := protowire.ConsumeTag(raw)
		if n < 0 {
			return nil, errFormat
		}
		raw = raw[n:]
		value := field{wire: typ}
		switch typ {
		case protowire.BytesType:
			value.data, n = protowire.ConsumeBytes(raw)
		case protowire.VarintType:
			value.number, n = protowire.ConsumeVarint(raw)
		default:
			n = protowire.ConsumeFieldValue(id, typ, raw)
		}
		if n < 0 || len(f) >= 128 {
			return nil, errFormat
		}
		f[id] = value
		raw = raw[n:]
	}
	return f, nil
}
func (f field) text() string {
	if !utf8.Valid(f.data) {
		return ""
	}
	return string(f.data)
}

func frames(ctx context.Context, reader io.Reader, visit func([]byte) error) error {
	buf := bufio.NewReader(reader)
	for ctx.Err() == nil {
		n, err := binary.ReadUvarint(buf)
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return errNetwork
		}
		if n > 1<<20 {
			return errFormat
		}
		b := make([]byte, int(n))
		if _, err := io.ReadFull(buf, b); err != nil {
			return errNetwork
		}
		if n != 0 {
			if err := visit(b); err != nil {
				return err
			}
		}
	}
	return ctx.Err()
}

func message(raw []byte, room string, emit func(chat.Event)) error {
	packet, err := decode(raw)
	if err != nil {
		return err
	}
	meta, err := decode(packet[1].data)
	if err != nil {
		return err
	}
	verifiedOrigin := false
	if ref := meta[3].data; ref != nil {
		origin, err := decode(ref)
		if err != nil {
			return err
		}
		source, err := decode(origin[1].data)
		if err != nil {
			return err
		}
		if n := source[1].number; n != 0 && room != "lv"+strconv.FormatUint(n, 10) {
			return nil
		}
		verifiedOrigin = source[1].number != 0
	}
	// Check the origin before processing control frames, too.
	// ChunkedMessage.state -> NicoliveState.program_status -> ProgramStatus.state.
	if v := packet[4].data; v != nil {
		state, err := decode(v)
		if err != nil {
			return err
		}
		status, err := decode(state[9].data)
		if err != nil {
			return err
		}
		if status[1].number == 1 {
			return errEnded
		}
	}
	if packet[2].data == nil {
		return nil
	}
	msg, err := decode(packet[2].data)
	if err != nil {
		return err
	}
	e := chat.Event{Platform: "niconico", RoomID: room, EventID: meta[1].text(), ReceivedAt: time.Now().UTC()}
	stamp, err := decode(meta[2].data)
	if err != nil {
		return err
	}
	if sec := stamp[1].number; sec > 0 && sec <= 253402300799 && stamp[2].number < 1e9 {
		e.PublishedAt = time.Unix(int64(sec), int64(stamp[2].number)).UTC()
	}
	if update := msg[19].data; update != nil {
		if verifiedOrigin && len(msg) == 1 && !e.PublishedAt.IsZero() && e.EventID != "" {
			if id := blockedCommenter(update); id != "" {
				e.AuthorID, e.Clear = id, chat.ClearUserComments
				emit(e)
			}
		}
		return nil
	}
	if err := liveEvent(msg, &e); err != nil {
		return err
	}
	if e.Kind != "" && strings.TrimSpace(e.Text) != "" {
		emit(e)
	}
	return nil
}

// Decode only audience-facing messages. In particular a ranking, moderation
// update or periodic state snapshot is not a new contribution.
func liveEvent(msg fields, e *chat.Event) error {
	var typ protowire.Number
	for _, id := range [...]protowire.Number{1, 20, 8, 9, 7, 23} {
		if msg[id].data != nil {
			typ = id
			break
		}
	}
	if typ == 0 {
		return nil
	}
	data, err := decode(msg[typ].data)
	if err != nil {
		return err
	}
	switch typ {
	case 1, 20:
		e.Kind = "text"
		e.Text = data[1].text()
		e.AuthorName = data[2].text()
		e.AuthorID = data[6].text()
		if e.AuthorID == "" && data[6].data == nil && data[5].number > 0 && data[5].number <= math.MaxInt64 {
			e.AuthorID = strconv.FormatUint(data[5].number, 10)
		}
		if e.AuthorName == "" {
			if e.AuthorID != "" && data[6].data == nil {
				e.AuthorName = e.AuthorID
			} else {
				e.AuthorName = "匿名"
			}
		}
		if data[4].number == 1 {
			e.Badges = "Premium"
		}
	case 8:
		e.Kind = "gift"
		e.Text = data[6].text()
		if m := data[5].text(); m != "" {
			if e.Text != "" {
				e.Text += " · "
			}
			e.Text += m
		}
		if e.Text == "" {
			e.Text = "ギフト"
		}
		e.AuthorName = data[3].text()
		if data[2].number > 0 && data[2].number <= math.MaxInt64 {
			e.AuthorID = strconv.FormatUint(data[2].number, 10)
		}
		if point, ok := data[4]; ok && point.wire == protowire.VarintType && point.number <= math.MaxInt64 {
			e.SourceUnits = fmt.Sprintf("%d pt", point.number)
		}
		if rank := data[7].number; rank > 0 && rank <= math.MaxInt32 {
			e.Badges = fmt.Sprintf("貢献度 %d位", rank)
		}
	case 9:
		return nicoad(data, e)
	case 7:
		switch {
		case data[3].data != nil:
			e.Kind, e.Text = "emotion", data[3].text()
		case data[9].data != nil:
			e.Kind, e.Text = "membership", data[9].text()
		case data[10].data != nil:
			e.Kind, e.Text = "level_up", data[10].text()
		}
	case 23:
		// The broadcaster can hide notifications from the comments list.
		if data[4].number != 1 {
			return nil
		}
		switch data[1].number {
		case 2:
			e.Kind = "emotion"
		case 7:
			e.Kind = "membership"
		case 8:
			e.Kind = "level_up"
		case 9:
			e.Kind = "follow"
		case 10:
			e.Kind = "promotion"
		}
		e.Text = data[2].text()
	}
	return nil
}

func nicoad(data fields, e *chat.Event) error {
	if v := data[2].data; v != nil {
		// V1 only carries a cumulative total. Never attribute it to a viewer.
		ad, err := decode(v)
		if err != nil {
			return err
		}
		e.Kind, e.Text = "promotion", ad[2].text()
		if n, ok := ad[1]; ok && n.wire == protowire.VarintType && n.number <= math.MaxInt32 {
			e.SourceUnits = fmt.Sprintf("合計 %d pt", n.number)
		}
	} else if v := data[1].data; v != nil {
		ad, err := decode(v)
		if err != nil || len(ad[1].data) == 0 {
			return err
		}
		// V0 additionally contains the full ranking and total. Only latest
		// describes this specific contribution.
		latest, err := decode(ad[1].data)
		if err != nil {
			return err
		}
		e.Kind, e.AuthorName, e.Text = "promotion", latest[1].text(), latest[3].text()
		if n, ok := latest[2]; ok && n.wire == protowire.VarintType && n.number <= math.MaxInt32 {
			e.SourceUnits = fmt.Sprintf("%d pt", n.number)
		}
		if e.Text == "" && (e.AuthorName != "" || e.SourceUnits != "") {
			e.Text = "ニコニ広告"
		}
	}
	return nil
}

func readStream(ctx context.Context, client *http.Client, raw string, opened func(), visit func([]byte) error) error {
	ctx, cancel := context.WithTimeout(ctx, 100*time.Second)
	defer cancel()
	reader, err := get(ctx, client, raw)
	if err != nil {
		return err
	}
	defer reader.Close()
	if opened != nil {
		opened()
	}
	return frames(ctx, reader, visit)
}

func follow(ctx context.Context, client *http.Client, room, view string, emit func(chat.Event), state func(string, string)) error {
	ctx, cancel := context.WithCancelCause(ctx)
	var workers sync.WaitGroup
	defer func() { cancel(context.Canceled); workers.Wait() }()
	slots := make(chan struct{}, 2)
	var initial sync.Once
	var mu sync.Mutex
	var moderation commentCutoffs
	publish := func(e chat.Event) {
		mu.Lock()
		defer mu.Unlock()
		if ctx.Err() == nil && moderation.accept(e) {
			emit(e)
		}
	}
	// The view advertises the next segment before the current one completes.
	// Open at most two in parallel; remember recent URIs to ignore overlap.
	var recent [8]string
	pos := 0
	at := "now"
	for ctx.Err() == nil {
		u, err := url.Parse(view)
		if err != nil {
			return errFormat
		}
		q := u.Query()
		q.Set("at", at)
		u.RawQuery = q.Encode()
		next := ""
		err = readStream(ctx, client, u.String(), nil, func(b []byte) error {
			entry, err := decode(b)
			if err != nil {
				return err
			}
			if ready := entry[4].data; ready != nil {
				v, err := decode(ready)
				if err != nil {
					return err
				}
				if v[1].number == 0 {
					return errFormat
				}
				next = strconv.FormatUint(v[1].number, 10)
			}
			if entry[1].data == nil {
				return nil
			}
			seg, err := decode(entry[1].data)
			if err != nil {
				return err
			}
			uri := seg[3].text()
			if !validEndpoint(uri, "https", "/data/segment/") {
				return errFormat
			}
			for _, old := range recent {
				if old == uri {
					return nil
				}
			}
			recent[pos] = uri
			pos = (pos + 1) % len(recent)
			select {
			case slots <- struct{}{}:
			case <-ctx.Done():
				return context.Cause(ctx)
			}
			workers.Go(func() {
				defer func() { <-slots }()
				err := readStream(ctx, client, uri, func() { initial.Do(func() { state("CONNECTED", "Niconico NDGR") }) }, func(raw []byte) error { return message(raw, room, publish) })
				if err != nil {
					cancel(err)
				}
			})
			return nil
		})
		if ctx.Err() != nil {
			return context.Cause(ctx)
		}
		if err != nil {
			return err
		}
		if next == "" {
			workers.Wait()
			if ctx.Err() != nil {
				return context.Cause(ctx)
			}
			return errNetwork
		}
		if strings.EqualFold(next, at) {
			return errNetwork
		}
		at = next
		select {
		case <-ctx.Done():
			return context.Cause(ctx)
		case <-time.After(500 * time.Millisecond):
		}
	}
	return context.Cause(ctx)
}

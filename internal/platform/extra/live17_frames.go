package extra

import (
	"bytes"
	"compress/gzip"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"io"
	"strconv"
	"time"

	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/chat"
)

type frame17 struct {
	Action      *int
	Channel, ID string
	Timestamp   int64
	Error       json.RawMessage
	Messages    []struct {
		ID, Serial string
		Timestamp  int64
		Action     int
		Data       json.RawMessage
	}
}

var digest17 = rand.Text()

func (s session17) messageID(key string) string {
	if key == "" || len(key) > 512 {
		return ""
	}
	mac := hmac.New(sha256.New, []byte(digest17))
	mac.Write([]byte(s.room + "\x00" + strconv.FormatInt(s.begin, 10) + "\x00" + key))
	return hex.EncodeToString(mac.Sum(nil)[:16])
}

// Room events are JSON inside a single gzip member, encoded as base64.
// Bound compressed, expanded and aggregate sizes independently.
func unpack17(raw json.RawMessage, budget *int) (obs17Message, error) {
	var m obs17Message
	var encoded string
	if len(raw) > 384<<10 || json.Unmarshal(raw, &encoded) != nil || encoded == "" || *budget <= 0 {
		return m, protocolError
	}
	compressed, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return m, protocolError
	}
	src := bytes.NewReader(compressed)
	z, err := gzip.NewReader(src)
	if err != nil {
		return m, protocolError
	}
	z.Multistream(false)
	limit := min(256<<10, *budget)
	payload, err := io.ReadAll(io.LimitReader(z, int64(limit)+1))
	closed := z.Close()
	if err != nil || closed != nil || len(payload) > limit || src.Len() != 0 || !viewerDocument(payload) {
		return m, protocolError
	}
	*budget -= len(payload)
	if json.Unmarshal(payload, &m) != nil {
		return obs17Message{}, protocolError
	}
	return m, nil
}

func (s session17) deliver(f frame17, emit Emit) error {
	if f.Channel != s.room || len(f.Messages) > 256 {
		return protocolError
	}
	budget := 2 << 20
	for i, p := range f.Messages {
		stamp := p.Timestamp
		if stamp == 0 {
			stamp = f.Timestamp
		}
		if stamp != 0 && (stamp < s.begin*1000 || stamp > time.Now().Add(2*time.Minute).UnixMilli()) {
			continue
		}
		// Ably deletes identify an earlier message by its serial. Never
		// guess by author, text or the ID of a new message version.
		serial := p.Serial
		if p.Action == 2 {
			if id := s.messageID(serial); id != "" {
				emit(chat.Event{RoomID: s.room, Clear: chat.ClearItem, RelatedID: id})
			}
			continue
		}
		if p.Action != 0 {
			continue
		}
		if serial == "" {
			serial = p.ID
		}
		if serial == "" && f.ID != "" {
			serial = f.ID + ":" + strconv.Itoa(i)
		}
		m, err := unpack17(p.Data, &budget)
		if err != nil {
			return err
		}
		if len(m.RoomID) > 0 && stringOrUint(m.RoomID) != s.room {
			return err17Web
		}
		if m.Type == 5 {
			return chat.ErrEnded
		}
		e := m.event(s.room)
		if e.Kind == "" {
			continue
		}
		if !e.PublishedAt.IsZero() && (e.PublishedAt.Unix() < s.begin || e.PublishedAt.After(time.Now().Add(2*time.Minute))) {
			continue
		}
		e.EventID = s.messageID(serial)
		if e.PublishedAt.IsZero() && stamp > 0 {
			e.PublishedAt = time.UnixMilli(stamp).UTC()
		}
		emit(e)
	}
	return nil
}

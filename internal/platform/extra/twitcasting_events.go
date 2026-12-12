package extra

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/chat"
)

type twitViewer struct {
	ID, Name, ScreenName   string
	IsAnonymous, Anonymous bool
	AnonymousSnake         bool `json:"is_anonymous"`
	Grade                  json.RawMessage
}

type twitEnvelope struct {
	Type       string
	Movie      json.RawMessage `json:"movieId"`
	MovieSnake json.RawMessage `json:"movie_id"`
}

type twitPush struct {
	twitEnvelope
	ID                                 json.RawMessage
	Message, PlainMessage              string
	CreatedAt                          int64
	Author, Sender                     twitViewer
	IsAnonymous, Anonymous, IsPaidGift bool
	AnonymousSnake                     bool `json:"is_anonymous"`
	Item                               struct {
		Name             string
		ShowsSenderInfo  *bool
		ShowsSenderSnake *bool `json:"shows_sender_info"`
	}
}

// encoding/json accepts repeated keys and merges nested objects by
// default. A later field must not override a room or privacy decision.
func twitDocument(raw []byte) bool {
	if !utf8.Valid(raw) {
		return false
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	d.UseNumber()
	if !twitValue(d, 0) {
		return false
	}
	_, err := d.Token()
	return err == io.EOF
}

func twitValue(d *json.Decoder, depth int) bool {
	token, err := d.Token()
	if err != nil || depth > 24 {
		return false
	}
	delim, ok := token.(json.Delim)
	if !ok {
		return true
	}
	if delim != '{' && delim != '[' {
		return false
	}
	seen := map[string]bool{}
	for d.More() {
		if delim == '{' {
			key, err := d.Token()
			name, ok := key.(string)
			if err != nil || !ok || len(name) > 512 || len(seen) >= 512 {
				return false
			}
			name = strings.ToUpper(strings.ToLower(name))
			if seen[name] {
				return false
			}
			seen[name] = true
		}
		if !twitValue(d, depth+1) {
			return false
		}
	}
	_, err = d.Token()
	return err == nil
}

func (b twitBroadcast) handle(raw []byte, emit Emit) bool {
	if len(raw) > 512<<10 {
		return false
	}
	raw = bytes.TrimSpace(raw)
	if len(raw) == 0 || !twitDocument(raw) {
		return false
	}
	if raw[0] == '{' {
		raw = append(append([]byte{'['}, raw...), ']')
	}
	if raw[0] != '[' {
		return false
	}
	reader := json.NewDecoder(bytes.NewReader(raw))
	if _, err := reader.Token(); err != nil {
		return false
	}
	var pending []chat.Event
	for count := 0; reader.More(); count++ {
		if count >= 256 {
			return false
		}
		var data json.RawMessage
		var header twitEnvelope
		if reader.Decode(&data) != nil || len(data) == 0 || data[0] != '{' || json.Unmarshal(data, &header) != nil {
			return false
		}
		for _, claim := range []json.RawMessage{header.Movie, header.MovieSnake} {
			if len(claim) != 0 {
				var n json.Number
				if json.Unmarshal(claim, &n) != nil || n.String() != b.movie {
					return false
				}
			}
		}
		switch header.Type {
		case "end", "movie_end", "disconnect", "error":
			return false
		case "comment", "gift":
			var msg twitPush
			if json.Unmarshal(data, &msg) != nil {
				continue
			}
			if e, ok := b.event(msg); ok {
				pending = append(pending, e)
			}
		}
	}
	for _, e := range pending {
		emit(e)
	}
	return true
}

func (b twitBroadcast) event(msg twitPush) (chat.Event, bool) {
	e := chat.Event{RoomID: b.channel}
	var viewer twitViewer
	switch msg.Type {
	case "comment":
		var n json.Number
		if json.Unmarshal(msg.ID, &n) != nil || !tcID.MatchString(n.String()) {
			return e, false
		}
		e.EventID = b.movie + "/" + n.String()
		e.Kind, e.Text = "text", strings.TrimSpace(msg.Message)
		viewer = msg.Author
	case "gift":
		// Gift IDs are opaque strings. Keep a stable deduplication key without
		// recording the original identifier, images or effect commands.
		var id string
		if json.Unmarshal(msg.ID, &id) != nil || strings.TrimSpace(id) == "" || len(id) > 512 {
			return e, false
		}
		hash := sha256.Sum256([]byte(id))
		e.EventID = fmt.Sprintf("%s/gift/%x", b.movie, hash[:16])
		e.Kind, e.Text = "gift", strings.TrimSpace(msg.Item.Name)
		if e.Text == "" || len(e.Text) > 512 {
			return e, false
		}
		camel, snake := msg.Item.ShowsSenderInfo, msg.Item.ShowsSenderSnake
		if (camel != nil && !*camel) || (snake != nil && !*snake) {
			return e, false
		}
		if camel != nil || snake != nil {
			viewer = msg.Sender
		}
		if msg.IsPaidGift {
			e.SourceUnits = "付费礼物"
		}
		if note := strings.TrimSpace(msg.PlainMessage); note != "" {
			e.Text += " · " + note
		}
	default:
		return e, false
	}
	if e.Text == "" || len(e.Text) > 8192 {
		return e, false
	}
	if msg.IsAnonymous || msg.AnonymousSnake || msg.Anonymous || viewer.IsAnonymous || viewer.AnonymousSnake || viewer.Anonymous ||
		strings.EqualFold(strings.TrimSpace(viewer.ID), "twitcastinguest") || strings.EqualFold(strings.TrimSpace(viewer.ScreenName), "twitcastinguest") {
		e.AuthorName = "匿名"
	} else {
		name := strings.TrimSpace(viewer.Name)
		if name == "" {
			name = strings.TrimSpace(viewer.ScreenName)
		}
		if len(name) <= 512 {
			e.AuthorName = name
		}
		var n json.Number
		if json.Unmarshal(viewer.Grade, &n) == nil {
			if level, err := strconv.ParseUint(n.String(), 10, 16); err == nil && level > 0 {
				e.Badges = "Grade " + strconv.FormatUint(level, 10)
			}
		}
	}
	if msg.CreatedAt > 0 && msg.CreatedAt <= 253402300799999 {
		e.PublishedAt = time.UnixMilli(msg.CreatedAt).UTC()
	}
	return e, true
}

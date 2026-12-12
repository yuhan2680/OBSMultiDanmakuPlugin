package extra

import (
	"bytes"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"strconv"
	"strings"
	"time"

	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/chat"
)

// Match retractions across reconnects without retaining raw account,
// transaction or message identifiers in the shared event buffer.
var picartoKey = rand.Text()

func pmiID(room, kind, value string) string {
	if value == "" || len(value) > 256 {
		return ""
	}
	mac := hmac.New(sha256.New, []byte(picartoKey))
	mac.Write([]byte(room + "\x00" + kind + "\x00" + value))
	return hex.EncodeToString(mac.Sum(nil)[:16])
}

type pmiPublic struct {
	Type      string          `json:"t"`
	LongType  string          `json:"type"`
	Channel   json.RawMessage `json:"c"`
	Paginated json.RawMessage `json:"paginated"`
	Past      json.RawMessage `json:"p"`
	Private   json.RawMessage `json:"private"`
	Locked    json.RawMessage `json:"isPrivate"`
	Hidden    json.RawMessage `json:"hidden"`
	Whisper   json.RawMessage `json:"whisper"`
	IsWhisper json.RawMessage `json:"isWhisper"`
	Direct    json.RawMessage `json:"is_private"`
	History   json.RawMessage `json:"history"`
	IsHistory json.RawMessage `json:"isHistory"`
	Timestamp json.RawMessage `json:"d"`
}

func (c pmiPublic) allows(id, room string) bool {
	return (c.Type == "" || c.LongType == "" || c.Type == c.LongType) &&
		(len(c.Channel) == 0 || stringOrUint(c.Channel) == id || strings.EqualFold(stringOrUint(c.Channel), room)) &&
		!viewerFlag(c.History) && !viewerFlag(c.IsHistory) &&
		!viewerFlag(c.IsWhisper) && !viewerFlag(c.Direct) &&
		!viewerFlag(c.Private) && !viewerFlag(c.Locked) && !viewerFlag(c.Hidden) && !viewerFlag(c.Whisper) && !viewerFlag(c.Paginated) && !viewerFlag(c.Past)
}

func (c pmiPublic) kind() string {
	if c.Type != "" {
		return c.Type
	}
	return c.LongType
}

type pmiLine struct {
	pmiPublic
	ID        json.RawMessage `json:"id"`
	Alt       json.RawMessage `json:"_id"`
	User      json.RawMessage `json:"u"`
	Name      string          `json:"n"`
	Recipient string          `json:"rn"`
	Text      json.RawMessage `json:"m"`
	Tipping   json.RawMessage `json:"v"`
	Chips     json.RawMessage `json:"x"`
	Anonymous json.RawMessage `json:"anonymous"`
	AnonGift  json.RawMessage `json:"ag"`
	Gift      json.RawMessage `json:"sg"`
	Sender    string          `json:"sn"`
	Months    json.RawMessage `json:"md"`
}

func picartoFrame(room, id string, b []byte, emit Emit) error {
	return decodePicartoFrame(room, id, b, 0, emit)
}

// Guests can receive replayed batches and messages from linked rooms.
// Require a channel binding on the public event or its envelope for them.
func decodePicartoFrame(room, id string, b []byte, guestSince int64, emit Emit) error {
	var frame struct {
		pmiPublic
		Message  json.RawMessage `json:"m"`
		Messages json.RawMessage `json:"messages"`
		Success  *bool           `json:"success"`
		Code     string          `json:"code"`
	}
	if !viewerDocument(b) || json.Unmarshal(b, &frame) != nil {
		return protocolError
	}
	if frame.Code == "JWT_TOKEN" || frame.Success != nil && !*frame.Success {
		return picartoAccess
	}
	if guestSince != 0 {
		switch frame.kind() {
		case "stream":
			if !frame.allows(id, room) {
				return picartoGuestAccess
			}
			return guestPicartoStream(room, id, frame.Message, frame.Messages)
		case "error", "denied", "authentication":
			return picartoGuestAccess
		}
	}
	if !frame.allows(id, room) {
		return nil
	}
	kind := frame.kind()
	switch kind {
	case "c", "ct", "ns", "rm", "cm":
	default:
		return nil
	}
	raw := bytes.TrimSpace(frame.Message)
	if len(frame.Messages) > 0 {
		if len(raw) != 0 {
			return protocolError
		}
		raw = bytes.TrimSpace(frame.Messages)
	}
	if len(raw) == 0 {
		return nil
	}
	rows := []json.RawMessage{raw}
	if raw[0] == '[' {
		if json.Unmarshal(raw, &rows) != nil || len(rows) > 200 {
			return protocolError
		}
	}
	for _, item := range rows {
		var line pmiLine
		if len(item) == 0 || item[0] != '{' || json.Unmarshal(item, &line) != nil || !line.allows(id, room) {
			continue
		}
		if guestSince != 0 && !guestPicartoLine(frame.pmiPublic, line.pmiPublic, guestSince) {
			continue
		}
		if e, ok := line.event(room, id, kind); ok {
			emit(e)
		}
	}
	return nil
}

func (l pmiLine) event(room, id, kind string) (chat.Event, bool) {
	key := stringOrUint(l.ID)
	if key == "" {
		key = stringOrUint(l.Alt)
	}
	anon := viewerFlag(l.Anonymous) || viewerFlag(l.AnonGift)
	e := chat.Event{RoomID: room, PublishedAt: time.Now().UTC()}
	t := l.kind()
	if t != "" && t != kind && !(kind == "c" && t == "ct" || kind == "ct" && t == "c") {
		return chat.Event{}, false
	}
	// Moderation comes only from an outer control frame. A nested message
	// must not become a command or a private/system event.
	switch kind {
	case "rm":
		e.Clear = chat.ClearItem
		e.RelatedID = pmiID(room, "m", key)
		return e, e.RelatedID != ""
	case "cm":
		e.Clear = chat.ClearUserComments
		e.AuthorID = pmiID(room, "u", stringOrUint(l.User))
		return e, e.AuthorID != ""
	}
	e.EventID = pmiID(room, "m", key)
	if kind == "ns" {
		if !strings.EqualFold(l.Name, room) || !anon && strings.TrimSpace(l.Sender) == "" {
			return chat.Event{}, false
		}
		e.Kind, e.Text = "subscription", "订阅"
		if viewerFlag(l.Gift) {
			e.Text = "赠送订阅"
		}
		if !anon {
			e.AuthorName = l.Sender
		}
		if months, err := strconv.ParseUint(stringOrUint(l.Months), 10, 16); err == nil && months > 0 {
			e.SourceUnits = strconv.FormatUint(months, 10) + " 个月"
		}
		return e, true
	}
	if l.Recipient != "" && !strings.EqualFold(l.Recipient, room) {
		return chat.Event{}, false
	}
	if !anon {
		e.AuthorName = strings.TrimSpace(l.Name)
		e.AuthorID = pmiID(room, "u", stringOrUint(l.User))
		if stringOrUint(l.User) == id {
			e.Badges = "主播"
		}
	}
	_ = json.Unmarshal(l.Text, &e.Text)
	e.Text = strings.TrimSpace(e.Text)
	if kind == "ct" || t == "ct" || viewerFlag(l.Tipping) {
		n, err := strconv.ParseUint(stringOrUint(l.Chips), 10, 53)
		if err != nil || n == 0 {
			return chat.Event{}, false
		}
		e.SourceUnits = strconv.FormatUint(n, 10) + " Chips"
		e.Kind = "gift"
		if e.Text == "" {
			e.Text = "Chips"
		}
		return e, true
	}
	e.Kind = "text"
	return e, e.Text != "" && (anon || e.AuthorName != "")
}

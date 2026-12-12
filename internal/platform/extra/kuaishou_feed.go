package extra

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/chat"
)

type ksBatch struct {
	cursor string
	delay  time.Duration
	events []chat.Event
}

type ksPageResult struct {
	ksAccess
	Result           json.RawMessage
	LiveStreamID     string
	Cursor           string
	PullCycleSeconds *json.Number
	LiveStreamFeeds  []json.RawMessage
	Data             json.RawMessage
}

type ksComment struct {
	ksAccess
	LiveStreamID, Type, Content                       string
	ID                                                json.RawMessage
	Time                                              json.Number
	Anonymous, IsAnonymous, Hidden, Deleted, Recalled bool
	Author                                            struct {
		UserID                 json.RawMessage
		UserName               string
		Anonymous, IsAnonymous bool
	}
}

var ksCursor = regexp.MustCompile(`^[A-Za-z0-9_+=./:-]{0,512}$`)

// Only decode the documented shape and its JSON string wrappers. A nested
// payload must not be able to turn a denial in its envelope into success.
func ksFeed(raw []byte, channel, stream string) (ksBatch, bool) {
	if len(raw) > 512<<10 {
		return ksBatch{}, false
	}
	var p ksPageResult
	for layer := 0; ; layer++ {
		raw = bytes.TrimSpace(raw)
		if len(raw) == 0 || !viewerDocument(raw) {
			return ksBatch{}, false
		}
		if raw[0] != '"' {
			break
		}
		var value string
		if layer >= 3 || json.Unmarshal(raw, &value) != nil {
			return ksBatch{}, false
		}
		raw = []byte(value)
	}
	if !ksResponse(raw, stream, &p) {
		return ksBatch{}, false
	}
	if p.Data != nil {
		if p.LiveStreamFeeds != nil || p.PullCycleSeconds != nil || p.Cursor != "" {
			return ksBatch{}, false
		}
		data := p.Data
		p = ksPageResult{}
		if !ksResponse(data, stream, &p) || p.Data != nil {
			return ksBatch{}, false
		}
	}
	if p.Result == nil || !ksCursor.MatchString(p.Cursor) || p.LiveStreamFeeds == nil || len(p.LiveStreamFeeds) > 512 {
		return ksBatch{}, false
	}
	b := ksBatch{cursor: p.Cursor, delay: 3 * time.Second}
	if p.PullCycleSeconds != nil {
		n, err := p.PullCycleSeconds.Int64()
		if err != nil || n < 0 || n > 3600 {
			return ksBatch{}, false
		}
		b.delay = time.Duration(max(n, 3)) * time.Second
	}
	for _, entry := range p.LiveStreamFeeds {
		var c ksComment
		if json.Unmarshal(entry, &c) != nil || !c.open() || (c.LiveStreamID != "" && c.LiveStreamID != stream) {
			return ksBatch{}, false
		}
		if e, ok := c.event(channel, stream); ok {
			b.events = append(b.events, e)
		}
	}
	return b, true
}

func ksResponse(raw []byte, stream string, p *ksPageResult) bool {
	return json.Unmarshal(raw, p) == nil && p.open() && (p.LiveStreamID == "" || p.LiveStreamID == stream) &&
		(p.Result == nil || string(p.Result) == "1" || string(p.Result) == `"1"`)
}

func ksIdentifier(raw json.RawMessage) string {
	if len(raw) == 0 || len(raw) > 512 {
		return ""
	}
	if raw[0] == '"' {
		var id string
		if json.Unmarshal(raw, &id) == nil {
			return strings.TrimSpace(id)
		}
	} else if _, err := strconv.ParseUint(string(raw), 10, 64); err == nil {
		return string(raw)
	}
	return ""
}

func (c ksComment) event(channel, stream string) (chat.Event, bool) {
	var e chat.Event
	e.RoomID = channel
	e.Text = strings.TrimSpace(c.Content)
	if e.Text == "" || len(e.Text) > 8192 || c.Hidden || c.Deleted || c.Recalled {
		return e, false
	}
	switch strings.ToLower(c.Type) {
	case "comment":
		e.Kind = "text"
	case "gift":
		// The notice is display text. It gives no verified quantity,
		// payment or currency information.
		e.Kind = "gift"
	default:
		return e, false
	}
	author := ksIdentifier(c.Author.UserID)
	if c.Anonymous || c.IsAnonymous || c.Author.Anonymous || c.Author.IsAnonymous {
		e.AuthorName, author = "匿名", ""
	} else if name := strings.TrimSpace(c.Author.UserName); len(name) <= 512 {
		e.AuthorName = name
	}
	if author == "" {
		author = e.AuthorName
	}
	ts, err := c.Time.Int64()
	if err == nil && ts >= 1_000_000_000_000 && ts <= 253402300799999 {
		e.PublishedAt = time.UnixMilli(ts).UTC()
	}
	// Pages overlap. A timestamped comment often has no provider ID.
	// Keep only a digest in the shared chat deduplicator and exports.
	identity := []string{stream, e.Kind}
	if id := ksIdentifier(c.ID); id != "" {
		identity = append(identity, id)
	} else if !e.PublishedAt.IsZero() {
		identity = append(identity, strconv.FormatInt(ts, 10), author, e.Text)
	} else {
		return e, false
	}
	encoded, _ := json.Marshal(identity)
	sum := sha256.Sum256(encoded)
	e.EventID = "ks/" + hex.EncodeToString(sum[:16])
	return e, true
}

package extra

import (
	"cmp"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/chat"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/rooms"
)

// Deliberately exclude stream keys, followers, subscriptions and other
// account-wide activity. Only the selected stream's public chat is decoded.
type rumbleDocument struct {
	Now  int64        `json:"now"`
	Type string       `json:"type"`
	Live []rumbleLive `json:"livestreams"`
}

type rumblePrivacy struct {
	Private    json.RawMessage `json:"private"`
	IsPrivate  json.RawMessage `json:"is_private"`
	Hidden     json.RawMessage `json:"hidden"`
	Deleted    json.RawMessage `json:"deleted"`
	Limited    json.RawMessage `json:"subscribers_only"`
	Premium    json.RawMessage `json:"premium_only"`
	Visibility string          `json:"visibility"`
}

func (p rumblePrivacy) allows() bool {
	return (p.Visibility == "" || p.Visibility == "public") && !viewerFlag(p.Private) && !viewerFlag(p.IsPrivate) && !viewerFlag(p.Hidden) && !viewerFlag(p.Deleted) && !viewerFlag(p.Limited) && !viewerFlag(p.Premium)
}

type rumbleLive struct {
	rumblePrivacy
	ID      json.RawMessage `json:"id"`
	Created string          `json:"created_on"`
	Live    bool            `json:"is_live"`
	Chat    json.RawMessage `json:"chat"`
}

func (s rumbleLive) room() string {
	if len(s.ID) > 0 && s.ID[0] == '"' {
		var v string
		if json.Unmarshal(s.ID, &v) != nil {
			return ""
		}
		return rooms.RumbleVideoID(v)
	}
	return stringOrUint(s.ID)
}

type rumbleChat struct {
	Latest     rumbleLine   `json:"latest_message"`
	Messages   []rumbleLine `json:"recent_messages"`
	LatestRant rumbleLine   `json:"latest_rant"`
	Rants      []rumbleLine `json:"recent_rants"`
}

type rumbleLine struct {
	rumblePrivacy
	User    string      `json:"username"`
	Badges  []string    `json:"badges"`
	Text    string      `json:"text"`
	Created string      `json:"created_on"`
	Cents   json.Number `json:"amount_cents"`
}

// The official feed has no message IDs. Keep only process-local digests
// across overlapping snapshots, including latest/recent duplicates.
var rumbleSalt = rand.Text()

func rumbleMoney(value json.Number) *chat.Money {
	cents, err := value.Int64()
	if err != nil || cents <= 0 {
		return nil
	}
	return &chat.Money{Decimal: fmt.Sprintf("%d.%02d", cents/100, cents%100), Currency: "USD"}
}

func (m rumbleLine) event(room string, paid bool, from time.Time, now int64) (chat.Event, bool) {
	at, err := time.Parse(time.RFC3339, m.Created)
	name, body := strings.TrimSpace(m.User), strings.TrimSpace(m.Text)
	if err != nil || at.Before(from) || at.Unix() > now+10 || !m.allows() || name == "" || len(name) > 256 || len(body) > 16384 || len(m.Badges) > 32 {
		return chat.Event{}, false
	}
	e := chat.Event{RoomID: room, Kind: "text", AuthorName: name, Text: body, PublishedAt: at.UTC(), Badges: strings.Join(m.Badges, " ")}
	if paid {
		e.Amount = rumbleMoney(m.Cents)
		if e.Amount == nil {
			return chat.Event{}, false
		}
		e.Kind = "super_chat"
		if body == "" {
			e.Text = "Rant"
		}
	} else if body == "" {
		return chat.Event{}, false
	}
	mac := hmac.New(sha256.New, []byte(rumbleSalt))
	encoded, _ := json.Marshal([]string{room, name, body, e.PublishedAt.Format(time.RFC3339Nano)})
	mac.Write(encoded)
	e.EventID = hex.EncodeToString(mac.Sum(nil)[:16])
	return e, true
}

type rumbleCursor struct {
	started time.Time
	floor   int64
	last    int64
	seen    map[string]int64
}

func (c *rumbleCursor) update(d rumbleDocument, room string, emit Emit) error {
	var selected *rumbleLive
	for i := range d.Live {
		if d.Live[i].room() == room {
			if selected != nil {
				return rumbleAccess
			}
			selected = &d.Live[i]
		}
	}
	if selected == nil {
		if len(d.Live) == 0 || !c.started.IsZero() {
			return chat.ErrEnded
		}
		return rumbleAccess
	}
	if !selected.Live {
		return chat.ErrEnded
	}
	at, err := time.Parse(time.RFC3339, selected.Created)
	if err != nil || at.Unix() <= 0 || at.Unix() > d.Now+10 || !selected.allows() {
		return rumbleAccess
	}
	if !c.started.IsZero() && !c.started.Equal(at) {
		return chat.ErrEnded
	}
	var feed rumbleChat
	if d.Now < c.last || len(selected.Chat) == 0 || selected.Chat[0] != '{' || json.Unmarshal(selected.Chat, &feed) != nil || len(feed.Messages) > 50 || len(feed.Rants) > 50 {
		return rumbleAccess
	}
	first := c.started.IsZero()
	if first {
		c.started, c.floor, c.seen = at, d.Now, make(map[string]int64)
	}
	c.last = d.Now
	c.floor = max(c.floor, d.Now-90)
	for id, ts := range c.seen {
		if ts < c.floor {
			delete(c.seen, id)
		}
	}

	// A Rant can also appear in ordinary messages. Prefer the paid entry,
	// and never infer removals just because the 50-item window advanced.
	candidates := make(map[string]chat.Event)
	for _, group := range []struct {
		list []rumbleLine
		paid bool
	}{
		{append(feed.Messages, feed.Latest), false},
		{append(feed.Rants, feed.LatestRant), true},
	} {
		for _, m := range group.list {
			if e, ok := m.event(room, group.paid, c.started, d.Now); ok && e.PublishedAt.Unix() >= c.floor {
				candidates[e.EventID] = e
			}
		}
	}
	events := make([]chat.Event, 0, len(candidates))
	for id, e := range candidates {
		if _, ok := c.seen[id]; ok {
			continue
		}
		if len(c.seen) >= 2048 {
			return rumbleAccess
		}
		c.seen[id] = e.PublishedAt.Unix()
		if !first {
			events = append(events, e)
		}
	}
	slices.SortFunc(events, func(a, b chat.Event) int {
		return cmp.Or(a.PublishedAt.Compare(b.PublishedAt), strings.Compare(a.EventID, b.EventID))
	})
	for _, e := range events {
		emit(e)
	}
	return nil
}

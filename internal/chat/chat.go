// Package chat owns the session-only, source-attributed chat stream.
package chat

import (
	"errors"
	"sync"
	"time"
	"unicode/utf8"
)

var ErrAction = errors.New("operator action required")
var ErrEnded = errors.New("chat ended")
var ErrWaiting = errors.New("等待平台开播")
var ErrLimited = errors.New("平台限流")

type Config struct {
	Room, ClientID, AppID string
	Secret                func(string) string
	Save                  func(string, string) error
}

type Callback struct{ Code, State string }

type Event struct {
	Platform    string    `json:"platform"`
	RoomID      string    `json:"roomID"`
	EventID     string    `json:"eventID,omitempty"`
	Kind        string    `json:"kind"`
	AuthorID    string    `json:"authorID,omitempty"`
	AuthorName  string    `json:"authorName"`
	Text        string    `json:"text"`
	PublishedAt time.Time `json:"publishedAt,omitzero"`
	ReceivedAt  time.Time `json:"receivedAt"`
}

const Limit = 5000

type identity struct{ platform, room, id string }

func (e Event) key() identity { return identity{e.Platform, e.RoomID, e.EventID} }

// Buffer serializes snapshot/subscription with publication. Slow browsers
// reconnect for a new snapshot without holding up an adapter.
type Buffer struct {
	mu          sync.Mutex
	ring        [Limit]Event
	first, size int
	seen        map[identity]struct{}
	readers     map[chan Event]struct{}
}

func NewBuffer() *Buffer {
	return &Buffer{seen: make(map[identity]struct{}), readers: make(map[chan Event]struct{})}
}

func clip(s string, limit int) string {
	if len(s) <= limit {
		return s
	}
	for limit > 0 && !utf8.RuneStart(s[limit]) {
		limit--
	}
	return s[:limit]
}

func (b *Buffer) Publish(e Event) {
	if len(e.EventID) > 512 || len(e.RoomID) > 512 || len(e.AuthorID) > 512 {
		return
	}
	e.AuthorName = clip(e.AuthorName, 512)
	e.Text = clip(e.Text, 4096)
	e.ReceivedAt = time.Now().UTC()
	b.mu.Lock()
	defer b.mu.Unlock()
	if _, ok := b.seen[e.key()]; e.EventID != "" && ok {
		return
	}
	if b.size == Limit {
		delete(b.seen, b.ring[b.first].key())
		b.first = (b.first + 1) % Limit
		b.size--
	}
	b.ring[(b.first+b.size)%Limit] = e
	b.size++
	if e.EventID != "" {
		b.seen[e.key()] = struct{}{}
	}
	for ch := range b.readers {
		select {
		case ch <- e:
		default:
			close(ch)
			delete(b.readers, ch)
		}
	}
}

func (b *Buffer) Subscribe() ([]Event, <-chan Event, func()) {
	b.mu.Lock()
	defer b.mu.Unlock()
	h := make([]Event, b.size)
	for i := range h {
		h[i] = b.ring[(i+b.first)%Limit]
	}
	ch := make(chan Event, 128)
	b.readers[ch] = struct{}{}
	return h, ch, func() { b.mu.Lock(); delete(b.readers, ch); b.mu.Unlock() }
}

func (b *Buffer) Clear(platform string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	n := 0
	for i := 0; i < b.size; i++ {
		e := b.ring[(i+b.first)%Limit]
		if e.Platform == platform {
			delete(b.seen, e.key())
			continue
		}
		b.ring[(n+b.first)%Limit] = e
		n++
	}
	for i := n; i < b.size; i++ {
		b.ring[(i+b.first)%Limit] = Event{}
	}
	b.size = n
	for ch := range b.readers {
		close(ch)
		delete(b.readers, ch)
	}
}

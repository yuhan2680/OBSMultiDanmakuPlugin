// Package chat owns the session-only, source-attributed chat stream.
package chat

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"
	"unicode/utf8"
)

var ErrAction = errors.New("operator action required")

// A provider rejected an existing owner token. A missing optional scope
// alone must not invalidate other subscriptions or an active output.
var ErrCreatorInvalid = fmt.Errorf("主播授权已失效，请重新授权：%w", ErrAction)
var ErrEnded = errors.New("chat ended")
var ErrWaiting = errors.New("等待平台开播")
var ErrLimited = errors.New("平台限流")

// ErrRoomPage distinguishes a transient failure before any chat handshake
// from an interrupted comment stream. Never display the underlying URL.
var ErrRoomPage = errors.New("暂时无法读取直播间页面，请检查网络和链接，稍后自动重试")

// CreatorReader is a verified, in-memory owner session. Adapters receive
// only read access here, never the ability to start an output.
type CreatorReader interface {
	Read(context.Context, Config, func(Event), func(string, string)) error
}

// DockPorts are confirmed by the operator for a single local OBS session.
// No host, chat URL, username or platform login is needed by the reader.
type DockPorts struct {
	HTTP   uint16 `json:"http"`
	Socket uint16 `json:"socket"`
}

type Config struct {
	// OAuthRenewal observes the final save outcome, never credential data.
	OAuthRenewal func(saved, rotated bool)
	// OAuthLoopback is only used for the local live-check exit test.
	OAuthLoopback func(port int)
	Creator       CreatorReader
	// Project records only the lifecycle of an authorized Bilibili project.
	Project               func(ProjectStep)
	Room, ClientID, AppID string
	Mode                  string
	SendEnabled           bool
	PublicAPIKey          bool
	IngestAccess          bool
	DirectReadApproved    bool
	TokenMutex            *sync.Mutex
	RESTFallback          bool
	VerifiedYouTubeSource func(channel, video string, oauthRead bool)
	// LocalSetup only exists on an explicitly selected on-device input.
	LocalSetup func(endpoint, body string)
	Dock       DockPorts
	Secret     func(string) string
	// OptionalSecret returns an empty value only when no credential was configured.
	// An unavailable credential must not implicitly change the connection identity.
	OptionalSecret func(string) (string, error)
	Save           func(string, string) error
}

type Callback struct {
	Code, State string
	// VK Video Live's documented browser grant is returned in the URL
	// fragment. These values never enter configuration, SSE or JSON.
	AccessToken string `json:"-"`
	ExpiresAt   int64  `json:"-"`
}

type ProjectStep uint8

const (
	ProjectStarted ProjectStep = iota
	ProjectHeartbeat
	ProjectEnded
	ProjectUnconfirmed
	ProjectStartUnconfirmed
)

type Event struct {
	// Only a protocol adapter can request a silent removal. Never accept a
	// command from a browser or a serialized third-party chat event.
	Clear ClearScope `json:"-"`
	// Only adapters with an explicit cumulative counter may update the
	// units of an existing gift. Updated is an outgoing live hint only.
	GiftCombo   int64        `json:"-"`
	Updated     bool         `json:"updated,omitempty"`
	Platform    string       `json:"platform"`
	Protocol    string       `json:"protocol,omitempty"`
	RoomID      string       `json:"roomID"`
	EventID     string       `json:"eventID,omitempty"`
	Kind        string       `json:"kind"`
	AuthorID    string       `json:"authorID,omitempty"`
	AuthorName  string       `json:"authorName"`
	Text        string       `json:"text"`
	PublishedAt time.Time    `json:"publishedAt,omitzero"`
	ReceivedAt  time.Time    `json:"receivedAt"`
	Amount      *Money       `json:"amount,omitempty"`
	SourceUnits string       `json:"sourceUnits,omitempty"`
	RelatedID   string       `json:"relatedID,omitempty"`
	Badges      string       `json:"badges,omitempty"`
	Emotes      string       `json:"emotes,omitempty"`
	Icons       *NativeIcons `json:"icons,omitempty"`
	MixSession  string       `json:"mixSession,omitempty"`
}

type ClearScope uint8

const (
	ClearRoom ClearScope = iota + 1
	ClearUser
	// Clear only previously published comments. A moderation change must
	// not remove gifts or unrelated events from the same contributor.
	ClearUserComments
	// Clear the exact RelatedID without displaying a synthetic notice.
	// Upstream can supply a tombstone before the corresponding message.
	ClearItem
)

// Decimal is the exact source-denominated amount, never a binary float.
type Money struct {
	Decimal  string `json:"decimal"`
	Currency string `json:"currency"`
}

const Limit = 5000

type identity struct{ platform, room, id string }

func (e Event) key() identity { return identity{e.Platform, e.RoomID, e.EventID} }

// Buffer serializes snapshot/subscription with publication. Slow browsers
// reconnect for a new snapshot without holding up an adapter.
type Buffer struct {
	mu                   sync.Mutex
	ring                 [Limit]Event
	first, size          int
	seen                 map[identity]struct{}
	retracted            map[identity]int
	readers              map[chan Event]struct{}
	candidate            MixCandidate
	mixSession, mixVideo string
	mixUntil             time.Time
	mixTimer             *time.Timer
	nextExpiry           time.Time
}

func NewBuffer() *Buffer {
	return &Buffer{seen: make(map[identity]struct{}), retracted: make(map[identity]int), readers: make(map[chan Event]struct{})}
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
	e.Updated = false
	if len(e.EventID) > 512 || len(e.RoomID) > 512 || len(e.AuthorID) > 512 || len(e.RelatedID) > 512 {
		return
	}
	silent := e.Clear == ClearItem
	if silent {
		if e.Platform == "" || e.RoomID == "" || e.RelatedID == "" {
			return
		}
		e = Event{Platform: e.Platform, RoomID: e.RoomID, Kind: "deletion", RelatedID: e.RelatedID}
	} else if e.Clear != 0 {
		b.moderate(e)
		return
	}
	e.AuthorName = clip(e.AuthorName, 512)
	e.Text = clip(e.Text, 4096)
	e.SourceUnits = clip(e.SourceUnits, 256)
	e.Badges = clip(e.Badges, 512)
	e.Emotes = clip(e.Emotes, 512)
	if e.Icons != nil {
		if !e.acceptsNativeIcons() || len(*e.Icons) > e.iconLimit() {
			e.Icons = nil
		} else {
			icons := append(NativeIcons(nil), (*e.Icons)...)
			e.Icons = &icons
		}
	}
	if e.Amount != nil {
		m := *e.Amount
		if len(m.Currency) > 16 || len(m.Decimal) > 64 {
			e.Amount = nil
		} else {
			e.Amount = &m
		}
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	e.ReceivedAt = time.Now().UTC()
	e.MixSession = ""
	if e.Platform == "youtube" && e.RoomID == b.mixVideo && e.ReceivedAt.Before(b.mixUntil) {
		e.MixSession = b.mixSession
	}
	if _, ok := b.seen[e.key()]; e.EventID != "" && (ok || b.retracted[e.key()] > 0) {
		if ok && e.Kind == "gift" && e.GiftCombo > 1 && e.SourceUnits != "" && e.Amount == nil && b.retracted[e.key()] == 0 {
			b.updateGiftLocked(e)
		}
		return
	}
	if silent && b.retracted[identity{e.Platform, e.RoomID, e.RelatedID}] > 0 {
		return
	}
	if b.size == Limit {
		b.forget(b.ring[b.first])
		b.first = (b.first + 1) % Limit
		b.size--
	}
	redraw := false
	if e.Kind == "deletion" && e.RelatedID != "" {
		target := identity{e.Platform, e.RoomID, e.RelatedID}
		b.retracted[target]++
		if _, ok := b.seen[target]; ok {
			for i := 0; i < b.size; i++ {
				prior := &b.ring[(i+b.first)%Limit]
				if prior.key() == target && prior.Kind != "redacted" {
					prior.redact()
					redraw = true
					break
				}
			}
		}
	}
	if silent {
		// A paused reader can still hold an item older than the ring.
		// Redraw even when this is the first time we've seen its ID.
		e.redact()
		redraw = true
	}
	b.ring[(b.first+b.size)%Limit] = e
	b.size++
	b.schedule(e)
	if e.EventID != "" {
		b.seen[e.key()] = struct{}{}
	}
	b.deliverLocked(e, redraw)
}

// A streak can have the same message ID throughout. Replace only the
// public units in its original slot, without resetting age or mix consent.
func (b *Buffer) updateGiftLocked(e Event) {
	for i := b.size - 1; i >= 0; i-- {
		old := &b.ring[(b.first+i)%Limit]
		if old.key() != e.key() {
			continue
		}
		if old.Kind != "gift" || old.Amount != nil || old.GiftCombo >= e.GiftCombo ||
			old.Protocol != e.Protocol || old.MixSession != e.MixSession ||
			old.AuthorID != e.AuthorID || old.AuthorName != e.AuthorName || old.Text != e.Text {
			return
		}
		old.SourceUnits, old.GiftCombo = e.SourceUnits, e.GiftCombo
		update := *old
		update.Updated = true
		b.deliverLocked(update, false)
		return
	}
}

func (b *Buffer) deliverLocked(e Event, redraw bool) {
	for ch := range b.readers {
		if redraw {
			drain(ch)
			close(ch)
			delete(b.readers, ch)
			continue
		}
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
	b.expireLocked(time.Now())
	h := make([]Event, 0, b.size)
	for i := 0; i < b.size; i++ {
		e := b.ring[(i+b.first)%Limit]
		if e.Kind != "redacted" {
			h = append(h, e)
		}
	}
	ch := make(chan Event, 128)
	b.readers[ch] = struct{}{}
	return h, ch, func() { b.mu.Lock(); delete(b.readers, ch); b.mu.Unlock() }
}

// A queued message may already have been withdrawn or cleared. Receivers
// redraw from an authoritative snapshot as soon as they see the close.
func drain(ch chan Event) {
	for {
		select {
		case _, ok := <-ch:
			if !ok {
				return
			}
		default:
			return
		}
	}
}

func (e *Event) redact() {
	// Preserve the local receipt time for retention and replay protection.
	// The platform timestamp, identity of the sender and content are erased.
	hidden := Event{Platform: e.Platform, RoomID: e.RoomID, EventID: e.EventID, Kind: "redacted", ReceivedAt: e.ReceivedAt}
	if e.Kind == "deletion" {
		hidden.RelatedID = e.RelatedID
	}
	*e = hidden
}

// Keep only the identity until its original ring slot expires. This prevents
// a replay on reconnect from restoring cleared messages. Invalidate all
// readers, including readers whose local view predates the current ring.
func (b *Buffer) moderate(e Event) {
	if e.Platform == "" || e.RoomID == "" ||
		(e.Clear != ClearRoom && e.Clear != ClearUser && e.Clear != ClearUserComments) ||
		(e.Clear != ClearRoom && e.AuthorID == "") ||
		(e.Clear == ClearUserComments && e.PublishedAt.IsZero()) {
		return
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	for i := range b.size {
		old := &b.ring[(b.first+i)%Limit]
		if old.Platform != e.Platform || old.RoomID != e.RoomID || old.Kind == "redacted" ||
			(e.Clear != ClearRoom && old.AuthorID != e.AuthorID) {
			continue
		}
		if e.Clear == ClearUserComments && (old.Kind != "text" || old.PublishedAt.IsZero() || old.PublishedAt.After(e.PublishedAt) || old.Protocol != e.Protocol) {
			continue
		}
		old.redact()
	}
	b.invalidateLocked()
}

func (b *Buffer) forget(e Event) {
	delete(b.seen, e.key())
	if (e.Kind == "deletion" || e.Kind == "redacted") && e.RelatedID != "" {
		key := identity{e.Platform, e.RoomID, e.RelatedID}
		b.retracted[key]--
		if b.retracted[key] <= 0 {
			delete(b.retracted, key)
		}
	}
}
func (b *Buffer) Clear(platform string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.clearLocked(platform)
}
func (b *Buffer) clearLocked(platform string) {
	b.removeLocked(func(e Event) bool { return e.Platform == platform })
}

// Leave a margin for idle periods and scheduling delays. Only local
// receipt times count, never a publisher's clock or a later gift update.
const (
	dayRetention     = 23 * time.Hour
	youtubeRetention = 29 * 24 * time.Hour
	picartoRetention = 5 * time.Minute
)

// Expire is also called on quiet streams, with no new event to evict old data.
func (b *Buffer) Expire(now time.Time) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.expireLocked(now)
}

func expiry(e Event) time.Time {
	switch e.Platform {
	case "twitch", "kick":
		return e.ReceivedAt.Add(dayRetention)
	case "youtube":
		return e.ReceivedAt.Add(youtubeRetention)
	case "picarto":
		return e.ReceivedAt.Add(picartoRetention)
	default:
		return time.Time{}
	}
}

// Keep the deadline even if this item is evicted. An idle room pane,
// paused view or an overlay can outlive its slot in the shared ring.
func (b *Buffer) schedule(e Event) {
	deadline := expiry(e)
	if !deadline.IsZero() && (b.nextExpiry.IsZero() || deadline.Before(b.nextExpiry)) {
		b.nextExpiry = deadline
	}
}

func (b *Buffer) expireLocked(now time.Time) {
	if b.nextExpiry.IsZero() || now.Before(b.nextExpiry) {
		return
	}
	b.removeLocked(func(e Event) bool {
		deadline := expiry(e)
		return !deadline.IsZero() && !now.Before(deadline)
	})
}

func (b *Buffer) removeLocked(remove func(Event) bool) {
	b.nextExpiry = time.Time{}
	n := 0
	for i := 0; i < b.size; i++ {
		e := b.ring[(i+b.first)%Limit]
		if remove(e) {
			b.forget(e)
			continue
		}
		b.schedule(e)
		b.ring[(n+b.first)%Limit] = e
		n++
	}
	for i := n; i < b.size; i++ {
		b.ring[(i+b.first)%Limit] = Event{}
	}
	b.size = n
	b.invalidateLocked()
}

func (b *Buffer) invalidateLocked() {
	for ch := range b.readers {
		drain(ch)
		close(ch)
		delete(b.readers, ch)
	}
}

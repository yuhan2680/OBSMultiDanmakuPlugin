package chat

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"time"
)

// NativeIcon carries a validated file identifier supplied by a protocol
// adapter. Only the local lookup key reaches the rendering client. The host,
// query, message, author and credentials are never part of an image request.
type NativeIcon struct {
	ID string `json:"id"`
	// Rich chat can repeat a label for several different pictures in a
	// single message. Offset is the UTF-16 index in the displayed text.
	Offset int    `json:"offset,omitempty"`
	Code   string `json:"-"`
	File   string `json:"-"`
}

// Shared read-only after publication, like the event's Amount.
type NativeIcons []NativeIcon

func (e Event) acceptsNativeIcons() bool {
	switch e.Platform {
	case "chzzk":
		return (e.Protocol == "web" || e.Protocol == "official") && (e.Kind == "text" || e.Kind == "gift")
	case "bilibili":
		return (e.Protocol == "web" || e.Protocol == "official") && e.Kind == "text"
	case "acfun":
		return e.Protocol == "web" && e.Kind == "text"
	}
	return false
}

func (e *Event) AddIcon(code, file string) {
	e.AddIconAt(code, file, 0)
}

func (e *Event) AddIconAt(code, file string, offset int) {
	if offset < 0 || offset > 4096 {
		return
	}
	if e.Icons == nil {
		e.Icons = new(NativeIcons)
	}
	if len(*e.Icons) >= 8 {
		return
	}
	for _, prev := range *e.Icons {
		if prev.Code == code && prev.Offset == offset {
			return
		}
	}
	sum := sha256.Sum256([]byte(e.Platform + "\x00" + e.RoomID + "\x00" + code + "\x00" + file))
	*e.Icons = append(*e.Icons, NativeIcon{ID: hex.EncodeToString(sum[:16]), Code: code, Offset: offset, File: file})
}

// RecentIcons returns distinct images only from the most recent uninterrupted
// run of the same room and protocol. Short links may resolve to a different
// room after a reconnect, even when the configured input did not change.
func (b *Buffer) RecentIcons(platform, room, mode string, limit int) []NativeIcon {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.expireLocked(time.Now())
	var out []NativeIcon
	seen := map[string]bool{}
	for i := b.size - 1; i >= 0 && len(out) < limit; i-- {
		e := b.ring[(b.first+i)%Limit]
		if e.Platform != platform || e.Kind == "redacted" {
			continue
		}
		if e.RoomID != room || e.Protocol != mode {
			break
		}
		if e.Icons == nil || !e.acceptsNativeIcons() {
			continue
		}
		for _, v := range *e.Icons {
			if !seen[v.ID] && strings.Contains(e.Text, v.Code) {
				seen[v.ID] = true
				out = append(out, v)
				if len(out) == limit {
					break
				}
			}
		}
	}
	return out
}

package chat

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"time"
	"unicode/utf16"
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
	case "youtube":
		return e.Protocol == "web" && (e.Kind == "text" || e.Kind == "super_chat" || e.Kind == "membership")
	case "chzzk":
		return (e.Protocol == "web" || e.Protocol == "official") && (e.Kind == "text" || e.Kind == "gift")
	case "bilibili":
		return (e.Protocol == "web" || e.Protocol == "official") && e.Kind == "text"
	case "showroom":
		return e.Protocol == "web" && e.Kind == "gift"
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

func matchesIconText(e Event, v NativeIcon) bool {
	switch e.Platform {
	case "showroom":
		return e.Text == v.Code && v.Offset == 0
	case "youtube", "acfun", "chzzk":
		// The text is byte-limited before publication. An identical
		// shortcut elsewhere must not revive a trimmed image.
		offset := 0
		for i, r := range e.Text {
			if offset == v.Offset {
				return v.Code != "" && strings.HasPrefix(e.Text[i:], v.Code)
			}
			if offset > v.Offset {
				break
			}
			offset += utf16.RuneLen(r)
		}
		return false
	}
	return strings.Contains(e.Text, v.Code)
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
			if !seen[v.ID] && matchesIconText(e, v) {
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

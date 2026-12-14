package twitch

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/chat"
)

var catalogID = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,96}$`)

// Both EventSub fragments and IRC ranges exclude the CTCP /me wrapper.
func actionText(text string) string {
	if body, ok := strings.CutPrefix(text, "\x01ACTION "); ok {
		return strings.TrimSuffix(body, "\x01")
	}
	return text
}

type emoteSpan struct {
	id         string
	start, end int // rune indices in the user's original message, end exclusive
}

func (ev *channelEvent) placeEmotes(e *chat.Event) {
	body := ev.Message.Text
	if len(body) > 4096 {
		return
	}
	var spans []emoteSpan
	at, pos := 0, 0
	for _, f := range ev.Message.Fragments {
		if !strings.HasPrefix(body[at:], f.Text) {
			return // never guess which occurrence a partial fragment belongs to
		}
		end := pos + utf8.RuneCountInString(f.Text)
		if f.Emote != nil && (f.Type == "" || f.Type == "emote") && len(spans) < chat.TwitchIconLimit {
			spans = append(spans, emoteSpan{f.Emote.ID, pos, end})
		}
		at += len(f.Text)
		pos = end
	}
	if at == len(body) {
		placeCatalogIcons(e, body, spans)
	}
}

func placeIRCEmotes(e *chat.Event, body string) {
	if len(body) > 4096 || len(e.Emotes) > 4096 {
		return
	}
	var spans []emoteSpan
	for group := range strings.SplitSeq(e.Emotes, "/") {
		id, ranges, ok := strings.Cut(group, ":")
		if !ok || !catalogID.MatchString(id) {
			continue
		}
		for pair := range strings.SplitSeq(ranges, ",") {
			a, b, ok := strings.Cut(pair, "-")
			start, err := strconv.ParseUint(a, 10, 16)
			last, err2 := strconv.ParseUint(b, 10, 16)
			if !ok || err != nil || err2 != nil || start > last || last >= uint64(len(body)) {
				continue
			}
			spans = append(spans, emoteSpan{id, int(start), int(last) + 1})
		}
	}
	// IRC groups ranges by emote ID, not display order.
	slices.SortFunc(spans, func(a, b emoteSpan) int { return a.start - b.start })
	placeCatalogIcons(e, body, spans)
}

func placeCatalogIcons(e *chat.Event, body string, spans []emoteSpan) {
	if len(spans) == 0 || len(e.Text) > 4096 {
		return
	}
	// Notification text may add a localized system sentence and trim spaces
	// from the outside. Only the suffix supplied by the chatter has positions.
	shift := 0
	if e.Text != body {
		content := strings.TrimSpace(body)
		if content == "" || !strings.HasSuffix(e.Text, content) {
			return
		}
		shift = utf8.RuneCountInString(e.Text) - utf8.RuneCountInString(strings.TrimRightFunc(body, unicode.IsSpace))
	}
	text := []rune(e.Text)
	offset := make([]int, len(text)+1)
	for i, ch := range text {
		offset[i+1] = offset[i] + utf16.RuneLen(ch)
	}
	var icons chat.NativeIcons
	last := 0
	for _, s := range spans {
		a, b := shift+s.start, shift+s.end
		if a < last || b > len(text) || a >= b || b-a > 96 || !catalogID.MatchString(s.id) {
			continue
		}
		code := string(text[a:b])
		if len(code) > 96 || strings.IndexFunc(code, unicode.IsSpace) >= 0 {
			continue
		}
		icons = append(icons, chat.NativeIcon{ID: s.id, Code: code, Offset: offset[a], Length: offset[b] - offset[a]})
		last = b
		if len(icons) == chat.TwitchIconLimit {
			break
		}
	}
	if len(icons) != 0 {
		e.Icons = &icons
	}
}

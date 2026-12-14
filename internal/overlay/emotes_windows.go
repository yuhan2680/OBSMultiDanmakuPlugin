package overlay

import (
	"regexp"
	"slices"
	"strings"
	"unicode/utf16"

	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/chat"
)

var embeddedCode = regexp.MustCompile(`\[[^\[\]\s]{1,94}\]|:[A-Za-z0-9_+-]{1,54}:`)

// Chat words and rich fragments have different matching rules. A typed name
// alone is never sufficient to activate an adapter-supplied picture.
func (p *platformPictures) named(l line, code string, embedded bool) *picture {
	for _, candidate := range p.names[code] {
		item := candidate.item
		switch item.Provider {
		case l.platform + "-local", "altstream", "owncast":
			return candidate
		case "7tv", "bttv", "ffz":
			if !embedded {
				return candidate
			}
		case "bilibili", "kick":
			if item.RoomID == "" || item.RoomID != l.room || (l.protocol != "official" && l.protocol != "web") {
				continue
			}
			if item.Provider == "kick" {
				prefix := "[emote:" + item.ID + ":"
				if strings.HasPrefix(code, prefix) && strings.HasSuffix(code, "]") {
					tag := code[len(prefix):len(code)-1] + "(" + item.ID + ")"
					if strings.Contains(","+l.emotes+",", ","+tag+",") {
						return candidate
					}
				}
			} else if l.icons != nil {
				for _, icon := range *l.icons {
					if icon.ID == item.ID {
						return candidate
					}
				}
			}
		}
	}
	return nil
}

type imageMatch struct {
	begin, end int // bytes in the message after any amount or unit prefix
	picture    *picture
}

func (p *platformPictures) positioned(l line, text string) []imageMatch {
	if l.icons == nil || l.room == "" || len(p.positions) == 0 {
		return nil
	}
	if l.kind == "gift" && (l.platform == "showroom" || l.platform == "douyu" || l.platform == "acfun" || l.platform == "bilibili") {
		if (l.protocol == "web" || l.protocol == "official" && l.platform == "bilibili") && len(*l.icons) == 1 {
			icon := (*l.icons)[0]
			art := p.positions[icon.ID]
			if art != nil && art.item.Gift && art.item.RoomID == l.room && icon.Offset == 0 && chat.GiftMatches(l.platform, art.item.Name, text) {
				// Decorative. Leave the gift name and its original units visible.
				return []imageMatch{{0, 0, art}}
			}
		}
		return nil
	}
	switch l.platform {
	case "twitch":
		if l.protocol != "official" && l.protocol != "irc" {
			return nil
		}
	case "chzzk":
		if l.protocol != "web" && l.protocol != "official" {
			return nil
		}
	case "youtube", "acfun":
		if l.protocol != "web" {
			return nil
		}
	default:
		return nil
	}
	// Walk once. A position in the middle of a surrogate pair has no
	// corresponding UTF-8 byte boundary and must not become a match.
	icons := *l.icons
	var matches []imageMatch
	pos := 0
	for at, ch := range text {
		for len(icons) > 0 && icons[0].Offset <= pos {
			icon := icons[0]
			icons = icons[1:]
			art := p.positions[icon.ID]
			if art == nil || art.item.Gift || icon.Offset != pos || !strings.HasPrefix(text[at:], art.item.Name) {
				continue
			}
			if l.platform == "twitch" {
				length := 0
				for _, r := range art.item.Name {
					length += utf16.RuneLen(r)
				}
				if icon.Length != length {
					continue
				}
			} else if art.item.RoomID != l.room {
				continue
			}
			word := text[strings.LastIndexAny(text[:at], " \t\r\n")+1 : at]
			if strings.Contains(word, "://") {
				continue
			}
			if local := p.names[art.item.Name]; len(local) > 0 && local[0].item.Provider == l.platform+"-local" {
				art = local[0]
			}
			matches = append(matches, imageMatch{at, at + len(art.item.Name), art})
		}
		if len(icons) == 0 {
			break
		}
		pos += utf16.RuneLen(ch)
	}
	return matches
}

func (p *platformPictures) matches(l line) []imageMatch {
	text := l.body[l.contentStart:]
	found := p.positioned(l, text)
	if len(found) > 0 && found[0].picture.item.Gift {
		return found
	}
	start := 0
	for word := range strings.FieldsSeq(text) {
		if len(found) >= 32 {
			break
		}
		at := start + strings.Index(text[start:], word)
		start = at + len(word)
		if strings.Contains(word, "://") {
			continue
		}
		if art := p.named(l, word, false); art != nil {
			found = append(found, imageMatch{at, start, art})
		} else if strings.ContainsAny(word, "[:") {
			for _, loc := range embeddedCode.FindAllStringIndex(word, 32) {
				if art := p.named(l, word[loc[0]:loc[1]], true); art != nil {
					found = append(found, imageMatch{at + loc[0], at + loc[1], art})
					if len(found) >= 32 {
						break
					}
				}
			}
		}
	}
	slices.SortStableFunc(found, func(a, b imageMatch) int { return a.begin - b.begin })
	return found
}

func (p *pane) messageParts(l line, color uint32) []span {
	if p.art == nil || p.opts.AllowCapture || l.contentStart < 0 || l.contentStart > len(l.body) {
		return nil
	}
	pack := p.art.platforms[l.platform]
	if pack == nil {
		return nil
	}
	var parts []span
	at := 0
	for _, m := range pack.matches(l) {
		begin, end := m.begin+l.contentStart, m.end+l.contentStart
		if begin < at {
			continue
		}
		p.art.request(m.picture)
		if begin > at {
			parts = append(parts, span{text: l.body[at:begin], color: color})
		}
		parts = append(parts, span{text: l.body[begin:end], color: color, art: m.picture})
		at = end
	}
	if len(parts) > 0 && at < len(l.body) {
		parts = append(parts, span{text: l.body[at:], color: color})
	}
	return parts
}

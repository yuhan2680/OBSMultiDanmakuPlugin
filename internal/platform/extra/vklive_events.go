package extra

import (
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/chat"
)

type vkPart struct {
	Text    *struct{ Content string }
	Link    *struct{ Content string }
	Smile   *struct{ Name string }
	Mention *struct{ Nick string }
}
type vkAuthor struct {
	ID          int64
	Nick        string
	IsModerator bool `json:"is_moderator"`
	IsOwner     bool `json:"is_owner"`
	Badges      []struct{ Name string }
}
type vkMessage struct {
	ID      int64
	Created int64 `json:"created_at"`
	Private *bool `json:"is_private"`
	Author  vkAuthor
	Parts   []vkPart
}

func (m vkMessage) event(room string) (chat.Event, bool) {
	if m.Private == nil || *m.Private || m.ID <= 0 || m.Created <= 0 || m.Created > 253402300799 || m.Author.ID <= 0 || m.Author.Nick == "" || len(m.Parts) > 128 {
		return chat.Event{}, false
	}
	e := chat.Event{Platform: "vklive", RoomID: room, Kind: "text", EventID: strconv.FormatInt(m.ID, 10), PublishedAt: time.Unix(m.Created, 0).UTC(),
		AuthorID: strconv.FormatInt(m.Author.ID, 10), AuthorName: m.Author.Nick}
	var badges, icons []string
	if m.Author.IsOwner {
		badges = append(badges, "主播")
	} else if m.Author.IsModerator {
		badges = append(badges, "房管")
	}
	for _, b := range m.Author.Badges {
		if b.Name != "" && len(b.Name) <= 64 && !slices.Contains(badges, b.Name) {
			badges = append(badges, b.Name)
		}
		if len(badges) >= 5 {
			break
		}
	}
	var text strings.Builder
	for _, p := range m.Parts {
		switch {
		case p.Text != nil:
			text.WriteString(p.Text.Content)
		case p.Mention != nil && p.Mention.Nick != "":
			text.WriteString("@" + p.Mention.Nick)
		case p.Smile != nil && p.Smile.Name != "" && len(p.Smile.Name) <= 96:
			text.WriteString(p.Smile.Name)
			if len(icons) < 16 && !slices.Contains(icons, p.Smile.Name) {
				icons = append(icons, p.Smile.Name)
			}
		case p.Link != nil:
			if p.Link.Content != "" {
				text.WriteString(p.Link.Content)
			} else {
				text.WriteString("[链接]")
			}
		}
		if text.Len() > 4096 {
			return chat.Event{}, false
		}
	}
	e.Text = strings.TrimSpace(text.String())
	e.Emotes = strings.Join(icons, ",")
	e.Badges = strings.Join(badges, " · ")
	return e, e.Text != ""
}

// The API exposes only a moving window of the last 200 messages. A first
// page sets the high-water mark. Deletions can bring older items back into
// the window, so absence from the previous page alone cannot prove novelty.
type vkWindow struct {
	ready bool
	last  int64
	tail  map[int64]bool
	seen  map[int64]bool
}

func (w *vkWindow) accept(room string, items []vkMessage, emit Emit) bool {
	slices.SortStableFunc(items, func(a, b vkMessage) int {
		if a.Created < b.Created {
			return -1
		}
		if a.Created > b.Created {
			return 1
		}
		if a.ID < b.ID {
			return -1
		}
		if a.ID > b.ID {
			return 1
		}
		return 0
	})
	var last = w.last
	current := make(map[int64]bool, len(items))
	shared := false
	for _, m := range items {
		if m.ID <= 0 || m.Created <= 0 || m.Created > time.Now().Unix()+300 || current[m.ID] {
			continue
		}
		current[m.ID] = true
		last = max(last, m.Created)
		if w.seen[m.ID] {
			shared = true
			continue
		}
		if !w.ready || m.Created < w.last || m.Created == w.last && w.tail[m.ID] {
			continue
		}
		if e, ok := m.event(room); ok {
			emit(e)
		}
	}
	if last != w.last || w.tail == nil {
		w.tail = map[int64]bool{}
	}
	for _, m := range items {
		if m.Created == last && current[m.ID] && len(w.tail) < 800 {
			w.tail[m.ID] = true
		}
	}
	gap := w.ready && len(items) == 200 && !shared
	w.seen, w.last, w.ready = current, last, true
	return gap
}

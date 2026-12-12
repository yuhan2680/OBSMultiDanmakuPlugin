package niconico

import (
	"math"
	"strings"
	"time"
	"unicode"

	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/chat"
	"google.golang.org/protobuf/encoding/protowire"
)

// SSNGUpdated ADD has the default enum value 0 and can be absent from the
// wire. Type is optional; require an explicit USER, never interpret a word,
// a command, the moderator ID, or a DELETE (rule removed) as a user block.
// Source matches only the exact raw or anonymous ID already on the comment.
func blockedCommenter(raw []byte) string {
	m, err := decode(raw)
	if err != nil || m[1].wire != protowire.VarintType || m[1].number != 0 ||
		m[2].number == 0 || m[2].number > math.MaxInt64 {
		return ""
	}
	kind, ok := m[4]
	if !ok || kind.wire != protowire.VarintType || kind.number != 0 {
		return ""
	}
	id := m[5].text()
	if id == "" || len(id) > 128 || strings.IndexFunc(id, func(r rune) bool { return unicode.IsControl(r) || unicode.IsSpace(r) }) >= 0 {
		return ""
	}
	return id
}

// Adjacent NDGR streams can overlap. Drop late comments at or before a
// confirmed block. Newer comments can arrive if the rule is later removed.
// Keep only a bounded set of timestamps for the current live connection.
type commentCutoffs struct {
	recent [256]struct {
		author  string
		through time.Time
	}
	next int
}

func (c *commentCutoffs) accept(e chat.Event) bool {
	if e.AuthorID == "" || e.PublishedAt.IsZero() || (e.Kind != "text" && e.Clear != chat.ClearUserComments) {
		return true
	}
	for i := range c.recent {
		item := &c.recent[i]
		if item.author == "" {
			break
		}
		if item.author != e.AuthorID {
			continue
		}
		if !e.PublishedAt.After(item.through) {
			return false
		}
		if e.Clear == chat.ClearUserComments {
			item.through = e.PublishedAt
		}
		return true
	}
	if e.Clear == chat.ClearUserComments {
		item := &c.recent[c.next]
		item.author, item.through = e.AuthorID, e.PublishedAt
		c.next = (c.next + 1) % len(c.recent)
	}
	return true
}

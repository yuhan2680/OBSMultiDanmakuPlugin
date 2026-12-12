// Package kickchat keeps native Kick badge and emote metadata consistent
// across the official webhook and the optional read-only room transport.
package kickchat

import (
	"crypto/sha256"
	"encoding/hex"
	"regexp"
	"strconv"
	"strings"

	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/chat"
)

type Badge struct {
	Text  string `json:"text"`
	Type  string `json:"type"`
	Count int64  `json:"count"`
}

var emotes = regexp.MustCompile(`\[emote:([0-9]{1,22}):([^\]\r\n:]{1,80})\]`)

var parentID = regexp.MustCompile(`^[A-Za-z0-9_-]{1,128}$`)

// Keep a reply linked, but never retain the quoted name or text. The
// original may have been retracted by the time the reply arrives.
func MarkReply(e *chat.Event, id string) {
	if id != e.EventID && parentID.MatchString(id) {
		e.RelatedID, e.Text = id, "↩ "+e.Text
	}
}

func RewardID(id string) string {
	if id == "" {
		return ""
	}
	sum := sha256.Sum256([]byte(id))
	return "kick-reward:" + hex.EncodeToString(sum[:16])
}

func Decorate(e *chat.Event, badges []Badge) {
	var tags, icons []string
	for _, badge := range badges {
		name := strings.TrimSpace(badge.Text)
		if name == "" {
			name = strings.TrimSpace(badge.Type)
		}
		if name == "" {
			continue
		}
		if badge.Count > 0 {
			name += " " + strconv.FormatInt(badge.Count, 10)
		}
		tags = append(tags, name)
		if len(tags) >= 16 {
			break
		}
	}
	e.Badges = strings.Join(tags, " · ")
	seen := map[string]bool{}
	for _, m := range emotes.FindAllStringSubmatch(e.Text, 32) {
		if !seen[m[1]] {
			icons = append(icons, m[2]+"("+m[1]+")")
			seen[m[1]] = true
		}
	}
	e.Emotes = strings.Join(icons, ",")
}

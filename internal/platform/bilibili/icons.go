package bilibili

import (
	"encoding/json"
	"regexp"
	"strings"
	"unicode"

	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/chat"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/platform/gifticon"
)

func noteGift(e *chat.Event, name, raw string) {
	if file := gifticon.Bilibili(raw); file != "" && gifticon.ValidName(name) {
		e.AddIcon(name, file)
	}
}

// The wire protocols include legacy http:// assets. Retain only the file
// name. Never follow a received URL or infer an image from the user's text.
var liveIcon = regexp.MustCompile(`^https?://i[012]\.hdslb\.com/bfs/live/([0-9a-f]{40}\.(?:png|gif|webp))$`)

func noteIcon(e *chat.Event, code string, image json.RawMessage) {
	if len(code) < 1 || len(code) > 96 || len(image) > 256 || len(image) == 0 ||
		strings.Contains(code, "://") || strings.IndexFunc(code, func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) }) >= 0 {
		return
	}
	var raw string
	if json.Unmarshal(image, &raw) != nil {
		return
	}
	if m := liveIcon.FindStringSubmatch(raw); m != nil {
		e.AddIcon(code, m[1])
	}
}

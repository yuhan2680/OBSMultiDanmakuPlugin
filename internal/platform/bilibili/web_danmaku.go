package bilibili

import (
	"encoding/json"
	"regexp"
	"slices"
	"strings"
	"unicode"

	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/chat"
)

type mysteryFlag bool

func (v *mysteryFlag) UnmarshalJSON(data []byte) error {
	switch string(data) {
	case "false", "0", `"0"`:
		*v = false
	default:
		*v = true
	}
	return nil
}

type webViewer struct {
	Base struct {
		Mystery mysteryFlag `json:"is_mystery"`
	}
	Medal struct {
		Name  string
		Level int
	}
	Guard struct{ Level int }
}

type webEmote struct {
	Unique string          `json:"emoticon_unique"`
	Image  json.RawMessage `json:"url"`
}

var webCode = regexp.MustCompile(`^[A-Za-z0-9_-]{1,128}$`)

func webObject(raw json.RawMessage, v any) bool {
	if len(raw) == 0 || len(raw) > 128<<10 {
		return false
	}
	if raw[0] == '"' {
		var s string
		if json.Unmarshal(raw, &s) != nil {
			return false
		}
		raw = []byte(s)
	}
	return json.Unmarshal(raw, v) == nil
}

// Rich metadata is optional. Display only annotations tied to the original
// message. Never read origin_info, navigate supplied URLs or use an avatar.
func webDanmaku(e *chat.Event, meta []json.RawMessage, hasMedal bool) {
	if len(meta) > 13 {
		var emote webEmote
		if webObject(meta[13], &emote) && webCode.MatchString(emote.Unique) {
			e.Emotes = emote.Unique
			noteIcon(e, e.Text, emote.Image)
		}
	}
	if len(meta) <= 15 || len(meta[15]) == 0 || (meta[15][0] != '{' && meta[15][0] != '"') {
		return
	}
	var info struct {
		User  webViewer
		Extra json.RawMessage
	}
	if !webObject(meta[15], &info) {
		privateViewer(e)
		return
	}
	u := info.User
	if u.Base.Mystery {
		privateViewer(e)
	} else {
		if !hasMedal {
			e.Badges = joinBadges(e.Badges, medal(u.Medal.Name, u.Medal.Level))
		}
		addGuard(e, u.Guard.Level)
	}
	var extra struct {
		webEmote
		ID           string      `json:"id_str"`
		ShowReply    bool        `json:"show_reply"`
		ReplyName    string      `json:"reply_uname"`
		ReplyMystery mysteryFlag `json:"reply_is_mystery"`
		Emots        map[string]webEmote
	}
	if !webObject(info.Extra, &extra) {
		return
	}
	if extra.ID != "0" && webCode.MatchString(extra.ID) {
		e.EventID = biliKey("dm", extra.ID)
	}
	if e.Emotes == "" && webCode.MatchString(extra.Unique) {
		e.Emotes = extra.Unique
	}
	if len(extra.Emots) > 0 && len(extra.Emots) <= 64 {
		var codes []string
		for k, m := range extra.Emots {
			if k != "" && len(k) <= 96 && strings.IndexFunc(k, unicode.IsControl) < 0 && strings.Contains(e.Text, k) && webCode.MatchString(m.Unique) {
				codes = append(codes, k)
			}
		}
		slices.Sort(codes)
		for i, k := range codes {
			noteIcon(e, k, extra.Emots[k].Image)
			codes[i] = k + "(" + extra.Emots[k].Unique + ")"
		}
		if len(codes) > 0 {
			e.Emotes = strings.Join(codes, ",")
		}
	}
	if extra.ShowReply && !bool(extra.ReplyMystery) {
		e.Text = withReply(e.Text, extra.ReplyName)
	}
}

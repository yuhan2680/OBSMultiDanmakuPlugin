package app

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/chat"
)

// BrowserEntry contains only visible labels and optional local references.
// There is no HTML, image URL, platform, target room or credential field.
type BrowserEntry struct {
	Author      string      `json:"author"`
	Text        string      `json:"text"`
	EventID     string      `json:"eventID,omitempty"`
	Kind        string      `json:"kind,omitempty"`
	RelatedID   string      `json:"relatedID,omitempty"`
	Badges      string      `json:"badges,omitempty"`
	SourceUnits string      `json:"sourceUnits,omitempty"`
	Emotes      string      `json:"emotes,omitempty"`
	Amount      *chat.Money `json:"amount,omitempty"`
}

var browserDecimal = regexp.MustCompile("^[0-9]{1,32}([.][0-9]{1,16})?$")
var errEntry = errors.New("浏览器事件的类型、金额或长度无效")

func inputReference(mode, session, ref string) string {
	if ref == "" {
		return ""
	}
	// The same page ID in another tab, account or connection cannot retract
	// an older message. Never forward the private session capability.
	sum := sha256.Sum256([]byte(session + "\x00" + ref))
	return mode + ":" + hex.EncodeToString(sum[:16])
}

func (e BrowserEntry) event(platform, room, session string) (chat.Event, error) {
	return e.externalEvent("browser", platform, room, session)
}

func (e BrowserEntry) externalEvent(mode, platform, room, session string) (chat.Event, error) {
	if len(e.EventID) > 256 || len(e.RelatedID) > 256 || utf8.RuneCountInString(e.Text) > 2048 || utf8.RuneCountInString(e.Author) > 160 || utf8.RuneCountInString(e.Badges) > 128 || utf8.RuneCountInString(e.Emotes) > 128 || utf8.RuneCountInString(e.SourceUnits) > 64 {
		return chat.Event{}, errEntry
	}
	id := inputReference(mode, session, strings.TrimSpace(e.EventID))
	base := chat.Event{Platform: platform, Protocol: mode, RoomID: room, Kind: e.Kind, EventID: id}
	switch e.Kind {
	case "":
		base.Kind = "text"
	case "text", "membership", "subscription", "gift", "super_chat", "super_sticker", "cheer", "like", "share", "follow":
	case "raid", "promotion":
		if mode == "browser" {
			return chat.Event{}, errEntry
		}
	case "deletion":
		if strings.TrimSpace(e.RelatedID) == "" {
			return chat.Event{}, errEntry
		}
		base.EventID = ""
		base.RelatedID = inputReference(mode, session, strings.TrimSpace(e.RelatedID))
		base.Text = "消息已撤回"
		return base, nil
	default:
		return chat.Event{}, errEntry
	}
	if e.RelatedID != "" {
		return chat.Event{}, errEntry
	}
	if e.Amount != nil {
		if !browserDecimal.MatchString(e.Amount.Decimal) || strings.TrimSpace(e.Amount.Currency) == "" || len(e.Amount.Currency) > 16 || strings.ContainsAny(e.Amount.Currency, "\r\n\t") {
			return chat.Event{}, errEntry
		}
		base.Amount = e.Amount
	}
	base.AuthorName, base.Text = strings.TrimSpace(e.Author), strings.TrimSpace(e.Text)
	base.Emotes, base.Badges, base.SourceUnits = strings.TrimSpace(e.Emotes), strings.TrimSpace(e.Badges), strings.TrimSpace(e.SourceUnits)
	if base.Text == "" && base.Emotes == "" && base.Amount == nil && base.SourceUnits == "" {
		return chat.Event{}, nil
	}
	return base, nil
}

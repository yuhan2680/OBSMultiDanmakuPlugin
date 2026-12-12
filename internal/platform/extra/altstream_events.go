package extra

import (
	"bytes"
	"encoding/json"
	"regexp"
	"strings"
	"time"

	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/chat"
)

// All numbers are parsed from the original JSON spelling. A channel point
// reward is never converted to a monetary amount.
var (
	altIdentifier = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,128}$`)
	altDecimal    = regexp.MustCompile(`^(0|[1-9][0-9]{0,29})(\.[0-9]{1,18})?$`)
	altCurrency   = regexp.MustCompile(`^[A-Za-z]{2,10}$`)
	altEmote      = regexp.MustCompile(`:[A-Za-z0-9_+-]{1,54}:`)
)

type altRole struct {
	Broadcaster, Moderator, Subscriber, Supporter, ChannelSubscriber, AltstreamSubscriber, IsBot bool
}

type altLine struct {
	Type, ID, Channel, Source, SourceChannel                    string
	Author, AuthorUsername, Text, StickerName, TargetID         string
	SentAt                                                      int64
	Roles                                                       altRole
	IsBroadcaster, IsModerator, IsSubscriber                    bool
	Private, IsPrivate, Hidden, Whisper, Anonymous, IsAnonymous bool
	Data                                                        struct {
		From, Username, Text, UserInput, RewardName, PointsName string
		Currency, Message, Raider, TargetID                     string
		Cost, ViewerCount, Amount                               json.Number
		Tier                                                    json.RawMessage
		Anonymous, IsAnonymous, Private, IsPrivate              bool
	}
}

func altBatch(b []byte) ([]altLine, error) {
	b = bytes.TrimSpace(b)
	var rows []json.RawMessage
	if len(b) == 0 || b[0] != '[' || !viewerDocument(b) || json.Unmarshal(b, &rows) != nil || len(rows) > 512 {
		return nil, protocolError
	}
	out := make([]altLine, 0, len(rows))
	for _, row := range rows {
		var v altLine
		if json.Unmarshal(row, &v) == nil && altIdentifier.MatchString(v.ID) && v.SentAt > 0 {
			out = append(out, v)
		}
	}
	return out, nil
}

func (v *altLine) public(room string) bool {
	// The site supports linked rooms and external chat imports. Only the
	// selected channel's own messages may modify this local chat.
	return v.Channel == room && (v.SourceChannel == "" || v.SourceChannel == room) &&
		(v.Source == "" || v.Source == "local" || v.Source == "altstream") &&
		!v.Private && !v.IsPrivate && !v.Hidden && !v.Whisper && !v.Data.Private && !v.Data.IsPrivate
}

func (v *altLine) badges() string {
	var names []string
	if v.IsBroadcaster || v.Roles.Broadcaster {
		names = append(names, "主播")
	}
	if v.IsModerator || v.Roles.Moderator {
		names = append(names, "房管")
	}
	if v.IsSubscriber || v.Roles.Subscriber || v.Roles.ChannelSubscriber || v.Roles.AltstreamSubscriber {
		names = append(names, "订阅")
	}
	if v.Roles.Supporter {
		names = append(names, "支持者")
	}
	if v.Roles.IsBot {
		names = append(names, "机器人")
	}
	return strings.Join(names, " · ")
}

func altPrice(n json.Number, currency string) *chat.Money {
	s := n.String()
	if !altDecimal.MatchString(s) || strings.Trim(s, ".0") == "" || !altCurrency.MatchString(currency) {
		return nil
	}
	return &chat.Money{Decimal: s, Currency: currency}
}

func (v *altLine) event(room string) (chat.Event, bool) {
	if !v.public(room) {
		return chat.Event{}, false
	}
	d := v.Data
	e := chat.Event{EventID: v.ID, RoomID: room, PublishedAt: time.UnixMilli(v.SentAt).UTC()}
	switch v.Type {
	case "delete":
		if v.TargetID != "" && d.TargetID != "" && d.TargetID != v.TargetID {
			return chat.Event{}, false
		}
		e.Clear, e.RelatedID = chat.ClearItem, firstNonempty(v.TargetID, d.TargetID)
		return e, altIdentifier.MatchString(e.RelatedID)
	case "clear":
		e.Clear = chat.ClearRoom
		return e, true
	case "message":
		e.Kind, e.Text = "text", strings.TrimSpace(v.Text)
		if sticker := strings.TrimSpace(v.StickerName); sticker != "" && len(sticker) <= 96 {
			e.Emotes = sticker
			if e.Text == "" {
				e.Kind, e.Text = "emotion", sticker
			}
		}
	case "highlight", "redemption":
		if v.Type == "highlight" {
			e.Kind, e.Text = "super_chat", firstNonempty(d.Text, v.Text)
		} else {
			e.Kind, e.Text = "reward", strings.TrimSpace(d.RewardName+" "+firstNonempty(d.UserInput, v.Text))
		}
		if cost, err := d.Cost.Int64(); err == nil && cost > 0 && strings.TrimSpace(d.PointsName) != "" {
			e.SourceUnits = d.Cost.String() + " " + strings.TrimSpace(d.PointsName)
		}
	case "tip":
		e.Kind, e.Text, e.Amount = "cheer", firstNonempty(d.Message, v.Text, "打赏"), altPrice(d.Amount, d.Currency)
		if e.Amount == nil {
			return chat.Event{}, false
		}
	case "subscription":
		e.Kind, e.Text, e.Amount = "subscription", "订阅", altPrice(d.Amount, d.Currency)
		if tier := stringOrUint(d.Tier); tier != "" && len(tier) <= 64 {
			e.SourceUnits = tier
		}
	case "raid":
		e.Kind, e.Text = "raid", "组团来访"
		if n, err := d.ViewerCount.Int64(); err == nil && n > 0 {
			e.SourceUnits = d.ViewerCount.String() + " 人"
		}
	default:
		return chat.Event{}, false
	}
	anon := v.Anonymous || v.IsAnonymous || d.Anonymous || d.IsAnonymous
	if !anon {
		e.AuthorName = firstNonempty(v.Author, d.From, d.Raider, v.AuthorUsername, d.Username)
		e.AuthorID = firstNonempty(v.AuthorUsername, d.Username)
		e.Badges = v.badges()
	}
	if e.Text == "" || e.AuthorName == "" && !anon {
		return chat.Event{}, false
	}
	if codes := altEmote.FindAllString(e.Text, 24); len(codes) > 0 {
		e.Emotes = strings.TrimSpace(e.Emotes + " " + strings.Join(codes, " "))
	}
	return e, true
}

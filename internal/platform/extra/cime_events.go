package extra

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/chat"
)

// Only carry badge names and emoji codes across the adapter. Never fetch
// an image URL or expose the sender's session ID.
type ciBadge struct {
	Name  string `json:"name"`
	Short string `json:"na"`
}

func ciBadges(badges []ciBadge) string {
	var labels []string
	for _, b := range badges {
		if v := strings.TrimSpace(firstNonempty(b.Name, b.Short)); v != "" {
			labels = append(labels, v)
		}
		if len(labels) >= 16 {
			break
		}
	}
	return strings.Join(labels, " · ")
}

type ciProfile struct {
	Nickname string
	Badges   []ciBadge
}
type ciItem struct {
	Cnt  int
	Type string
}

func ciMoney(value json.Number, currency string) *chat.Money {
	n, err := value.Int64()
	if err != nil || n <= 0 {
		return nil
	}
	return &chat.Money{Decimal: strconv.FormatInt(n, 10), Currency: currency}
}

func ciOfficialEvent(room, channel string, raw []byte) (chat.Event, bool) {
	var v struct {
		Event string
		Data  struct {
			ChannelID                                                              string
			SenderChannelID, Content, MessageTime                                  string
			Profile                                                                ciProfile
			Emojis                                                                 json.RawMessage
			DonationType, DonatorChannelID, DonatorNickname, DonationText          string
			DonatorBadges                                                          []ciBadge
			PayAmount, PayAmountNumber                                             json.Number
			CheeringItems                                                          []ciItem
			SubscriberChannelID, SubscriberChannelName, SubscriptionText, TierName string
			SubscriberBadges                                                       []ciBadge
			TierNo, Month                                                          int
			RewardTitle, DrawnAt                                                   string
			Count                                                                  int
			RepresentativeItemName, Currency                                       string
			ItemCount                                                              int
			TotalAmount                                                            json.Number
		}
	}
	if json.Unmarshal(raw, &v) != nil || channel == "" || v.Data.ChannelID != channel {
		return chat.Event{}, false
	}
	d := v.Data
	e := chat.Event{Platform: "cime", RoomID: room, Emotes: czEmotes(d.Emojis)}
	author := func(id, name string, badges []ciBadge) {
		// Per the API a null ID denotes anonymous. Ignore any stray profile
		// attributes instead of re-identifying the sender from other fields.
		if id != "" {
			e.AuthorID, e.AuthorName, e.Badges = id, name, ciBadges(badges)
		}
	}
	switch v.Event {
	case "CHAT", "GOODS_PURCHASE":
		author(d.SenderChannelID, d.Profile.Nickname, d.Profile.Badges)
		e.Kind, e.Text = "text", d.Content
		e.PublishedAt, _ = time.Parse(time.RFC3339Nano, d.MessageTime)
		if v.Event == "GOODS_PURCHASE" {
			e.Kind = "purchase"
			e.Text = firstNonempty(e.Text, "购买了周边")
			e.SourceUnits = d.RepresentativeItemName
			if d.ItemCount > 1 {
				e.SourceUnits = strings.TrimSpace(fmt.Sprintf("%s · %d 种", e.SourceUnits, d.ItemCount))
			}
			if ciCurrency.MatchString(d.Currency) {
				e.Amount = ciMoney(d.TotalAmount, d.Currency)
			}
		}
	case "DONATION":
		author(d.DonatorChannelID, d.DonatorNickname, d.DonatorBadges)
		amount := d.PayAmount
		if amount == "" {
			amount = d.PayAmountNumber
		}
		e.Amount = ciMoney(amount, "빔")
		if e.Amount == nil || d.PayAmountNumber != "" && d.PayAmountNumber.String() != e.Amount.Decimal {
			return chat.Event{}, false
		}
		e.Kind, e.Text = "gift", d.DonationText
		switch d.DonationType {
		case "CHAT":
			e.Text = firstNonempty(e.Text, "赞助了直播")
		case "VIDEO":
			e.Text = firstNonempty(e.Text, "视频赞助")
		case "CHEERING":
			e.Text = "应援礼物"
			var items []string
			for _, item := range d.CheeringItems {
				if item.Cnt > 0 && item.Type != "" && len(item.Type) < 64 {
					items = append(items, fmt.Sprintf("%s × %d", item.Type, item.Cnt))
				}
				if len(items) >= 16 {
					break
				}
			}
			e.SourceUnits = strings.Join(items, " · ")
		default:
			return chat.Event{}, false
		}
	case "SUBSCRIPTION":
		author(d.SubscriberChannelID, d.SubscriberChannelName, d.SubscriberBadges)
		e.Text = d.SubscriptionText
		czSubscription(&e, d.TierName, d.TierNo, d.Month)
	case "DROPS":
		if d.Count < 1 || d.RewardTitle == "" {
			return chat.Event{}, false
		}
		e.Kind, e.Text, e.SourceUnits = "reward", d.RewardTitle, fmt.Sprintf("%d 人获奖", d.Count)
		e.PublishedAt, _ = time.Parse(time.RFC3339Nano, d.DrawnAt)
	default:
		return chat.Event{}, false
	}
	return e, e.Text != "" || e.Emotes != ""
}

var ciCurrency = regexp.MustCompile("^[A-Z]{3}$")

type ciGuestUser struct {
	Ch struct {
		ID json.RawMessage
		Na string
	}
	Bg []ciBadge
}

func (u ciGuestUser) set(e *chat.Event) {
	var id json.Number
	if json.Unmarshal(u.Ch.ID, &id) == nil && id != "" {
		e.AuthorID = id.String()
	}
	e.AuthorName, e.Badges = u.Ch.Na, ciBadges(u.Bg)
}
func ciWebPacket(room string, raw []byte, emit Emit) error {
	var msg struct {
		Type, ID, Content, EventName, SendTime string
		Sender                                 struct{ Attributes struct{ User string } }
		Attributes                             struct{ Extra, MessageID string }
	}
	if json.Unmarshal(raw, &msg) != nil {
		return protocolError
	}
	e := chat.Event{Platform: "cime", RoomID: room, EventID: msg.ID}
	e.PublishedAt, _ = time.Parse(time.RFC3339Nano, msg.SendTime)
	switch msg.Type {
	case "MESSAGE":
		if msg.Content == "" {
			return nil
		}
		e.Kind, e.Text = "text", msg.Content
		var user ciGuestUser
		if json.Unmarshal([]byte(msg.Sender.Attributes.User), &user) == nil {
			user.set(&e)
		}
	case "EVENT":
		switch msg.EventName {
		case "LIVE_ENDED":
			return chat.ErrEnded
		case "aws:DELETE_MESSAGE":
			if msg.Attributes.MessageID == "" {
				return nil
			}
			e.Kind, e.Text, e.RelatedID = "deletion", "消息已撤回", msg.Attributes.MessageID
		case "SUBSCRIPTION_MESSAGE", "SUBSCRIPTION_GIFT_MESSAGE", "DONATION_CHAT", "DONATION_VIDEO", "DONATION_MISSION", "DONATION_CHEERING":
			var extra struct {
				Msg  string
				Amt  json.Number
				Anon bool
				Prof ciGuestUser
				Cnt  int
				Sub  struct{ Du, Ti int }
			}
			if json.Unmarshal([]byte(msg.Attributes.Extra), &extra) != nil {
				return nil
			}
			if !extra.Anon {
				extra.Prof.set(&e)
			}
			e.Text = extra.Msg
			switch msg.EventName {
			case "SUBSCRIPTION_MESSAGE":
				czSubscription(&e, "", extra.Sub.Ti, extra.Sub.Du)
			case "SUBSCRIPTION_GIFT_MESSAGE":
				if extra.Cnt < 1 {
					return nil
				}
				e.Kind, e.Text, e.SourceUnits = "subscription", firstNonempty(e.Text, "赠送订阅"), fmt.Sprintf("× %d", extra.Cnt)
			default:
				e.Kind, e.Text, e.Amount = "gift", firstNonempty(e.Text, "赞助了直播"), ciMoney(extra.Amt, "빔")
				if e.Amount == nil {
					return nil
				}
			}
		default:
			return nil
		}
	case "ERROR":
		return protocolError
	default:
		return nil
	}
	emit(e)
	return nil
}

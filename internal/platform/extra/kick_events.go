package extra

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/chat"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/platform/kickchat"
)

func kickName(s string) string { return strings.TrimPrefix(s, "App\\Events\\") }

// Some web events use a UUID and others use a numeric transaction ID.
// Keep the original decimal digits, including IDs above 2^53.
func kickID(raw json.RawMessage) string {
	var s string
	if len(raw) == 0 {
		return ""
	}
	if raw[0] == '"' && json.Unmarshal(raw, &s) == nil {
		return strings.TrimSpace(s)
	}
	if _, err := strconv.ParseUint(string(raw), 10, 64); err == nil {
		return string(raw)
	}
	return ""
}

type kickSender struct {
	ID        int64
	Username  string
	Anonymous bool `json:"is_anonymous"`
	Identity  struct{ Badges []kickchat.Badge }
}

func kickEvent(room string, ids kickRoom, name string, raw []byte) (chat.Event, bool) {
	raw = bytes.TrimSpace(raw)
	if len(raw) > 0 && raw[0] == '"' {
		var quoted string
		if json.Unmarshal(raw, &quoted) != nil {
			return chat.Event{}, false
		}
		raw = bytes.TrimSpace([]byte(quoted))
	}
	// Laravel can encode an empty event as an empty list.
	if name == "ChatroomClearEvent" && bytes.Equal(raw, []byte("[]")) {
		raw = []byte("{}")
	}
	if len(raw) == 0 || raw[0] != '{' {
		return chat.Event{}, false
	}
	var d struct {
		ID, Message       json.RawMessage
		MessageID         json.RawMessage `json:"message_id"`
		ThreadParent      json.RawMessage `json:"thread_parent_id"`
		Metadata          json.RawMessage
		Transaction       json.RawMessage `json:"gift_transaction_id"`
		ChatroomID        int64           `json:"chatroom_id"`
		ChannelID         int64           `json:"channel_id"`
		Content, Username string
		Created           string `json:"created_at"`
		Sender, User      kickSender
		Anonymous         bool `json:"is_anonymous"`
		Months            int
		Gifter            string   `json:"gifter_username"`
		Gifted            []string `json:"gifted_usernames"`
		Gift              struct {
			Name, Message string
			Amount        int64
		}
		RewardTitle string `json:"reward_title"`
		Reward      struct {
			Title string
			Cost  *int64
		}
		Status string
		Input  string `json:"user_input"`
	}
	if json.Unmarshal(raw, &d) != nil || (d.ChatroomID != 0 && d.ChatroomID != ids.ID) ||
		(d.ChannelID != 0 && ids.ChannelID > 0 && d.ChannelID != ids.ChannelID) {
		return chat.Event{}, false
	}
	e := chat.Event{RoomID: room, EventID: kickID(d.ID)}
	e.PublishedAt, _ = time.Parse(time.RFC3339Nano, d.Created)
	who := d.Sender
	switch name {
	case "ChatMessageEvent":
		if e.EventID == "" || d.Content == "" {
			return chat.Event{}, false
		}
		e.Kind, e.Text = "text", d.Content
		var meta struct {
			Original struct{ ID json.RawMessage } `json:"original_message"`
		}
		parent := kickID(d.ThreadParent)
		if json.Unmarshal(d.Metadata, &meta) == nil && kickID(meta.Original.ID) != "" {
			parent = kickID(meta.Original.ID)
		}
		kickchat.MarkReply(&e, parent)
	case "ChatroomClearEvent":
		return chat.Event{RoomID: room, Clear: chat.ClearRoom}, true
	case "MessageDeletedEvent", "ChatMessageDeletedEvent":
		var message struct{ ID json.RawMessage }
		if len(d.Message) > 0 && json.Unmarshal(d.Message, &message) != nil {
			return chat.Event{}, false
		}
		target := kickID(message.ID)
		if target == "" {
			target = kickID(d.MessageID)
		}
		if target == "" {
			target = e.EventID
		}
		return chat.Event{RoomID: room, Kind: "deletion", Text: "消息已撤回", RelatedID: target}, target != ""
	case "SubscriptionEvent", "ChannelSubscriptionEvent":
		e.Kind, e.Text = "subscription", "订阅了频道"
		if d.Username != "" {
			who.Username = d.Username
		}
		if d.Months > 0 {
			e.SourceUnits = fmt.Sprintf("%d 个月", d.Months)
		}
	case "GiftedSubscriptionsEvent":
		if len(d.Gifted) == 0 {
			return chat.Event{}, false
		}
		e.Kind, e.Text, e.SourceUnits = "gift", "赠送订阅", fmt.Sprintf("× %d", len(d.Gifted))
		if d.Gifter != "" {
			who.Username = d.Gifter
		} else if d.Username != "" {
			who.Username = d.Username
		}
	case "KicksGifted":
		if d.Gift.Amount <= 0 {
			return chat.Event{}, false
		}
		var note string
		if len(d.Message) > 0 && json.Unmarshal(d.Message, &note) != nil {
			return chat.Event{}, false
		}
		if note == "" {
			note = d.Gift.Message
		}
		e.Kind, e.Text = "gift", strings.TrimSpace(d.Gift.Name+" "+note)
		e.Amount = &chat.Money{Decimal: strconv.FormatInt(d.Gift.Amount, 10), Currency: "KICKs"}
		tx := kickID(d.Transaction)
		if tx == "" {
			tx = e.EventID
		}
		if tx != "" {
			// Preserve replay protection without including the raw payment
			// reference in browser events or saved chat.
			digest := sha256.Sum256([]byte(tx))
			e.EventID = fmt.Sprintf("kicks:%x", digest[:16])
		}
	case "RewardRedeemedEvent":
		title := d.RewardTitle
		if title == "" {
			title = d.Reward.Title
		}
		if strings.TrimSpace(title) == "" || (d.Status != "" && d.Status != "accepted") || (d.Reward.Cost != nil && *d.Reward.Cost < 0) {
			return chat.Event{}, false
		}
		if who.Username == "" {
			who = d.User
		}
		e.Kind, e.Text = "reward", strings.TrimSpace(title+" "+d.Input)
		e.EventID = kickchat.RewardID(e.EventID)
		if d.Reward.Cost != nil {
			e.SourceUnits = fmt.Sprintf("%d 频道积分", *d.Reward.Cost)
		}
	default:
		return chat.Event{}, false
	}
	if !d.Anonymous && !who.Anonymous {
		e.AuthorName = who.Username
		if who.ID > 0 {
			e.AuthorID = strconv.FormatInt(who.ID, 10)
		}
		kickchat.Decorate(&e, who.Identity.Badges)
	}
	return e, true
}

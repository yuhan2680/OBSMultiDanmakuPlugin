package youtube

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/chat"
	pb "github.com/yuhan2680/OBSMultiDanmakuPlugin/proto/youtube"
	yt "google.golang.org/api/youtube/v3"
)

func moneyMicros(amount uint64, currency string) *chat.Money {
	if currency == "" {
		return nil
	}
	decimal := strconv.FormatUint(amount/1000000, 10)
	if fraction := amount % 1000000; fraction != 0 {
		decimal += "." + strings.TrimRight(fmt.Sprintf("%06d", fraction), "0")
	}
	return &chat.Money{Decimal: decimal, Currency: currency}
}
func baseEvent(video, id, authorID, authorName, published, display string) chat.Event {
	stamp, _ := time.Parse(time.RFC3339Nano, published)
	return chat.Event{Platform: "youtube", RoomID: video, EventID: id, AuthorID: authorID, AuthorName: authorName, PublishedAt: stamp, ReceivedAt: time.Now().UTC(), Kind: "unknown", Text: display}
}
func emitEvent(e chat.Event, emit func(chat.Event)) {
	if e.EventID == "" {
		return
	}
	if e.Text == "" {
		switch e.Kind {
		case "membership":
			e.Text = "频道会员活动"
		case "super_chat":
			e.Text = "Super Chat"
		case "super_sticker":
			e.Text = "Super Sticker"
		case "gift":
			e.Text = "YouTube 礼物"
		case "deletion":
			e.Text = "消息已删除"
		default:
			return
		}
	}
	emit(e)
}
func grpcItem(item *pb.LiveChatMessage, video, room string, emit func(chat.Event)) bool {
	s := item.GetSnippet()
	if s == nil || s.GetLiveChatId() != "" && s.GetLiveChatId() != room {
		return false
	}
	a := item.GetAuthorDetails()
	e := baseEvent(video, item.GetId(), a.GetChannelId(), a.GetDisplayName(), s.GetPublishedAt(), s.GetDisplayMessage())
	switch s.GetType() {
	case pb.LiveChatMessageSnippet_TypeWrapper_CHAT_ENDED_EVENT:
		return true
	case pb.LiveChatMessageSnippet_TypeWrapper_TOMBSTONE:
		return false
	case pb.LiveChatMessageSnippet_TypeWrapper_TEXT_MESSAGE_EVENT:
		e.Kind = "text"
		if body := s.GetTextMessageDetails().GetMessageText(); body != "" {
			e.Text = body
		}
	case pb.LiveChatMessageSnippet_TypeWrapper_SUPER_CHAT_EVENT:
		e.Kind = "super_chat"
		d := s.GetSuperChatDetails()
		if d != nil {
			if d.AmountMicros != nil {
				e.Amount = moneyMicros(d.GetAmountMicros(), d.GetCurrency())
			}
			if d.GetUserComment() != "" {
				e.Text = d.GetUserComment()
			}
		}
	case pb.LiveChatMessageSnippet_TypeWrapper_SUPER_STICKER_EVENT:
		e.Kind = "super_sticker"
		d := s.GetSuperStickerDetails()
		if d != nil && d.AmountMicros != nil {
			e.Amount = moneyMicros(d.GetAmountMicros(), d.GetCurrency())
		}
	case pb.LiveChatMessageSnippet_TypeWrapper_NEW_SPONSOR_EVENT, pb.LiveChatMessageSnippet_TypeWrapper_MEMBER_MILESTONE_CHAT_EVENT, pb.LiveChatMessageSnippet_TypeWrapper_MEMBERSHIP_GIFTING_EVENT, pb.LiveChatMessageSnippet_TypeWrapper_GIFT_MEMBERSHIP_RECEIVED_EVENT:
		e.Kind = "membership"
		e.RelatedID = s.GetGiftMembershipReceivedDetails().GetAssociatedMembershipGiftingMessageId()
	case pb.LiveChatMessageSnippet_TypeWrapper_GIFT_EVENT:
		e.Kind = "gift"
		d := s.GetGiftDetails()
		if d.GetGiftName() != "" {
			e.Text = d.GetGiftName()
		}
		if d.GetJewelsAmount() > 0 {
			e.SourceUnits = fmt.Sprintf("%d Jewels", d.GetJewelsAmount())
		}
	}
	emitEvent(e, emit)
	return false
}
func restItem(item *yt.LiveChatMessage, video, room string, emit func(chat.Event)) bool {
	if item == nil || item.Snippet == nil {
		return false
	}
	s := item.Snippet
	if s.LiveChatId != "" && s.LiveChatId != room {
		return false
	}
	var name, id string
	if a := item.AuthorDetails; a != nil {
		id = a.ChannelId
		name = a.DisplayName
	}
	e := baseEvent(video, item.Id, id, name, s.PublishedAt, s.DisplayMessage)
	switch s.Type {
	case "chatEndedEvent":
		return true
	case "tombstone":
		return false
	case "textMessageEvent":
		e.Kind = "text"
		if d := s.TextMessageDetails; d != nil && d.MessageText != "" {
			e.Text = d.MessageText
		}
	case "superChatEvent":
		e.Kind = "super_chat"
		if d := s.SuperChatDetails; d != nil {
			e.Amount = moneyMicros(d.AmountMicros, d.Currency)
			if d.UserComment != "" {
				e.Text = d.UserComment
			}
		}
	case "superStickerEvent":
		e.Kind = "super_sticker"
		if d := s.SuperStickerDetails; d != nil {
			e.Amount = moneyMicros(d.AmountMicros, d.Currency)
		}
	case "newSponsorEvent", "memberMilestoneChatEvent", "membershipGiftingEvent", "giftMembershipReceivedEvent":
		e.Kind = "membership"
		if d := s.GiftMembershipReceivedDetails; d != nil {
			e.RelatedID = d.AssociatedMembershipGiftingMessageId
		}
	case "giftEvent":
		e.Kind = "gift"
		if d := s.GiftDetails; d != nil {
			if d.GiftName != "" {
				e.Text = d.GiftName
			}
			if d.JewelsAmount > 0 {
				e.SourceUnits = fmt.Sprintf("%d Jewels", d.JewelsAmount)
			}
		}
	case "messageDeletedEvent":
		e.Kind = "deletion"
		if d := s.MessageDeletedDetails; d != nil {
			e.RelatedID = d.DeletedMessageId
		}
	case "messageRetractedEvent":
		e.Kind = "deletion"
		if d := s.MessageRetractedDetails; d != nil {
			e.RelatedID = d.RetractedMessageId
		}
	}
	emitEvent(e, emit)
	return false
}

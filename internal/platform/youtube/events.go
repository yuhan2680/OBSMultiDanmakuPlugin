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

func authorBadges(owner, mod, member, verified bool) string {
	var labels []string
	if owner {
		labels = append(labels, "主播")
	}
	if mod {
		labels = append(labels, "房管")
	}
	if member {
		labels = append(labels, "会员")
	}
	if verified {
		labels = append(labels, "已验证")
	}
	return strings.Join(labels, " · ")
}

func memberLevel(e *chat.Event, label, level string, count int64, unit, comment string) {
	e.Kind = "membership"
	var parts []string
	if label != "" {
		parts = append(parts, label)
	}
	if level = strings.TrimSpace(level); level != "" {
		parts = append(parts, level)
	}
	if count > 0 {
		parts = append(parts, strconv.FormatInt(count, 10)+unit)
	}
	e.SourceUnits = strings.Join(parts, " · ")
	if strings.TrimSpace(comment) != "" {
		e.Text = comment
	}
}

func newMember(e *chat.Event, level string, upgrade bool) {
	label := "加入会员"
	if upgrade {
		label = "会员升级"
	}
	memberLevel(e, label, level, 0, "", "")
}

func youtubeGift(e *chat.Event, name, alt string, jewels, combo int64) {
	e.Kind = "gift"
	if strings.TrimSpace(name) != "" {
		e.Text = name
	} else if strings.TrimSpace(alt) != "" {
		e.Text = alt
	}
	if jewels > 0 {
		e.SourceUnits = fmt.Sprintf("%d Jewels", jewels)
	}
	giftStreak(e, combo)
}

func giftStreak(e *chat.Event, combo int64) {
	// The API reports the streak separately. It need not represent
	// additional purchases, so never multiply the reported Jewels.
	if combo > 0 {
		e.GiftCombo = combo
	}
	if combo > 1 {
		if e.SourceUnits != "" {
			e.SourceUnits += " · "
		}
		e.SourceUnits += fmt.Sprintf("连击 ×%d", combo)
	}
}

func purchase(e *chat.Event, amount uint64, currency, display, comment string) {
	if amount > 0 {
		e.Amount = moneyMicros(amount, currency)
	}
	if e.Amount == nil {
		e.SourceUnits = display
	}
	if strings.TrimSpace(comment) != "" {
		e.Text = comment
	}
}

// YouTube reuses the removed message's ID for tombstones. Publishing it
// as a regular event would collide with the item it is meant to remove.
func tombstone(video, id, room, actual string, emit func(chat.Event)) {
	if room != "" && room == actual && strings.TrimSpace(id) != "" && len(id) <= 512 {
		emit(chat.Event{Platform: "youtube", RoomID: video, Clear: chat.ClearItem, RelatedID: id})
	}
}

// The author of userBannedEvent is the moderator. Only an explicit
// permanent hide identifies whose earlier comments to stop displaying.
// A temporary timeout only prevents posting and is never a clear command.
func hiddenAuthor(e chat.Event, target, room, actual string, emit func(chat.Event)) {
	if room != "" && room == actual && strings.TrimSpace(target) != "" && len(target) <= 512 && !e.PublishedAt.IsZero() {
		emit(chat.Event{Platform: "youtube", RoomID: e.RoomID, Clear: chat.ClearUserComments,
			AuthorID: target, PublishedAt: e.PublishedAt})
	}
}

func grpcItem(item *pb.LiveChatMessage, video, room string, emit func(chat.Event)) bool {
	s := item.GetSnippet()
	if s == nil || s.GetLiveChatId() != "" && s.GetLiveChatId() != room {
		return false
	}
	a := item.GetAuthorDetails()
	e := baseEvent(video, item.GetId(), a.GetChannelId(), a.GetDisplayName(), s.GetPublishedAt(), s.GetDisplayMessage())
	if e.AuthorID == "" {
		e.AuthorID = s.GetAuthorChannelId()
	}
	e.Badges = authorBadges(a.GetIsChatOwner(), a.GetIsChatModerator(), a.GetIsChatSponsor(), a.GetIsVerified())
	switch s.GetType() {
	case pb.LiveChatMessageSnippet_TypeWrapper_CHAT_ENDED_EVENT:
		return true
	case pb.LiveChatMessageSnippet_TypeWrapper_TOMBSTONE:
		tombstone(video, item.GetId(), room, s.GetLiveChatId(), emit)
		return false
	case pb.LiveChatMessageSnippet_TypeWrapper_USER_BANNED_EVENT:
		d := s.GetUserBannedDetails()
		// GetBanType alone returns PERMANENT when the optional field is absent.
		if d != nil && d.BanType != nil && d.GetBanType() == pb.LiveChatUserBannedMessageDetails_BanTypeWrapper_PERMANENT {
			hiddenAuthor(e, d.GetBannedUserDetails().GetChannelId(), room, s.GetLiveChatId(), emit)
		}
		return false
	case pb.LiveChatMessageSnippet_TypeWrapper_TEXT_MESSAGE_EVENT:
		e.Kind = "text"
		if body := s.GetTextMessageDetails().GetMessageText(); body != "" {
			e.Text = body
		}
	case pb.LiveChatMessageSnippet_TypeWrapper_SUPER_CHAT_EVENT:
		e.Kind = "super_chat"
		d := s.GetSuperChatDetails()
		purchase(&e, d.GetAmountMicros(), d.GetCurrency(), d.GetAmountDisplayString(), d.GetUserComment())
	case pb.LiveChatMessageSnippet_TypeWrapper_SUPER_STICKER_EVENT:
		e.Kind = "super_sticker"
		d := s.GetSuperStickerDetails()
		purchase(&e, d.GetAmountMicros(), d.GetCurrency(), d.GetAmountDisplayString(), d.GetSuperStickerMetadata().GetAltText())
	case pb.LiveChatMessageSnippet_TypeWrapper_NEW_SPONSOR_EVENT:
		d := s.GetNewSponsorDetails()
		newMember(&e, d.GetMemberLevelName(), d.GetIsUpgrade())
	case pb.LiveChatMessageSnippet_TypeWrapper_MEMBER_MILESTONE_CHAT_EVENT:
		d := s.GetMemberMilestoneChatDetails()
		memberLevel(&e, "会员里程碑", d.GetMemberLevelName(), int64(d.GetMemberMonth()), " 个月", d.GetUserComment())
	case pb.LiveChatMessageSnippet_TypeWrapper_MEMBERSHIP_GIFTING_EVENT:
		d := s.GetMembershipGiftingDetails()
		memberLevel(&e, "赠送会员", d.GetGiftMembershipsLevelName(), int64(d.GetGiftMembershipsCount()), " 份", "")
	case pb.LiveChatMessageSnippet_TypeWrapper_GIFT_MEMBERSHIP_RECEIVED_EVENT:
		d := s.GetGiftMembershipReceivedDetails()
		memberLevel(&e, "获赠会员", d.GetMemberLevelName(), 0, "", "")
		e.RelatedID = d.GetAssociatedMembershipGiftingMessageId()
	case pb.LiveChatMessageSnippet_TypeWrapper_GIFT_EVENT:
		d := s.GetGiftDetails()
		youtubeGift(&e, d.GetGiftName(), d.GetAltText(), int64(d.GetJewelsAmount()), int64(d.GetComboCount()))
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
	e := baseEvent(video, item.Id, s.AuthorChannelId, "", s.PublishedAt, s.DisplayMessage)
	if a := item.AuthorDetails; a != nil {
		if a.ChannelId != "" {
			e.AuthorID = a.ChannelId
		}
		e.AuthorName = a.DisplayName
		e.Badges = authorBadges(a.IsChatOwner, a.IsChatModerator, a.IsChatSponsor, a.IsVerified)
	}
	switch s.Type {
	case "chatEndedEvent":
		return true
	case "tombstone":
		tombstone(video, item.Id, room, s.LiveChatId, emit)
		return false
	case "userBannedEvent":
		if d := s.UserBannedDetails; d != nil && d.BanType == "permanent" && d.BannedUserDetails != nil {
			hiddenAuthor(e, d.BannedUserDetails.ChannelId, room, s.LiveChatId, emit)
		}
		return false
	case "textMessageEvent":
		e.Kind = "text"
		if d := s.TextMessageDetails; d != nil && d.MessageText != "" {
			e.Text = d.MessageText
		}
	case "superChatEvent":
		e.Kind = "super_chat"
		if d := s.SuperChatDetails; d != nil {
			purchase(&e, d.AmountMicros, d.Currency, d.AmountDisplayString, d.UserComment)
		}
	case "superStickerEvent":
		e.Kind = "super_sticker"
		if d := s.SuperStickerDetails; d != nil {
			var alt string
			if d.SuperStickerMetadata != nil {
				alt = d.SuperStickerMetadata.AltText
			}
			purchase(&e, d.AmountMicros, d.Currency, d.AmountDisplayString, alt)
		}
	case "newSponsorEvent":
		e.Kind = "membership"
		if d := s.NewSponsorDetails; d != nil {
			newMember(&e, d.MemberLevelName, d.IsUpgrade)
		}
	case "memberMilestoneChatEvent":
		e.Kind = "membership"
		if d := s.MemberMilestoneChatDetails; d != nil {
			memberLevel(&e, "会员里程碑", d.MemberLevelName, d.MemberMonth, " 个月", d.UserComment)
		}
	case "membershipGiftingEvent":
		e.Kind = "membership"
		if d := s.MembershipGiftingDetails; d != nil {
			memberLevel(&e, "赠送会员", d.GiftMembershipsLevelName, d.GiftMembershipsCount, " 份", "")
		}
	case "giftMembershipReceivedEvent":
		e.Kind = "membership"
		if d := s.GiftMembershipReceivedDetails; d != nil {
			memberLevel(&e, "获赠会员", d.MemberLevelName, 0, "", "")
			e.RelatedID = d.AssociatedMembershipGiftingMessageId
		}
	case "giftEvent":
		e.Kind = "gift"
		if d := s.GiftDetails; d != nil {
			youtubeGift(&e, d.GiftName, d.AltText, d.JewelsAmount, d.ComboCount)
		}
	case "messageDeletedEvent", "messageRetractedEvent":
		// Older REST responses include separate actor and target IDs.
		// A deletion never needs to reveal the acting moderator.
		var target string
		if s.Type == "messageDeletedEvent" && s.MessageDeletedDetails != nil {
			target = s.MessageDeletedDetails.DeletedMessageId
		}
		if s.Type == "messageRetractedEvent" && s.MessageRetractedDetails != nil {
			target = s.MessageRetractedDetails.RetractedMessageId
		}
		if strings.TrimSpace(target) == "" {
			return false
		}
		if target == e.EventID || e.EventID == "" {
			tombstone(video, target, room, s.LiveChatId, emit)
			return false
		}
		e.Kind, e.RelatedID = "deletion", target
		e.AuthorID, e.AuthorName, e.Badges, e.Text = "", "", "", ""
	}
	emitEvent(e, emit)
	return false
}

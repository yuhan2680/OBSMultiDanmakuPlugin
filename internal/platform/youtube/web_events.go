package youtube

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf16"

	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/chat"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/platform/yticon"
)

type webText struct {
	SimpleText string
	Runs       []struct {
		Text  string
		Emoji *struct {
			EmojiID       string
			Shortcuts     []string
			IsCustomEmoji json.RawMessage
			Image         json.RawMessage
		}
	}
}

func (t webText) String() string {
	return t.render(nil, "")
}

func (t webText) render(message *chat.Event, prefix string) string {
	if len(t.Runs) == 0 {
		return t.SimpleText
	}
	var b strings.Builder
	offset := 0
	for _, ch := range prefix {
		offset += utf16.RuneLen(ch)
	}
	for _, r := range t.Runs {
		part := r.Text
		if emoji := r.Emoji; emoji != nil {
			part = emoji.EmojiID
			if len(emoji.Shortcuts) > 0 {
				part = emoji.Shortcuts[0]
				if message != nil && string(emoji.IsCustomEmoji) == "true" && offset < 4096 && (message.Icons == nil || len(*message.Icons) < 8) {
					addWebIcon(message, part, emoji.Image, offset)
				}
			}
		}
		b.WriteString(part)
		if message != nil {
			for _, ch := range part {
				offset += utf16.RuneLen(ch)
			}
		}
	}
	return b.String()
}

// Optional image metadata must not suppress a valid text message.
func addWebIcon(e *chat.Event, code string, raw json.RawMessage, offset int) {
	var image struct{ Thumbnails []struct{ URL string } }
	if len(raw) == 0 || len(raw) > 8192 || json.Unmarshal(raw, &image) != nil {
		return
	}
	for _, thumbnail := range image.Thumbnails {
		if file := yticon.File(code, thumbnail.URL); file != "" {
			e.AddIconAt(code, file, offset)
			return
		}
	}
}

type webItem struct {
	GiftName                                                                               json.RawMessage
	GiftAmountText, AmountText, ComboCountText                                             webText
	ComboCount, GiftComboCount                                                             json.Number
	ID, AuthorExternalChannelID, TimestampUsec                                             string
	Message, AuthorName, PurchaseAmountText, HeaderPrimaryText, HeaderSubtext, PrimaryText webText
	Sticker                                                                                struct {
		Accessibility struct{ AccessibilityData struct{ Label string } }
	}
	Header struct {
		LiveChatSponsorshipsHeaderRenderer struct{ AuthorName, PrimaryText webText }
	}
	AuthorBadges []struct{ LiveChatAuthorBadgeRenderer struct{ Tooltip string } }
}

func webGift(e *chat.Event, item webItem) bool {
	var label string
	if len(item.GiftName) > 0 && json.Unmarshal(item.GiftName, &label) != nil {
		var name webText
		if json.Unmarshal(item.GiftName, &name) != nil {
			return false
		}
		label = name.String()
	}
	if label = strings.TrimSpace(label); label != "" {
		e.Text = label
	}
	if strings.TrimSpace(e.Text) == "" {
		return false
	}
	// These are localized labels, not a catalog price or a currency.
	for _, v := range []webText{item.GiftAmountText, item.PurchaseAmountText, item.AmountText} {
		if units := strings.TrimSpace(v.String()); units != "" {
			e.SourceUnits = units
			break
		}
	}
	for _, value := range []string{item.ComboCount.String(), item.GiftComboCount.String(), item.ComboCountText.String()} {
		if n, err := strconv.ParseInt(strings.TrimSpace(value), 10, 32); err == nil && n > 0 {
			giftStreak(e, n)
			break
		}
	}
	return true
}

type webAction struct {
	AddChatItemAction     *struct{ Item map[string]json.RawMessage }
	ReplaceChatItemAction *struct {
		TargetItemID    string
		ReplacementItem map[string]json.RawMessage
	}
	MarkChatItemAsDeletedAction, RemoveChatItemAction *struct{ TargetItemID string }
	MarkChatItemsByAuthorAsDeletedAction              *struct{ ExternalChannelID string }
}

// Process author-wide removals against the shared buffer. A per-connection
// index loses the IDs of comments that arrived before a reconnect.
func webChatAction(video string, a webAction, emit func(chat.Event)) {
	deleted := func(id string) {
		if id == "" || len(id) > 490 {
			return
		}
		emitEvent(chat.Event{Platform: "youtube", RoomID: video, Kind: "deletion", EventID: "web-deleted:" + id, RelatedID: id, ReceivedAt: time.Now().UTC()}, emit)
	}
	switch {
	case a.MarkChatItemAsDeletedAction != nil:
		deleted(a.MarkChatItemAsDeletedAction.TargetItemID)
		return
	case a.RemoveChatItemAction != nil:
		deleted(a.RemoveChatItemAction.TargetItemID)
		return
	case a.MarkChatItemsByAuthorAsDeletedAction != nil:
		author := a.MarkChatItemsByAuthorAsDeletedAction.ExternalChannelID
		if strings.TrimSpace(author) != "" && len(author) <= 512 {
			emit(chat.Event{Platform: "youtube", RoomID: video, Clear: chat.ClearUser, AuthorID: author})
		}
		return
	}
	var renderers map[string]json.RawMessage
	switch {
	case a.AddChatItemAction != nil:
		renderers = a.AddChatItemAction.Item
	case a.ReplaceChatItemAction != nil:
		renderers = a.ReplaceChatItemAction.ReplacementItem
		if _, ok := renderers["liveChatPlaceholderItemRenderer"]; ok {
			deleted(a.ReplaceChatItemAction.TargetItemID)
			return
		}
	default:
		return
	}
	for renderer, data := range renderers {
		var kind string
		switch renderer {
		case "liveChatTextMessageRenderer":
			kind = "text"
		case "liveChatPaidMessageRenderer":
			kind = "super_chat"
		case "liveChatPaidStickerRenderer":
			kind = "super_sticker"
		case "liveChatGiftMessageRenderer", "liveChatGiftItemRenderer", "liveChatGiftRenderer":
			kind = "gift"
		case "liveChatMembershipItemRenderer", "liveChatSponsorshipsGiftPurchaseAnnouncementRenderer", "liveChatSponsorshipsGiftRedemptionAnnouncementRenderer":
			kind = "membership"
		default:
			continue
		}
		var item webItem
		if json.Unmarshal(data, &item) != nil || item.ID == "" || len(item.ID) > 490 || len(item.AuthorExternalChannelID) > 512 {
			return
		}
		e := baseEvent(video, item.ID, item.AuthorExternalChannelID, item.AuthorName.String(), "", "")
		e.Kind = kind
		if stamp, err := strconv.ParseInt(item.TimestampUsec, 10, 64); err == nil && stamp > 0 && stamp < 253402300800000000 {
			e.PublishedAt = time.UnixMicro(stamp).UTC()
		}
		var badges strings.Builder
		for _, b := range item.AuthorBadges {
			if label := b.LiveChatAuthorBadgeRenderer.Tooltip; label != "" {
				if badges.Len()+len(label)+2 > 512 {
					break
				}
				if badges.Len() != 0 {
					badges.WriteString(", ")
				}
				badges.WriteString(label)
			}
		}
		e.Badges = badges.String()
		switch kind {
		case "text":
			e.Text = item.Message.render(&e, "")
		case "gift":
			e.Text = item.Message.String()
			if a.ReplaceChatItemAction != nil && a.ReplaceChatItemAction.TargetItemID != item.ID {
				return
			}
			if !webGift(&e, item) {
				return
			}
		case "super_chat", "super_sticker":
			// The page renders a localized price. A "$" symbol alone doesn't
			// distinguish AUD, CAD, USD, etc. Preserve exactly what it displays.
			e.SourceUnits = item.PurchaseAmountText.String()
			if kind == "super_sticker" {
				e.Text = item.Sticker.Accessibility.AccessibilityData.Label
			} else {
				e.Text = item.Message.render(&e, "")
			}
		case "membership":
			header := item.Header.LiveChatSponsorshipsHeaderRenderer
			if e.AuthorName == "" {
				e.AuthorName = header.AuthorName.String()
			}
			texts := []string{}
			for _, part := range []string{header.PrimaryText.String(), item.HeaderPrimaryText.String(), item.HeaderSubtext.String(), item.PrimaryText.String()} {
				if part != "" {
					texts = append(texts, part)
				}
			}
			e.Text = strings.Join(texts, " · ")
			prefix := e.Text
			if prefix != "" {
				prefix += " · "
			}
			if body := item.Message.render(&e, prefix); body != "" {
				e.Text = prefix + body
			}
		}
		emitEvent(e, emit)
		return
	}
}

type webBatch struct {
	Actions       []webAction
	Continuations webCursors
}

func webPoll(ctx context.Context, client *http.Client, page webPage, video string, cursor webContinuation, emit func(chat.Event), state func(string, string)) error {
	connected := false
	for {
		body, err := json.Marshal(struct {
			Context      webClientContext `json:"context"`
			Continuation string           `json:"continuation"`
		}{page.context, cursor.Continuation})
		if err != nil {
			return errWebFormat
		}
		req, err := http.NewRequest(http.MethodPost, webOrigin+"/youtubei/v1/live_chat/get_live_chat?prettyPrint=false", bytes.NewReader(body))
		if err != nil {
			return errWebFormat
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Origin", webOrigin)
		req.Header.Set("Referer", webOrigin+"/watch?v="+video)
		req.Header.Set("X-Youtube-Client-Version", page.context.Client.ClientVersion)
		if page.clientNumber != "" {
			req.Header.Set("X-Youtube-Client-Name", page.clientNumber)
		}
		if visitor := page.context.Client.VisitorData; visitor != "" {
			req.Header.Set("X-Goog-Visitor-Id", visitor)
		}
		data, err := webFetch(ctx, client, req, 4<<20)
		if err != nil {
			return err
		}
		var reply struct {
			Error                *struct{ Code int }
			ContinuationContents struct{ LiveChatContinuation *webBatch }
		}
		if json.Unmarshal(data, &reply) != nil {
			return errWebFormat
		}
		if reply.Error != nil {
			return errWebAccess
		}
		batch := reply.ContinuationContents.LiveChatContinuation
		if batch == nil {
			return errWebFormat
		}
		if !connected {
			state("CONNECTED", "YouTube 网页公开聊天")
			connected = true
		}
		for _, action := range batch.Actions {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			webChatAction(video, action, emit)
		}
		next, ok := batch.Continuations.next()
		if !ok {
			if len(batch.Continuations) > 0 {
				return errWebFormat
			}
			return errWebEnded
		}
		if next.Continuation == cursor.Continuation && next.TimeoutMs == 0 && len(batch.Actions) == 0 {
			return fmt.Errorf("YouTube 网页暂未提供新的聊天页：%w", chat.ErrWaiting)
		}
		cursor = next
		delay := max(1*time.Second, time.Duration(next.TimeoutMs)*time.Millisecond)
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(delay):
		}
	}
}

package youtube

import (
	"encoding/json"
	"fmt"
	"testing"

	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/chat"
)

func TestYouTubeWebGiftLabelsAndUpdates(t *testing.T) {
	const add = `{"addChatItemAction":{"item":{"%s":{"id":"west","authorExternalChannelId":"author","authorName":{"simpleText":"A"},%s}}}}`
	const replace = `{"replaceChatItemAction":{"targetItemId":"%s","replacementItem":{"liveChatGiftMessageRenderer":{"id":"west","authorExternalChannelId":"author","authorName":{"simpleText":"A"},"giftName":"balloon","giftAmountText":{"simpleText":"80 Jewels"},"comboCount":3}}}}`
	parse := func(raw string, emit func(chat.Event)) {
		t.Helper()
		var a webAction
		if err := json.Unmarshal([]byte(raw), &a); err != nil {
			t.Fatal(err)
		}
		webChatAction("video", a, emit)
	}
	for _, tt := range []struct {
		renderer, part, text, units string
		count                       int64
	}{
		{"liveChatGiftMessageRenderer", `"giftName":{"simpleText":"balloon"},"giftAmountText":{"simpleText":"60 Jewels"},"comboCount":1`, "balloon", "60 Jewels", 1},
		{"liveChatGiftItemRenderer", `"giftName":"present","purchaseAmountText":{"simpleText":"80 宝石"},"giftComboCount":"2"`, "present", "80 宝石 · 连击 ×2", 2},
		{"liveChatGiftRenderer", `"message":{"runs":[{"text":"a gift"}]},"amountText":{"runs":[{"text":"90 Jewels"}]},"comboCountText":{"simpleText":"3"}`, "a gift", "90 Jewels · 连击 ×3", 3},
		{"liveChatGiftMessageRenderer", `"message":{"simpleText":"a rose"}`, "a rose", "", 0},
	} {
		n := 0
		parse(fmt.Sprintf(add, tt.renderer, tt.part), func(e chat.Event) {
			n++
			if e.Text != tt.text || e.Amount != nil || e.SourceUnits != tt.units || e.GiftCombo != tt.count || e.EventID != "west" ||
				e.Kind != "gift" || e.AuthorName != "A" || e.AuthorID != "author" {
				t.Fatal(e)
			}
		})
		if n != 1 {
			t.Fatal("gift count", n)
		}
	}
	unexpected := func(e chat.Event) { t.Fatal("unexpected gift", e) }
	parse(fmt.Sprintf(replace, "other"), unexpected)
	parse(fmt.Sprintf(add, "liveChatGiftMessageRenderer", `"giftAmountText":{"simpleText":"$500"}`), unexpected)
	parse(fmt.Sprintf(add, "liveChatGiftMessageRenderer", `"giftName":42`), unexpected)
	parse(fmt.Sprintf(add, "liveChatGiftMessageRenderer", `"giftName":"A","comboCount":{}`), unexpected)
	b := chat.NewBuffer()
	parse(fmt.Sprintf(add, "liveChatGiftMessageRenderer", `"giftName":{"simpleText":"balloon"},"giftAmountText":{"simpleText":"40 Jewels"},"comboCount":1`), b.Publish)
	parse(fmt.Sprintf(replace, "west"), b.Publish)
	past, _, stop := b.Subscribe()
	stop()
	if len(past) != 1 || past[0].Updated || past[0].GiftCombo != 3 || past[0].SourceUnits != "80 Jewels · 连击 ×3" {
		t.Fatal(past)
	}
	parse(`{"markChatItemAsDeletedAction":{"targetItemId":"west"}}`, b.Publish)
	parse(fmt.Sprintf(replace, "west"), b.Publish)
	past, _, stop = b.Subscribe()
	stop()
	if len(past) != 1 || past[0].Kind != "deletion" {
		t.Fatal("gift resurrected after deletion")
	}
}

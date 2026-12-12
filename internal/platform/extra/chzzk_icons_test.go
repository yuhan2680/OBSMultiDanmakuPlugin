package extra

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/chat"
)

func TestChzzkNativeChatAndDonationEmotes(t *testing.T) {
	const body = `🎵안{:Hi:}{:ok:}好{:Hi:} {:bad:} https://example.org/{:ok:}`
	const images = `{"Hi":"https://nng-phinf.pstatic.net/glive/subscription/emoji/` + testCzRoom + `/1/Hi.png?type=f60_60","ok":"https://ssl.pstatic.net/static/nng/glive/icon/b_07.gif","bad":"https://example.org/d_45.gif"}`
	for _, tt := range []struct{ protocol, kind, wire string }{
		{"web", "text", `{"uid":"x","cid":"chat","msgTypeCode":1,"msg":"` + body + `","extras":{"emojis":` + images + `}}`},
		{"web", "gift", `{"uid":"x","cid":"chat","msgTypeCode":10,"msg":"` + body + `","extras":{"emojis":` + images + `,"payAmount":500,"isAnonymous":true}}`},
		{"official", "text", `{"channelId":"` + testCzRoom + `","content":"` + body + `","senderChannelId":"x","emojis":` + images + `}`},
		{"official", "gift", `{"channelId":"` + testCzRoom + `","donationText":"` + body + `","donatorChannelId":"x","emojis":` + images + `,"payAmount":500,"isAnonymous":true}`},
	} {
		t.Run(tt.protocol+"-"+tt.kind, func(t *testing.T) {
			var e chat.Event
			var ok bool
			if tt.protocol == "web" {
				e, ok = czWebMessage(testCzRoom, "chat", []byte(tt.wire))
			} else {
				kind := "CHAT"
				if tt.kind == "gift" {
					kind = "DONATION"
				}
				e, ok = czOfficialEvent(testCzRoom, kind, json.RawMessage(tt.wire))
			}
			if !ok || e.Text != body || e.Kind != tt.kind || e.Icons == nil || len(*e.Icons) != 3 {
				t.Fatalf("wrong event or bound icons: %v, %v, %v", ok, e.Kind, e.Icons)
			}
			if tt.kind == "gift" && (e.AuthorID != "" || e.AuthorName != "" || e.Amount == nil || e.Amount.Decimal != "500") {
				t.Fatal("donation identity or value changed")
			}
			icons := *e.Icons
			if icons[0].File != "1/Hi.png" || icons[0].Offset != 3 || icons[1].Offset != 9 || icons[2].Offset != 16 || icons[0].ID != icons[2].ID || icons[0].ID == icons[1].ID {
				t.Fatal("wrong UTF-16 position or mapping", icons)
			}
			raw, _ := json.Marshal(e)
			if strings.Contains(string(raw), "pstatic") || strings.Contains(string(raw), "Hi.png") || strings.Contains(string(raw), "b_07") {
				t.Fatal("image origin escaped adapter")
			}
			e.Protocol, e.EventID = tt.protocol, "fixture"
			b := chat.NewBuffer()
			b.Publish(e)
			if len(b.RecentIcons("chzzk", testCzRoom, tt.protocol, 24)) != 2 || b.Snapshot("chzzk")[0].Icons != nil {
				t.Fatal("not scoped to live display")
			}
			b.Publish(chat.Event{Platform: "chzzk", Protocol: tt.protocol, Kind: "deletion", RoomID: testCzRoom, RelatedID: e.EventID, Text: "removed"})
			if len(b.RecentIcons("chzzk", testCzRoom, tt.protocol, 24)) != 0 {
				t.Fatal("retracted image still selectable")
			}
			for _, source := range []string{"browser", "local"} {
				e.Protocol, e.EventID = source, source
				b.Publish(e)
				if len(b.RecentIcons("chzzk", testCzRoom, source, 24)) != 0 {
					t.Fatal("image from relay")
				}
			}
		})
	}
}

func TestChzzkNativeIconsRequireDisplayedToken(t *testing.T) {
	raw := json.RawMessage(`{"Hi":"https://ssl.pstatic.net/static/nng/glive/icon/b_07.gif"}`)
	for _, tt := range []struct {
		text  string
		count int
	}{
		{"Hello", 0}, {"Hi", 0}, {"{:hi:}", 0}, {"https://example.org/{:Hi:}", 0},
		{strings.Repeat("{:Hi:}", 20), 8}, {strings.Repeat(" ", 4097) + "{:Hi:}", 0},
	} {
		e := chat.Event{RoomID: testCzRoom, Text: tt.text, Emotes: czEmotes(raw)}
		czBindIcons(&e, raw)
		got := 0
		if e.Icons != nil {
			got = len(*e.Icons)
		}
		if got != tt.count {
			t.Fatal("count", got, "expected", tt.count)
		}
	}
}

package youtube

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/chat"
)

func TestWebEmojiRuns(t *testing.T) {
	const video = "Video-ABC_1"
	const origin = "https://yt3.ggpht.com/"
	const label = ":_猫:"
	a := strings.Repeat("x", 72) + "=w24-h24-c-k-nd"
	b := strings.Repeat("y", 72) + "=s48-c"
	parse := func(kind string) chat.Event {
		t.Helper()
		raw := `{"addChatItemAction":{"item":{"` + kind + `":{"id":"event",
    "headerPrimaryText":{"simpleText":"🌟月"},
    "authorName":{"runs":[{"emoji":{"isCustomEmoji":true,"shortcuts":[":author:"],"image":{"thumbnails":[{"url":"` + origin + a + `"}]}}}]},
    "purchaseAmountText":{"simpleText":"$2"},
    "message":{"runs":[
      {"text":"🎵接"},
      {"emoji":{"emojiId":"one","isCustomEmoji":true,"shortcuts":[":_猫:",":cat:"],"image":{"thumbnails":[{"url":"https://example.invalid/no"},{"url":"` + origin + a + `"}]}}},
      {"emoji":{"emojiId":"two","isCustomEmoji":true,"shortcuts":[":_猫:"],"image":{"thumbnails":[{"url":"` + origin + b + `"}]}}},
      {"text":" :_猫:"},
      {"emoji":{"emojiId":"🎵","image":{"thumbnails":[{"url":"` + origin + a + `"}]}}},
      {"emoji":{"isCustomEmoji":true,"shortcuts":[":broken:"],"image":"invalid"}},
      {"emoji":{"isCustomEmoji":"false","shortcuts":[":text:"],"image":{"thumbnails":[{"url":"` + origin + a + `"}]}}}
    ]}}}}}`
		var action webAction
		if err := json.Unmarshal([]byte(raw), &action); err != nil {
			t.Fatal(err)
		}
		var events []chat.Event
		webChatAction(video, action, func(e chat.Event) { events = append(events, e) })
		if len(events) != 1 {
			t.Fatal(len(events))
		}
		return events[0]
	}
	for _, typ := range []string{"liveChatTextMessageRenderer", "liveChatPaidMessageRenderer", "liveChatMembershipItemRenderer"} {
		e := parse(typ)
		e.Protocol = "web"
		body := "🎵接:_猫::_猫: :_猫:🎵:broken::text:"
		start := 3
		if e.Kind == "membership" {
			body = "🌟月 · " + body
			start += 6
		}
		if e.Kind == "super_chat" && e.SourceUnits != "$2" {
			t.Fatal(e.SourceUnits)
		}
		if e.Text != body || e.AuthorName != ":author:" || e.Icons == nil || len(*e.Icons) != 2 {
			t.Fatal(e)
		}
		v := *e.Icons
		if v[0].Code != label || v[0].Offset != start || v[0].File != a || v[1].Offset != start+4 || v[1].File != b || v[0].ID == v[1].ID {
			t.Fatal(v)
		}
		buf := chat.NewBuffer()
		buf.Publish(e)
		recent := func() []chat.NativeIcon { return buf.RecentIcons("youtube", video, "web", 24) }
		if len(recent()) != 2 {
			t.Fatal("missing live images")
		}
		history, _, closeStream := buf.Subscribe()
		closeStream()
		bodyJSON, _ := json.Marshal(history)
		if !strings.Contains(string(bodyJSON), v[0].ID) || strings.Contains(string(bodyJSON), a) || strings.Contains(string(bodyJSON), b) || strings.Contains(string(bodyJSON), "ggpht") {
			t.Fatal("thumbnail exposed to browser")
		}
		buf.Publish(chat.Event{Platform: "youtube", RoomID: video, Kind: "deletion", RelatedID: e.EventID, Protocol: "web"})
		if len(recent()) != 0 {
			t.Fatal("deleted emote still offered")
		}
	}
}

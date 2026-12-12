package extra

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/chat"
)

func TestKickPusherFeeds(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	const main, subs, gifts = "chatrooms.12.v2", "chatroom_12", "channel_93"
	const gift = `{"channel_id":93,"gift_transaction_id":9007199254740993,"message":"great [emote:123:Wave]","gift":{"name":"Star","amount":500},"sender":{"id":17,"username":"guest"}}`
	const msg = `{"chatroom_id":12,"id":"original","content":"hello"}`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ws, err := websocket.Accept(w, r, &websocket.AcceptOptions{OriginPatterns: []string{"kick.com"}})
		if err != nil {
			t.Error(err)
			return
		}
		defer ws.CloseNow()
		send := func(event, channel string, data any) {
			b, _ := json.Marshal(map[string]any{"event": event, "channel": channel, "data": data})
			if err := ws.Write(ctx, websocket.MessageText, b); err != nil {
				t.Error(err)
			}
		}
		send("pusher:connection_established", "", "{}")
		for _, feed := range []string{main, subs, gifts} {
			var m struct {
				Event string
				Data  struct{ Channel string }
			}
			_, b, err := ws.Read(ctx)
			if err != nil || json.Unmarshal(b, &m) != nil || m.Event != "pusher:subscribe" || m.Data.Channel != feed {
				t.Error("missing subscription", feed, err)
				return
			}
		}
		const ack = "pusher_internal:subscription_succeeded"
		send(ack, "channel_555", "{}")
		send(ack, main, "{}")
		send("KicksGifted", gifts, gift)
		send("KicksGifted", main, gift)
		send("ChatMessageEvent", main, msg)
		send(ack, subs, "{}")
		send(ack, gifts, "{}")
		send("KicksGifted", "channel_555", gift)
		send("ChatMessageEvent", subs, msg)
		send("ChatroomClearEvent", gifts, "{}")
		send("KicksGifted", gifts, strings.Replace(gift, "93,", "94,", 1))
		send("KicksGifted", gifts, gift)
		send("GiftedSubscriptionsEvent", subs, json.RawMessage(`{"gifter_username":"host","gifted_usernames":["a","b"]}`))
		send("RewardRedeemedEvent", subs, `{"user":{"id":5,"username":"viewer"},"reward":{"title":"歌"},"user_input":"点歌"}`)
		send("App\\Events\\ChatMessageDeletedEvent", main, `{"message_id":"original"}`)
		send("pusher:subscription_error", gifts, "{}")
		send("KicksGifted", gifts, gift)
		send("App\\Events\\ChatroomClearEvent", main, "[]")
		_, _, _ = ws.Read(ctx)
	}))
	defer srv.Close()
	var got []chat.Event
	var connected, warn bool
	err := kickSession(ctx, "ws"+strings.TrimPrefix(srv.URL, "http"), "test", kickRoom{ID: 12, ChannelID: 93}, func(e chat.Event) {
		got = append(got, e)
		if e.Clear != 0 {
			cancel()
		}
	}, func(state, detail string) {
		if state == "CONNECTED" {
			if detail == "" {
				connected = true
			} else {
				warn = true
			}
		}
	})
	if !connected || !warn || len(got) != 6 {
		t.Fatalf("chat=%t, limited=%t, events=%+v, err=%v", connected, warn, got, err)
	}
	if got[0].Text != "hello" || got[1].Kind != "gift" || got[1].AuthorID != "17" || got[1].Text != "Star great [emote:123:Wave]" ||
		got[1].Emotes != "Wave(123)" || got[1].Amount == nil || *got[1].Amount != (chat.Money{Decimal: "500", Currency: "KICKs"}) ||
		!strings.HasPrefix(got[1].EventID, "kicks:") || got[2].AuthorName != "host" || got[2].SourceUnits != "× 2" ||
		got[3].AuthorName != "viewer" || !strings.Contains(got[3].Text, "歌 点歌") || got[4].RelatedID != "original" || got[5].Clear != chat.ClearRoom {
		t.Fatal(got)
	}
	for _, e := range got {
		if e.RoomID != "test" {
			t.Fatal(e)
		}
	}
}

func TestKickRepliesAndRedemptions(t *testing.T) {
	for _, tc := range []struct{ extra, want string }{
		{`"metadata":{"original_message":{"id":"m-1","content":"do not echo"},"original_sender":{"username":"hidden"}},"thread_parent_id":"root"`, "m-1"},
		{`"thread_parent_id":9007199254740993`, "9007199254740993"},
		{`"metadata":null`, ""}, {`"thread_parent_id":"self"`, ""}, {`"thread_parent_id":"a\nb"`, ""},
	} {
		e, ok := kickEvent("test", kickRoom{}, "ChatMessageEvent", []byte(`{"id":"self","content":"new",`+tc.extra+`}`))
		if !ok || e.RelatedID != tc.want || (tc.want != "" && e.Text != "↩ new") || (tc.want == "" && e.Text != "new") {
			t.Fatal(e)
		}
	}
	e, ok := kickEvent("test", kickRoom{}, "RewardRedeemedEvent", []byte(`{"id":"internal","reward":{"title":"Color","cost":99},"status":"accepted","user":{"id":7,"username":"N"}}`))
	if !ok || e.Kind != "reward" || e.Text != "Color" || e.SourceUnits != "99 频道积分" || e.Amount != nil || !strings.HasPrefix(e.EventID, "kick-reward:") || strings.Contains(e.EventID, "internal") {
		t.Fatal(e)
	}
}

func TestKickTransactionIsOpaque(t *testing.T) {
	event := func(id string) chat.Event {
		e, ok := kickEvent("demo", kickRoom{}, "KicksGifted", []byte(`{`+id+`,"gift":{"name":"Star","amount":7}}`))
		if !ok || !strings.HasPrefix(e.EventID, "kicks:") {
			t.Fatal("missing gift")
		}
		return e
	}
	first := event(`"gift_transaction_id":9007199254740992`)
	second := event(`"gift_transaction_id":9007199254740993`)
	if first.EventID == second.EventID || second.EventID != event(`"gift_transaction_id":"9007199254740993"`).EventID ||
		second.EventID != event(`"id":"9007199254740993"`).EventID {
		t.Fatal("loss of precision or unstable ID")
	}
	for _, format := range []string{"json", "csv", "txt"} {
		var w bytes.Buffer
		if chat.WriteExport(&w, format, []chat.Event{first, second}) != nil || strings.Contains(w.String(), "900719925474099") {
			t.Fatal("raw payment reference in " + format)
		}
	}
}

func TestKickAnonymityAndEventValidation(t *testing.T) {
	ids := kickRoom{ID: 3, ChannelID: 4}
	for _, tc := range []struct{ name, data string }{
		{"KicksGifted", `{"is_anonymous":true,"sender":{"id":3,"username":"hidden"},"gift":{"amount":7,"name":"Star"}}`},
		{"KicksGifted", `{"sender":{"id":3,"username":"hidden","is_anonymous":true,"identity":{"badges":[{"text":"leak"}]}},"gift":{"amount":7,"name":"Star"}}`},
		{"GiftedSubscriptionsEvent", `{"is_anonymous":true,"gifter_username":"hidden","gifted_usernames":["a","b"]}`},
	} {
		e, ok := kickEvent("demo", ids, tc.name, []byte(tc.data))
		if !ok || e.AuthorName != "" || e.AuthorID != "" || e.Badges != "" || e.Kind != "gift" {
			t.Fatal(e)
		}
	}
	for _, tc := range []struct{ name, data string }{
		{"KicksGifted", `{"gift":{"amount":-1}}`},
		{"KicksGifted", `{"gift":{"amount":1.2}}`},
		{"GiftedSubscriptionsEvent", `{}`},
		{"ChatroomClearEvent", `null`},
		{"ChatroomClearEvent", `{"chatroom_id":4}`},
		{"MessageDeletedEvent", `{"message":{}}`},
		{"RewardRedeemedEvent", `{"user_input":"text"}`},
		{"RewardRedeemedEvent", `{"reward_title":"Song","status":"pending"}`},
		{"RewardRedeemedEvent", `{"reward_title":"Song","status":"rejected"}`},
		{"RewardRedeemedEvent", `{"reward":{"title":"Song","cost":-1}}`},
	} {
		if e, ok := kickEvent("demo", ids, tc.name, []byte(tc.data)); ok {
			t.Fatal(e)
		}
	}
}

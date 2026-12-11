package extra

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
	ac "github.com/orzogc/acfundanmu"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/chat"
)

type fixtureTransport func(*http.Request) (*http.Response, error)

func (f fixtureTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestShowroomLiveAndOffline(t *testing.T) {
	old := client
	defer func() { client = old }()
	for _, live := range []bool{false, true} {
		client = &http.Client{Transport: fixtureTransport(func(r *http.Request) (*http.Response, error) {
			if r.URL.Host != "www.showroom-live.com" || r.Header.Get("Cookie") != "" {
				t.Fatal("unexpected host or credentials")
			}
			body := ""
			switch r.URL.RequestURI() {
			case "/api/room/profile?room_id=42":
				body = `{"room_url_key":"abc"}`
			case "/api/room/status?room_url_key=abc":
				body = `{"room_id":42,"is_live":false}`
				if live {
					body = `{"room_id":42,"is_live":true}`
				}
			case "/api/live/comment_log?room_id=42":
				body = `{"comment_log":[{"name":"B","user_id":2,"created_at":120,"comment":"new"},{"name":"A","user_id":1,"created_at":111,"comment":"old"},{"name":"A","user_id":1,"created_at":111,"comment":"old"}]}`
			default:
				t.Fatal(r.URL)
			}
			return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body))}, nil
		})}
		ctx, cancel := context.WithCancel(t.Context())
		var out []chat.Event
		err := Showroom(ctx, chat.Config{Room: "id_42"}, func(e chat.Event) { out = append(out, e); cancel() }, func(s, _ string) {
			if s != "CONNECTED" || !live {
				t.Error(s)
			}
		})
		cancel()
		if live && (!errors.Is(err, context.Canceled) || len(out) != 2 || out[0].Text != "old" || out[1].AuthorID != "2") {
			t.Fatal(out, err)
		}
		if !live && (!errors.Is(err, chat.ErrWaiting) || len(out) != 0) {
			t.Fatal(err)
		}
	}
}

func TestKickSubscription(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ws, err := websocket.Accept(w, r, &websocket.AcceptOptions{OriginPatterns: []string{"kick.com"}})
		if err != nil {
			t.Error(err)
			return
		}
		defer ws.CloseNow()
		send := func(event, channel, text string) {
			raw, _ := json.Marshal(map[string]string{"event": event, "channel": channel, "data": text})
			if err := ws.Write(ctx, websocket.MessageText, raw); err != nil {
				t.Error(err)
			}
		}
		send("pusher:connection_established", "", "")
		_, raw, err := ws.Read(ctx)
		if err != nil || !strings.Contains(string(raw), "pusher:subscribe") || !strings.Contains(string(raw), "chatrooms.12.v2") {
			t.Error("missing subscribe", err)
			return
		}
		send("pusher_internal:subscription_succeeded", "chatrooms.12.v2", "{}")
		send("ChatMessageEvent", "other", `{"id":"other","content":"other"}`)
		send("App\\Events\\ChatMessageEvent", "chatrooms.12.v2", `{"id":"abc","content":"fixture","sender":{"id":3,"username":"guest"}}`)
		send("MessageDeletedEvent", "chatrooms.12.v2", `{"message":{"id":"abc"}}`)
		_, _, _ = ws.Read(ctx)
	}))
	defer srv.Close()
	var events []chat.Event
	var connected bool
	err := kickSession(ctx, "ws"+strings.TrimPrefix(srv.URL, "http"), "example", "chatrooms.12.v2", func(e chat.Event) {
		events = append(events, e)
		if e.Kind == "deletion" {
			cancel()
		}
	}, func(s, _ string) { connected = s == "CONNECTED" })
	if !connected || len(events) != 2 || events[0].AuthorName != "guest" || events[1].RelatedID != "abc" {
		t.Fatal(events, err)
	}
}

func TestAcFunEvents(t *testing.T) {
	user := ac.DanmuCommon{SendTime: 12345, UserInfo: ac.UserInfo{UserID: 1, Nickname: "Example"}}
	c := acEvent("8", &ac.Comment{DanmuCommon: user, Content: "fixture"})
	if c.Kind != "text" || c.RoomID != "8" || c.Text != "fixture" || c.AuthorID != "1" || c.EventID == "" || c.PublishedAt.UnixMilli() != 12345 {
		t.Fatal(c)
	}
	g := acEvent("8", &ac.Gift{DanmuCommon: user, Count: 2, Combo: 3, Value: 1123, GiftDetail: ac.GiftDetail{GiftName: "fixture", PayWalletType: 1}})
	if g.SourceUnits != "× 6" || g.Amount == nil || g.Amount.Decimal != "1.123" {
		t.Fatal(g)
	}
	r := acEvent("8", &ac.RichText{Segments: []ac.RichTextSegment{&ac.RichTextPlain{Text: "hi"}, &ac.RichTextImage{AlternativeText: "!"}}})
	if r.Text != "hi!" {
		t.Fatal(r)
	}
}

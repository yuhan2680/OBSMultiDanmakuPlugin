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
	"testing/iotest"
	"time"

	"github.com/coder/websocket"
	ac "github.com/orzogc/acfundanmu"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/chat"
)

type fixtureTransport func(*http.Request) (*http.Response, error)

func (f fixtureTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestPublicTransportRetry(t *testing.T) {
	original := client
	defer func() { client = original }()
	for _, tc := range []struct {
		status int
		hint   string
		want   error
	}{
		{0, "", chat.ErrDataTransfer}, {200, "", chat.ErrDataTransfer}, {403, "120", chat.ErrAction},
		{429, "", chat.ErrAction}, {429, "99", chat.ErrLimited}, {503, "99", chat.ErrServiceBusy}, {500, "", chat.ErrServiceBusy},
	} {
		client = &http.Client{Transport: fixtureTransport(func(r *http.Request) (*http.Response, error) {
			if tc.status == 0 {
				return nil, errors.New("private provider response")
			}
			return &http.Response{StatusCode: tc.status, Header: http.Header{"Retry-After": {tc.hint}}, Body: io.NopCloser(iotest.ErrReader(io.ErrUnexpectedEOF))}, nil
		})}
		err := requestWithDecoder(t.Context(), "https://example.invalid/?private", nil, func([]byte) error { t.Fatal("decoded an incomplete response"); return nil })
		if !errors.Is(err, tc.want) || strings.Contains(err.Error(), "private") {
			t.Fatal(tc, err)
		}
		if _, d := chat.RetryInfo(err); (d > 90*time.Second) != (tc.hint == "99") {
			t.Fatal(tc, err, d)
		}
	}
}

func TestPublicMalformedDataStops(t *testing.T) {
	for _, body := range []string{"invalid json", strings.Repeat(" ", 2<<20) + "{}"} {
		t.Run("bad response", func(t *testing.T) {
			useFixtureClient(t, func(*http.Request) (*http.Response, error) {
				return fixtureResponse(http.StatusOK, body), nil
			})
			var v struct{}
			if err := request(t.Context(), "https://example.invalid", nil, &v); !errors.Is(err, chat.ErrAction) {
				t.Fatal("malformed payload must not trigger a retry", err)
			}
		})
	}
}

func TestChatGatewayRetryAfter(t *testing.T) {
	for _, code := range []int{403, 429, 503} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Retry-After", "120")
			http.Error(w, "private", code)
		}))
		ws, err := dialWithClient(t.Context(), srv.Client(), "ws"+strings.TrimPrefix(srv.URL, "http"), "https://example.invalid")
		srv.Close()
		if ws != nil || err == nil || strings.Contains(err.Error(), "private") {
			t.Fatal(code, err)
		}
		if _, d := chat.RetryInfo(err); code == 403 && (!errors.Is(err, chat.ErrAction) || d != 0) || code != 403 && d < 110*time.Second {
			t.Fatal(code, d, err)
		}
	}
}

func useFixtureClient(t *testing.T, transport fixtureTransport) {
	t.Helper()
	original := client
	client = &http.Client{Transport: transport, CheckRedirect: original.CheckRedirect}
	t.Cleanup(func() { client = original })
}

func fixtureResponse(code int, raw string) *http.Response {
	return &http.Response{StatusCode: code, Body: io.NopCloser(strings.NewReader(raw))}
}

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
				body = `{"room_id":42,"room_url_key":"abc"}`
			case "/api/room/status?room_url_key=abc":
				body = `{"room_id":42,"is_live":false}`
				if live {
					body = `{"room_id":42,"room_url_key":"abc","is_live":true,"started_at":110,"live_id":86}`
				}
			case "/api/live/live_info?room_id=42":
				body = `{"room_id":42,"live_id":86,"age_verification_status":0,"premium_room_type":0}`
			case "/api/live/comment_log?room_id=42":
				body = `{"comment_log":[{"name":"old session","user_id":1,"created_at":100,"comment":"past"},{"name":"B","class_level":7,"user_id":2,"created_at":120,"comment":"new"},{"name":"A","user_id":1,"created_at":111,"comment":"old"},{"name":"A","user_id":1,"created_at":111,"comment":"old"}]}`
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
		if live && (!errors.Is(err, context.Canceled) || len(out) != 2 || out[0].Text != "old" || out[1].AuthorID != "2" || out[1].Badges != "Lv. 7") {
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
	err := kickSession(ctx, "ws"+strings.TrimPrefix(srv.URL, "http"), "example", kickRoom{ID: 12}, func(e chat.Event) {
		events = append(events, e)
		if e.Kind == "deletion" {
			cancel()
		}
	}, func(s, _ string) { connected = s == "CONNECTED" })
	if !connected || len(events) != 2 || events[0].AuthorName != "guest" || events[1].RelatedID != "abc" {
		t.Fatal(events, err)
	}
}

func TestAcFunWorkerOutcome(t *testing.T) {
	const reason = "provider detail"
	closed := errors.New(reason)
	for _, connected := range []bool{false, true} {
		err := acResult(connected, acAccessDenied, closed)
		if !errors.Is(err, chat.ErrAction) || strings.Contains(err.Error(), reason) {
			t.Fatalf("access refusal can reconnect or leaked detail: %v", err)
		}
	}
	if err := acResult(true, 1, closed); err == nil || errors.Is(err, chat.ErrAction) || strings.Contains(err.Error(), reason) {
		t.Fatalf("unexpected network failure result: %v", err)
	}
	if !errors.Is(acResult(true, 0, nil), chat.ErrEnded) || !errors.Is(acResult(false, 1, closed), chat.ErrAction) {
		t.Fatal("failed to distinguish end of show from failed guest login")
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
	if r.Text != "hi!" || r.Emotes != "!" {
		t.Fatal(r)
	}
}

func TestAcFunInteractions(t *testing.T) {
	u := ac.DanmuCommon{SendTime: 12345, UserInfo: ac.UserInfo{UserID: 1, Nickname: "Example", Medal: ac.MedalInfo{ClubName: "星光", Level: 3}, ManagerType: ac.NormalManager}}
	for _, tc := range []struct {
		msg  ac.DanmuMessage
		kind string
	}{
		{(*ac.Like)(&u), "like"}, {(*ac.EnterRoom)(&u), "join"}, {(*ac.FollowAuthor)(&u), "follow"},
		{&ac.ShareLive{DanmuCommon: u, SharePlatformIcon: "https://example.invalid/icon"}, "share"},
		{&ac.JoinClub{JoinTime: u.SendTime, UperInfo: ac.UserInfo{UserID: 8}, FansInfo: u.UserInfo}, "membership"},
		{&ac.ThrowBanana{DanmuCommon: u, BananaCount: 6}, "gift"},
	} {
		e := acEvent("8", tc.msg)
		if e.Platform != "acfun" || e.Kind != tc.kind || e.PublishedAt.UnixMilli() != u.SendTime || e.Badges != "星光 3 · 房管" || e.AuthorID != "1" || e.AuthorName != "Example" || e.Amount != nil || strings.Contains(e.Text, "https:") || e.Text == "" || (e.Kind == "gift" && e.SourceUnits != "× 6") {
			t.Errorf("unexpected %T: %+v", tc.msg, e)
		}
	}
	for _, m := range []ac.DanmuMessage{&ac.ThrowBanana{BananaCount: -1}, &ac.Gift{Count: 1, Combo: -1}, &ac.Gift{Count: 0}, &ac.Gift{Count: 1}, &ac.JoinClub{UperInfo: ac.UserInfo{UserID: 99}}, &ac.RichText{}} {
		if e := acEvent("8", m); e.Kind != "" {
			t.Fatalf("accepted invalid %T: %+v", m, e)
		}
	}
	r := acEvent("8", &ac.RichText{Segments: []ac.RichTextSegment{
		&ac.RichTextUserInfo{UserInfo: u.UserInfo}, &ac.RichTextImage{Pictures: []string{"https://example.invalid/ignored"}},
		&ac.RichTextPlain{Text: "hi"}, &ac.RichTextImage{AlternativeText: "[茶]"},
	}})
	if r.AuthorID != "1" || r.Text != "Example[图片]hi[茶]" || r.Emotes != "[茶]" {
		t.Fatal(r)
	}
}

func TestAcFunGiftSteps(t *testing.T) {
	g := &ac.Gift{DanmuCommon: ac.DanmuCommon{UserInfo: ac.UserInfo{UserID: 14}}, ComboID: "test-combo", Count: 2, Combo: 1, Value: 2, GiftDetail: ac.GiftDetail{GiftID: 2, PayWalletType: 2}}
	first := acEvent("8", g)
	if first.Amount != nil || first.SourceUnits != "× 2" || first.Text != "送出 礼物 #2" || first.EventID == "" || strings.Contains(first.EventID, "test-combo") {
		t.Fatal(first)
	}
	if first.EventID != acEvent("8", g).EventID {
		t.Fatal("repeat changed identity")
	}
	g.Combo++
	second := acEvent("8", g)
	if second.EventID == first.EventID || second.SourceUnits != "× 4" || second.Amount != nil {
		t.Fatal(second)
	}
	g.UserID = 0
	anonymous := acEvent("8", g)
	if anonymous.EventID != "" || anonymous.AuthorID != "" {
		t.Fatal("anonymous gifts must not be combined")
	}
}

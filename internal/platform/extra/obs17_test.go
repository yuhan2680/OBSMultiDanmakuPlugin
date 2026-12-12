package extra

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/chat"
)

func obs17TestPort(s *httptest.Server) uint16 {
	return uint16(s.Listener.Addr().(*net.TCPAddr).Port)
}

func TestOBS17ReadOnlyChatDock(t *testing.T) {
	var ping, opens atomic.Int32
	web := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" || r.RequestURI != "/ping" || r.Header.Get("Cookie") != "" || r.Header.Get("Authorization") != "" {
			t.Error("unexpected local API request")
			w.WriteHeader(403)
			return
		}
		ping.Add(1)
		_, _ = w.Write([]byte("PONG"))
	}))
	defer web.Close()
	dock := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.RequestURI != "/" || r.Header.Get("Cookie") != "" || r.Header.Get("Authorization") != "" {
			t.Error("unexpected credential or route")
			w.WriteHeader(403)
			return
		}
		opens.Add(1)
		ws, err := websocket.Accept(w, r, &websocket.AcceptOptions{OriginPatterns: []string{"localhost:*"}})
		if err != nil {
			t.Error(err)
			return
		}
		defer ws.CloseNow()
		ctx, cancel := context.WithTimeout(t.Context(), 4*time.Second)
		defer cancel()
		kind, data, err := ws.Read(ctx)
		if err != nil || kind != websocket.MessageText || string(data) != `{"type":"action","payload":{"type":"register_chatdock"}}` {
			t.Error("client did not register a local chat listener", err)
			return
		}
		for _, msg := range []string{
			`{"type":"twitch_chat_message","payload":{"type":3,"commentMsg":{"content":"wrong network"}}}`,
			`{"type":"ably_chat_connected","payload":{"status":"connected"}}`,
			`{"type":"ably_chat_message","payload":{"type":3,"roomID":123,"commentMsg":{"content":"hello","displayUser":{"displayName":"Guest","level":8,"userID":"not-for-export","roomID":456}}}}`,
			`{"type":"ably_chat_message","payload":{"type":13,"giftMsg":{"giftID":"abc-42","giftPoint":150,"isAnonymous":true,"displayUser":{"displayName":"not-for-export","level":6}}}}`,
			`{"type":"ably_chat_message","payload":{"type":28,"reactMsg":{"type":2,"userInfo":{"displayName":"Test"}}}}`,
			`{"type":"ably_chat_message","payload":{"type":3,"roomID":"124","commentMsg":{"content":"wrong room"}}}`,
		} {
			if err = ws.Write(ctx, websocket.MessageText, []byte(msg)); err != nil {
				t.Error(err)
				return
			}
		}
		if _, _, err = ws.Read(ctx); err == nil {
			t.Error("unexpected second application message")
		}
	}))
	defer dock.Close()
	ctx, cancel := context.WithTimeout(t.Context(), 7*time.Second)
	defer cancel()
	var events []chat.Event
	var states []string
	c := chat.Config{Room: "123", Dock: chat.DockPorts{HTTP: obs17TestPort(web), Socket: obs17TestPort(dock)}}
	err := OBS17(ctx, c, func(e chat.Event) { events = append(events, e) }, func(state, _ string) { states = append(states, state) })
	if !errors.Is(err, chat.ErrAction) || !errors.Is(err, errOBS17Closed) || ping.Load() != 1 || opens.Load() != 1 || strings.Join(states, ",") != "CONNECTING,CONNECTED" {
		t.Fatalf("wrong connection outcome: %v %v %v %v", err, ping.Load(), opens.Load(), states)
	}
	if len(events) != 3 || events[0].RoomID != "123" || events[0].Text != "hello" || events[0].AuthorName != "Guest" || events[0].Badges != "Lv.8" ||
		events[1].Kind != "gift" || events[1].AuthorName != "匿名" || events[1].Text != "礼物 #abc-42" || events[1].Amount != nil || events[1].SourceUnits != "150 giftPoint" || events[1].Badges != "" ||
		events[2].Kind != "like" || events[2].AuthorName != "Test" {
		t.Fatal(events)
	}
	if raw, _ := json.Marshal(events); strings.Contains(string(raw), "not-for-export") {
		t.Fatal("exposed private user information")
	}
}

func TestOBS17FailsClosed(t *testing.T) {
	for _, ports := range []chat.DockPorts{{}, {HTTP: 40000, Socket: 40000}, {HTTP: 80, Socket: 50000}, {HTTP: 50000, Socket: 9000}} {
		if ValidOBS17Ports(ports) || !errors.Is(OBS17(t.Context(), chat.Config{Room: "123", Dock: ports}, nil, nil), chat.ErrAction) {
			t.Fatal("invalid local ports", ports)
		}
	}
	var unexpected atomic.Int32
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		unexpected.Add(1)
		w.WriteHeader(403)
	}))
	defer other.Close()
	for _, body := range []string{"redirect", "PONG?", "PONG\n", "pong", ""} {
		api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if body == "redirect" {
				http.Redirect(w, r, other.URL, 302)
				return
			}
			_, _ = w.Write([]byte(body))
		}))
		c := chat.Config{Room: "123", Dock: chat.DockPorts{HTTP: obs17TestPort(api), Socket: obs17TestPort(other)}}
		err := OBS17(t.Context(), c, nil, nil)
		api.Close()
		if !errors.Is(err, errOBS17Open) || unexpected.Load() != 0 {
			t.Fatal("followed local redirect or opened an unconfirmed socket", err)
		}
	}
	for _, payload := range []string{
		`{"type":"ably_chat_connected","payload":{"status":"break","error":"sensitive"}}`,
		`{"type":"ably_chat_message","payload":{"type":3,"roomID":"999","commentMsg":{"content":"foreign"}}}`,
	} {
		if e, _, err := decodeOBS17("123", []byte(payload)); !errors.Is(err, chat.ErrAction) || e.Kind != "" || strings.Contains(err.Error(), "sensitive") {
			t.Fatal(e, err)
		}
	}
}

func TestOBS17EventBoundaries(t *testing.T) {
	decode := func(payload string) chat.Event {
		e, _, err := decodeOBS17("123", []byte(`{"type":"ably_chat_message","payload":`+payload+`}`))
		if err != nil {
			t.Fatal(err)
		}
		return e
	}
	for _, p := range []string{`{}`, `{"type":120,"aiCohostMsg":{"commentTxt":"synthetic"}}`, `{"type":3,"commentMsg":{"content":" "}}`,
		`{"type":28,"reactMsg":{"type":1}}`, `{"type":13,"giftMsg":{"giftID":"https://example.com"}}`, `{"type":27,"subscriberEnterMsg":{}}`,
		`{"type":3,"commentMsg":{"content":"` + strings.Repeat("x", 8193) + `"}}`} {
		if e := decode(p); e.Kind != "" {
			t.Fatalf("unexpected %s", e.Kind)
		}
	}
	if e := decode(`{"type":18,"commentMsg":{"displayUser":{"displayName":"Guest"}}}`); e.Kind != "join" || e.AuthorName != "Guest" {
		t.Fatal(e)
	}
	if e := decode(`{"type":32,"giftMsg":{"giftID":"bundle_1","giftPoint":-1}}`); e.Kind != "gift" || e.SourceUnits != "" || e.Text != "福袋 #bundle_1" {
		t.Fatal(e)
	}
}

func TestOBS17HiddenAndEnded(t *testing.T) {
	for _, raw := range []string{
		`{"type":3,"commentMsg":{"isDirty":true,"content":"hidden"}}`,
		`{"type":3,"commentMsg":{"isHidden":true,"IsHidden":false,"content":"hidden"}}`,
		`{"type":3,"commentMsg":{"isFraud":true,"content":"hidden"}}`,
		`{"type":64,"freshUserEnterMsg":{"user":{"anonymousInfo":{"isInvisible":true},"displayName":"hidden"}}}`,
		`{"type":28,"reactMsg":{"type":2,"displayUser":{"isDirtyUser":true},"userInfo":{"displayName":"hidden"}}}`,
	} {
		e, active, _ := decodeOBS17("123", []byte(`{"type":"ably_chat_message","payload":`+raw+`}`))
		if active || e.Kind != "" {
			t.Fatal("hidden event")
		}
	}
	e, _, err := decodeOBS17("123", []byte(`{"type":"ably_chat_message","payload":{"type":5,"roomID":"123"}}`))
	if !errors.Is(err, chat.ErrEnded) || e.Kind != "" {
		t.Fatal(err)
	}
}

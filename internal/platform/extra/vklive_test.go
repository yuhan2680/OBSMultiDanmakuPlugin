package extra

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/chat"
)

type vkMock struct {
	t                    *testing.T
	user, owner, channel int
	scope, page          string
	status               int
	requests             []string
}

func (m *vkMock) authorize(ctx context.Context, withKey bool) (*VKGrant, error) {
	m.t.Helper()
	const callback = "http://127.0.0.1:17863/oauth/vklive"
	replies := make(chan chat.Callback, 1)
	open := func(link string) error {
		u, err := url.Parse(link)
		if err != nil || u.Scheme+"://"+u.Host+u.Path != vkAuthorize || u.RawFragment != "" || u.User != nil {
			m.t.Fatal("unexpected authorization page")
		}
		q := u.Query()
		if q.Get("client_id") != "client" || q.Get("response_type") != "token" || len(q.Get("state")) < 32 || q.Get("redirect_uri") != callback || q.Has("client_secret") || q.Has("scope") != withKey {
			m.t.Fatal("unexpected authorization request")
		}
		m.scope = q.Get("scope")
		replies <- chat.Callback{State: q.Get("state"), AccessToken: "private-token", ExpiresAt: time.Now().Unix() + 600}
		return nil
	}
	h := &http.Client{Transport: fixtureTransport(m.respond)}
	return authorizeVK(ctx, h, "client", "chan", callback, withKey, open, replies)
}

func (m *vkMock) respond(r *http.Request) (*http.Response, error) {
	m.t.Helper()
	if r.Method != "GET" || !strings.HasPrefix(r.URL.String(), vkAPI) || r.Header.Get("Authorization") != "Bearer private-token" || strings.Contains(r.URL.String(), "private-token") || r.Header.Get("Cookie") != "" {
		m.t.Fatal("unexpected DevAPI request")
	}
	method := strings.TrimPrefix(r.URL.Path, "/v1/")
	m.requests = append(m.requests, method)
	var data string
	q := r.URL.Query()
	if method != "current_user" && q.Get("channel_url") != "chan" {
		m.t.Fatal("not bound to channel")
	}
	switch method {
	case "channel":
		data = fmt.Sprintf(`{"channel":{"url":"Chan","id":%d},"owner":{"id":%d}}`, m.channel, m.owner)
	case "current_user":
		if len(q) != 0 {
			m.t.Fatal("unexpected current user query")
		}
		data = fmt.Sprintf(`{"user":{"id":%d}}`, m.user)
	case "channel/credentials":
		data = `{"url":"rtmps://ingest.live.vkvideo.ru/live","token":"private-key"}`
	case "chat/messages":
		if q.Get("limit") != "200" {
			m.t.Fatal("missing bounded window")
		}
		data = m.page
	default:
		m.t.Fatal("unknown provider method")
	}
	status := m.status
	if status == 0 {
		status = 200
	}
	return &http.Response{StatusCode: status, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(`{"data":` + data + `}`))}, nil
}

func TestVKAuthorizationSeparatesChatAndIngest(t *testing.T) {
	ctx := t.Context()
	m := vkMock{t: t, owner: 8, channel: 11, user: 9}
	g, err := m.authorize(ctx, false)
	if err != nil || g.CanReadKey() || m.scope != "" || !g.ExpiresAt().After(time.Now()) {
		t.Fatal(err)
	}
	if _, _, err := g.Ingest(ctx); !errors.Is(err, errVKScope) || strings.Join(m.requests, ",") != "channel" {
		t.Fatal("chat-only token read credentials", m.requests)
	}
	if _, err := m.authorize(ctx, true); !errors.Is(err, errVKOwner) {
		t.Fatal("viewer authorized for key", err)
	}
	m.user = 8
	m.requests = nil
	g, err = m.authorize(ctx, true)
	if err != nil || !g.CanReadKey() || m.scope != "channel:credentials" {
		t.Fatal(err)
	}
	base, key, err := g.Ingest(ctx)
	if err != nil || base != "rtmps://ingest.live.vkvideo.ru/live" || key != "private-key" || strings.Join(m.requests, ",") != "channel,current_user,channel,current_user,channel/credentials" {
		t.Fatal("key sequence", err, m.requests)
	}
	for _, which := range []string{"user", "owner", "channel", "expired"} {
		m.requests = nil
		switch which {
		case "user":
			m.user++
		case "owner":
			m.owner++
		case "channel":
			m.channel++
		case "expired":
			g.expires = time.Now().Add(-time.Minute)
		}
		if _, key, err := g.Ingest(ctx); !errors.Is(err, chat.ErrCreatorInvalid) || key != "" || strings.Contains(strings.Join(m.requests, ","), "credentials") {
			t.Fatal(which, err, m.requests)
		}
		m.owner, m.user, m.channel = 8, 8, 11
	}
}

func TestVKReadChatAndProviderFailures(t *testing.T) {
	m := vkMock{t: t, owner: 8, channel: 11}
	g, err := m.authorize(t.Context(), false)
	if err != nil {
		t.Fatal(err)
	}
	for _, invalid := range []string{`{}`, `{"chat_messages":null}`, `{"chat_messages":"private-body"}`, `{"chat_messages":[` + strings.Repeat("{},", 200) + `{}]}`} {
		m.page = invalid
		if err := g.Read(t.Context(), chat.Config{Mode: "official", ClientID: "client", Room: "chan"}, nil, nil); !errors.Is(err, protocolError) {
			t.Fatal("accepted invalid response", err)
		}
	}
	m.page = `{"chat_messages":[{"id":1,"is_private":false,"created_at":100,"parts":[{"text":{"content":"old"}}],"author":{"nick":"guest","id":3}}]}`
	var events []chat.Event
	cfg := chat.Config{Mode: "official", ClientID: "client", Room: "chan"}
	for i := 0; i < 2; i++ {
		ctx, cancel := context.WithCancel(t.Context())
		connected := false
		err = g.Read(ctx, cfg, func(e chat.Event) { events = append(events, e) }, func(s, detail string) { connected = s == "CONNECTED" && detail == ""; cancel() })
		cancel()
		if !errors.Is(err, context.Canceled) || !connected || len(events) != i {
			t.Fatal(err, len(events))
		}
		m.page = `{"chat_messages":[{"id":2,"is_private":false,"created_at":101,"parts":[{"text":{"content":"new"}}],"author":{"nick":"guest","id":3}}]}`
	}
	if events[0].Text != "new" || events[0].RoomID != "chan" {
		t.Fatal("wrong event")
	}
	for _, status := range []int{401, 403, 429, 503, 302} {
		m.status = status
		err = g.verify(t.Context())
		if err == nil || strings.Contains(err.Error(), "private") || status == 401 && !errors.Is(err, chat.ErrCreatorInvalid) || status == 503 && errors.Is(err, chat.ErrAction) || status == 429 && !errors.Is(err, chat.ErrAction) {
			t.Fatal(status, err)
		}
	}
}

func TestVKWindowAndPrivateMessages(t *testing.T) {
	var m vkMessage
	if err := json.Unmarshal([]byte(`{"id":71,"created_at":100,"is_private":false,"author":{"id":9,"nick":"a","is_moderator":true,"badges":[{"name":"sub"}]},"parts":[{"text":{"content":"你好 "}},{"mention":{"nick":"b"}},{"smile":{"name":":hi:"}},{"link":{"url":"https://example.invalid/private","content":"label"}}]}`), &m); err != nil {
		t.Fatal(err)
	}
	var w vkWindow
	var events []chat.Event
	collect := func(e chat.Event) { events = append(events, e) }
	w.accept("chan", []vkMessage{m}, collect)
	at := func(id, ts int64) vkMessage { n := m; n.ID = id; n.Created = ts; return n }
	a, b := at(72, 100), at(73, 102)
	private := true
	p, q := at(74, 101), at(75, 101)
	p.Private = &private
	q.Private = nil
	if w.accept("chan", []vkMessage{q, b, p, a, m, b, at(79, 99)}, collect) || len(events) != 2 {
		t.Fatal("replayed history, duplicates or private content", len(events))
	}
	e := events[0]
	if e.EventID != "72" || events[1].EventID != "73" || e.Text != "你好 @b:hi:label" || e.Emotes != ":hi:" || e.Badges != "房管 · sub" || e.Platform != "vklive" || e.PublishedAt.Unix() != 100 {
		t.Fatal(e)
	}
	w.accept("chan", nil, collect)
	w.accept("chan", []vkMessage{a, b}, collect)
	if len(events) != 2 {
		t.Fatal("old events replayed after deletion")
	}
	next := make([]vkMessage, 200)
	for i := range next {
		next[i] = at(int64(200+i), int64(400+i))
	}
	if !w.accept("chan", next, collect) || len(events) != 202 || w.accept("chan", next, collect) || len(events) != 202 {
		t.Fatal("gap or duplicate check")
	}
}

func TestVKVisitorMetadata(t *testing.T) {
	const page = `<html><script id="app-config" type="application/json">{"hosts":{"websocket":"` + vkGuestSocket + `"},"websocket":{"token":"guest-only"}}</script></html>`
	for _, data := range []string{page, page + page, page + " ", strings.Replace(page, "pubsub.", "other.", 1), strings.Replace(page, "id=", "src=\"https://invalid.example\" id=", 1), strings.Replace(page, "guest-only", "invalid token", 1), strings.Replace(page, "</script>", "", 1), strings.Replace(page, "app-config", "unused", 1), strings.Repeat("a", 2<<20) + page} {
		h := &http.Client{Transport: fixtureTransport(func(r *http.Request) (*http.Response, error) {
			if r.URL.String() != "https://live.vkvideo.ru/" || r.Header.Get("Authorization") != "" || r.Header.Get("Cookie") != "" || r.Header.Get("Accept") != "text/html" {
				t.Fatal("unexpected public discovery request")
			}
			return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": {"text/html; charset=utf-8"}}, Body: io.NopCloser(strings.NewReader(data))}, nil
		})}
		token, err := vkGuestToken(t.Context(), h)
		if strings.TrimSpace(data) == page {
			if err != nil || token != "guest-only" {
				t.Fatal("public bootstrap missing")
			}
		} else if token != "" || !errors.Is(err, errVKGuest) {
			t.Fatal("accepted an invalid or ambiguous page")
		}
	}
}

func TestVKPublicMetadata(t *testing.T) {
	if os.Getenv("MULTISTREAM_TEST_VK_HOME") != "1" {
		t.Skip("optional anonymous public homepage check")
	}
	if token, err := vkGuestToken(t.Context(), client); err != nil || token == "" {
		t.Fatal("unexpected public homepage format")
	}
}

func TestVKVisitorConsentAndChannelSubscription(t *testing.T) {
	for _, cfg := range []chat.Config{
		{Room: "chan", Mode: "web"},
		{Room: "chan", Mode: "web", DirectReadApproved: true, ClientID: "client"},
		{Room: "chan", Mode: "official", DirectReadApproved: true},
		{Room: "chan", Mode: "web", DirectReadApproved: true, Secret: func(string) string { t.Fatal("tried to read credentials"); return "" }},
	} {
		if !errors.Is(VKWeb(t.Context(), cfg, nil, nil), errVKGuest) {
			t.Fatal("accepted invalid session")
		}
	}
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	const frame = `{"push":{"channel":"channel-chat:7","pub":{"data":{"type":"message","data":{"id":4401,"createdAt":101,"author":{"id":7,"displayName":"测试"},"data":[{"type":"text","content":"[\"Hello \"]"},{"type":"mention","displayName":"someone"},{"type":"smile","name":":ok:"},{"type":"link","content":"private"}]}}}}}`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s, err := websocket.Accept(w, r, nil)
		if err != nil {
			t.Error(err)
			return
		}
		defer s.CloseNow()
		exchange := func(expected, reply string) bool {
			_, msg, err := s.Read(ctx)
			if err != nil || !strings.Contains(string(msg), expected) {
				t.Error("handshake", expected, err)
				return false
			}
			if err = s.Write(ctx, websocket.MessageText, []byte(reply)); err != nil {
				t.Error("send", err)
				return false
			}
			return true
		}
		if !exchange(`"token":"anonymous"`, frame+"\n"+`{"id":1,"connect":{"client":"local","ping":10}}`) {
			return
		}
		if !exchange(`"channel":"channel-chat:7"`, `{"id":2,"subscribe":{}}`+"\n{}") {
			return
		}
		wrong := strings.Replace(frame, "channel-chat:7", "channel-chat:8", 1)
		private := strings.Replace(frame, `"id":4401`, `"id":4402,"isPrivate":true`, 1)
		hidden := strings.Replace(frame, `"id":4401`, `"id":4403,"is_private":true`, 1)
		exchange("{}", strings.Join([]string{wrong, private, hidden, frame, `{"push":{"channel":"channel-chat:7","unsubscribe":{}}}`}, "\n"))
	}))
	defer srv.Close()
	ws, _, err := websocket.Dial(ctx, "ws"+strings.TrimPrefix(srv.URL, "http"), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer ws.CloseNow()
	var got []chat.Event
	connected := false
	err = vkPublicChat(ctx, ws, "chan", 7, "anonymous", func(e chat.Event) {
		if !connected {
			t.Fatal("message before subscription")
		}
		got = append(got, e)
	}, func(s, d string) { connected = s == "CONNECTED" && d == "" })
	if !errors.Is(err, errVKGuest) || !connected || len(got) != 1 || got[0].Text != "Hello @someone:ok:[链接]" || got[0].Badges != "主播" || got[0].EventID != "4401" {
		t.Fatal(err, connected, got)
	}
}

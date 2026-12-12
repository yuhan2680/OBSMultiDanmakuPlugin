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
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/chat"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/media"
)

func czReply(r *http.Request, status int, content string) (*http.Response, error) {
	return &http.Response{
		Request: r, StatusCode: status, Header: http.Header{"Content-Type": {"application/json"}},
		Body: io.NopCloser(strings.NewReader(fmt.Sprintf(`{"code":%d,"content":%s}`, status, content))),
	}, nil
}

func TestChzzkCreatorAndIngest(t *testing.T) {
	const redirect = "http://localhost:17863/oauth/chzzk"
	for _, variant := range []string{"ok", "wrong state", "reject", "bad expiry", "wrong token type", "expired", "owner", "switched", "permission", "revoked", "no key", "combined key", "token refused"} {
		t.Run(variant, func(t *testing.T) {
			replies := make(chan chat.Callback, 1)
			var state string
			open := func(link string) error {
				u, err := url.Parse(link)
				if err != nil || u.Host != "chzzk.naver.com" || u.Scheme != "https" || u.Path != "/account-interlock" || strings.Contains(link, "private-") {
					t.Fatal("authorize URL")
				}
				q := u.Query()
				if q.Get("clientId") != "myapp" || q.Get("redirectUri") != redirect || len(q.Get("state")) < 32 || len(q) != 3 {
					t.Fatal("invalid authorize parameters")
				}
				state = q.Get("state")
				cb := chat.Callback{State: state, Code: "private-code"}
				if variant == "wrong state" {
					cb.State = "old"
				}
				if variant == "reject" {
					cb.Code = ""
				}
				replies <- cb
				return nil
			}
			calls, verified, ingests := 0, 0, 0
			h := &http.Client{Transport: fixtureTransport(func(r *http.Request) (*http.Response, error) {
				calls++
				if r.URL.Host != "openapi.chzzk.naver.com" || r.URL.Scheme != "https" || r.URL.RawQuery != "" {
					t.Fatal("unexpected endpoint")
				}
				if r.URL.Path == "/auth/v1/token" {
					var post map[string]string
					if r.Method != "POST" || r.Header.Get("Content-Type") != "application/json" || r.Header.Get("Authorization") != "" ||
						json.NewDecoder(r.Body).Decode(&post) != nil || post["clientId"] != "myapp" || post["clientSecret"] != "private-secret" ||
						post["grantType"] != "authorization_code" || post["code"] != "private-code" || post["state"] != state {
						t.Fatal("exchange")
					}
					body := `{"accessToken":"private-token","refreshToken":"private-refresh","tokenType":"Bearer","expiresIn":"86400"}`
					switch variant {
					case "token refused":
						return czReply(r, 400, body)
					case "bad expiry":
						body = strings.Replace(body, "86400", "-1", 1)
					case "wrong token type":
						body = strings.Replace(body, "Bearer", "Unknown", 1)
					}
					return czReply(r, 200, body)
				}
				if r.Method != "GET" || r.Header.Get("Authorization") != "Bearer private-token" || r.Header.Get("Client-Secret") != "" {
					t.Fatal("missing grant")
				}
				switch r.URL.Path {
				case "/open/v1/users/me":
					verified++
					id := testCzRoom
					if variant == "owner" || variant == "switched" && verified > 1 {
						id = strings.Repeat("0", 32)
					}
					return czReply(r, 200, `{"channelId":"`+id+`"}`)
				case "/open/v1/streams/key":
					ingests++
					switch variant {
					case "revoked":
						return czReply(r, 401, `{"streamKey":"private-key"}`)
					case "permission":
						return czReply(r, 403, `{"streamKey":"private-key"}`)
					case "no key":
						return czReply(r, 200, `{}`)
					case "combined key":
						return czReply(r, 200, `{"streamKey":"rtmp://foreign/private-key"}`)
					}
					return czReply(r, 200, `{"streamKey":"private-key"}`)
				default:
					t.Fatal("unexpected path")
				}
				return nil, io.ErrUnexpectedEOF
			})}
			g, err := authorizeCZ(t.Context(), h, "myapp", "private-secret", testCzRoom, redirect, open, replies)
			if err != nil {
				if !errors.Is(err, chat.ErrAction) || strings.Contains(err.Error(), "private-") {
					t.Fatal("unredacted auth detail")
				}
				switch variant {
				case "wrong state", "reject":
					if calls != 0 {
						t.Fatal("invalid callback exchanged")
					}
				case "bad expiry", "wrong token type", "token refused":
					if verified != 0 {
						t.Fatal("invalid token used")
					}
				case "owner":
					if verified != 1 {
						t.Fatal("actor")
					}
				default:
					t.Fatal(err)
				}
				return
			}
			raw, _ := json.Marshal(g)
			if string(raw) != "{}" || !g.ExpiresAt().After(time.Now()) {
				t.Fatal("secret serialized")
			}
			if variant == "expired" {
				g.expires = time.Now().Add(-time.Minute)
			}
			base, key, err := g.Ingest(t.Context())
			if errors.Is(err, chat.ErrCreatorInvalid) != (variant == "revoked" || variant == "expired") {
				t.Fatal("incorrect authorization status")
			}
			if variant == "ok" {
				if err != nil || base != media.ChzzkServer || key != "private-key" || verified != 2 || ingests != 1 {
					t.Fatal(err)
				}
			} else if err == nil || key != "" || base != "" || strings.Contains(err.Error(), "private-") {
				t.Fatal("unsafe grant")
			}
			if (variant == "switched" || variant == "expired") && ingests != 0 {
				t.Fatal("key requested after change")
			}
		})
	}
}

func TestChzzkHostBinding(t *testing.T) {
	u, err := czSocketAddress("https://ssio08.nchat.naver.com:443?auth=x%2By")
	if err != nil || u != "wss://ssio08.nchat.naver.com:443/socket.io/?EIO=3&auth=x%2By&transport=websocket" {
		t.Fatal(err)
	}
	for _, address := range []string{
		"http://ssio08.nchat.naver.com/?auth=a", "https://ssio01.nchat.naver.com.invalid/?auth=b",
		"https://ssio08.nchat.naver.com:9000/?auth=b", "https://nchat.naver.com/?auth=c",
		"https://x@ssio08.nchat.naver.com/?auth=d", "https://ssio08.nchat.naver.com/?auth=a&auth=b",
		"https://ssio08.nchat.naver.com/?auth=a&transport=other", "https://ssio08.nchat.naver.com/other?auth=c",
	} {
		if _, err := czSocketAddress(address); err == nil {
			t.Fatal("untrusted socket accepted")
		}
	}
}

func TestChzzkRevokedWhileSubscribing(t *testing.T) {
	s := czSession{grant: &ChzzkGrant{room: testCzRoom}, started: true, active: map[string]bool{}, unavailable: map[string]bool{}}
	if err := s.system(t.Context(), []byte(`{"type":"unsubscribed","data":{"eventType":"DONATION","channelId":"`+testCzRoom+`"}}`)); err != nil {
		t.Fatal(err)
	}
	if err := s.subscription("DONATION", nil); err != nil || s.active["DONATION"] {
		t.Fatal("late subscription restored a revoked permission", err)
	}
	if err := s.subscription("SUBSCRIPTION", errCzGrant); !errors.Is(err, errCzGrant) {
		t.Fatal("invalid token treated as optional scope", err)
	}
}

func TestChzzkSocketSubscriptions(t *testing.T) {
	for _, scenario := range []string{"all", "no donation", "revoked", "no pong", "foreign channel"} {
		t.Run(scenario, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), 6*time.Second)
			defer cancel()
			allowed := make(chan bool, 1)
			g := &ChzzkGrant{room: testCzRoom, token: "sensitive", expires: time.Now().Add(time.Hour)}
			calls := make(chan string, 3)
			g.client = &http.Client{Transport: fixtureTransport(func(r *http.Request) (*http.Response, error) {
				prefix := "/open/v1/sessions/events/subscribe/"
				if r.URL.Host != "openapi.chzzk.naver.com" || r.Method != "POST" || r.Header.Get("Authorization") != "Bearer sensitive" ||
					!strings.HasPrefix(r.URL.Path, prefix) || r.URL.Query().Get("sessionKey") != "session/01+" {
					t.Error("unexpected subscription")
				}
				kind := strings.TrimPrefix(r.URL.Path, prefix)
				calls <- kind
				if kind == "subscription" {
					allowed <- true
				}
				if scenario == "no donation" && kind == "donation" {
					return czReply(r, 403, "null")
				}
				return czReply(r, 200, "null")
			})}
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Header.Get("Authorization") != "" {
					t.Error("token sent to socket")
				}
				ws, err := websocket.Accept(w, r, &websocket.AcceptOptions{OriginPatterns: []string{"chzzk.naver.com"}})
				if err != nil {
					t.Error(err)
					return
				}
				defer ws.CloseNow()
				send := func(frame string) {
					if e := ws.Write(ctx, websocket.MessageText, []byte(frame)); e != nil && ctx.Err() == nil {
						t.Error(e)
					}
				}
				send(`0{"sid":"a","pingInterval":180,"pingTimeout":400}`)
				send("40")
				send(`42["SYSTEM","{\"type\":\"connected\",\"data\":{\"sessionKey\":\"session/01+\"}}"]`)
				select {
				case <-allowed:
				case <-ctx.Done():
					return
				}
				_, ping, err := ws.Read(ctx)
				if err != nil || string(ping) != "2" {
					t.Error("no heartbeat")
					return
				}
				if scenario == "no pong" {
					_, _, _ = ws.Read(ctx)
					return
				}
				send("3")
				system := func(kind, topic, channel string) {
					send(`42["SYSTEM",{"type":"` + kind + `","data":{"eventType":"` + topic + `","channelId":"` + channel + `"}}]`)
				}
				if scenario == "foreign channel" {
					system("subscribed", "CHAT", "not-the-owner")
					_, _, _ = ws.Read(ctx)
					return
				}
				if scenario == "revoked" {
					system("revoked", "CHAT", testCzRoom)
					_, _, _ = ws.Read(ctx)
					return
				}
				for _, topic := range []string{"CHAT", "DONATION", "SUBSCRIPTION"} {
					if topic != "DONATION" || scenario != "no donation" {
						system("subscribed", topic, testCzRoom)
					}
				}
				send(`42["CHAT",{"channelId":"other","senderChannelId":"x","content":"ignored"}]`)
				send(`42["CHAT","{\"channelId\":\"` + testCzRoom + `\",\"senderChannelId\":\"u1\",\"profile\":{\"nickname\":\"Sender\",\"verifiedMark\":true},\"messageTime\":1730000000000,\"content\":\"hello\"}"]`)
				send(`42["DONATION",{"channelId":"` + testCzRoom + `","donatorNickname":"private","isAnonymous":true,"donationText":"thanks","payAmount":"123456789"}]`)
				send(`42["SUBSCRIPTION",{"channelId":"` + testCzRoom + `","subscriberChannelId":"u2","subscriberNickname":"new","tierNo":2,"month":5}]`)
				_, _, _ = ws.Read(ctx)
			}))
			defer srv.Close()
			var events []chat.Event
			ready, partial := false, false
			err := g.chat(ctx, "ws"+strings.TrimPrefix(srv.URL, "http"), func(e chat.Event) {
				events = append(events, e)
				if e.Kind == "subscription" {
					cancel()
				}
			}, func(state, detail string) { ready = state == "CONNECTED"; partial = partial || detail == czPartial })
			if len(calls) != 3 || <-calls != "chat" || <-calls != "donation" || <-calls != "subscription" || !ready {
				t.Fatal("subscriptions incomplete", err)
			}
			switch scenario {
			case "no pong":
				if err == nil || !strings.Contains(err.Error(), "心跳超时") {
					t.Fatal(err)
				}
			case "revoked":
				if !errors.Is(err, errCzGrant) {
					t.Fatal(err)
				}
			case "foreign channel":
				if !errors.Is(err, errCzMismatch) {
					t.Fatal(err)
				}
			default:
				if len(events) < 2 || events[0].Text != "hello" || events[0].AuthorName != "Sender" || events[0].EventID == "" ||
					events[len(events)-1].Kind != "subscription" || !strings.Contains(events[len(events)-1].SourceUnits, "Tier 2") {
					t.Fatal(events, err)
				}
				if scenario == "no donation" {
					if len(events) != 2 || !partial {
						t.Fatal(events)
					}
				} else if len(events) != 3 || partial || events[1].AuthorName != "" || events[1].Amount == nil || *events[1].Amount != (chat.Money{Decimal: "123456789", Currency: "KRW"}) {
					t.Fatal(events)
				}
			}
		})
	}
}

package extra

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/coder/websocket"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/chat"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

const ciRedirect = "http://127.0.0.1:18730/oauth/cime"
const ciFull = "READ:USER READ:LIVE_CHAT READ:LIVE_STREAM_KEY READ:DONATION READ:SUBSCRIPTION"

func TestCiMeOwnerGrant(t *testing.T) {
	for _, mode := range []string{"ok", "state", "declined", "scope", "only-chat", "no-user", "wrong-owner", "changed-id", "rejected-key", "bad-key", "expired", "invalid", "malformed", "type", "limit", "redirect"} {
		t.Run(mode, func(t *testing.T) {
			var tokens, identities, keys, revoke int
			h := &http.Client{CheckRedirect: client.CheckRedirect, Transport: fixtureTransport(func(r *http.Request) (*http.Response, error) {
				if r.URL.Scheme != "https" || r.URL.Host != "ci.me" || r.URL.RawQuery != "" || r.Header.Get("Cookie") != "" {
					t.Fatal("credentials crossed a boundary")
				}
				auth := r.Header.Get("Authorization")
				if strings.Contains(r.URL.Path, "/open/v1/") && auth != "Bearer private-access" {
					t.Fatal("missing bearer")
				}
				switch r.URL.Path {
				case "/api/openapi/auth/v1/token":
					tokens++
					data, _ := io.ReadAll(r.Body)
					var values map[string]string
					if r.Method != "POST" || auth != "" || json.Unmarshal(data, &values) != nil || len(values) != 4 || values["clientId"] != "app" || values["clientSecret"] != "private-secret" || values["grantType"] != "authorization_code" || values["code"] != "private-code" {
						t.Fatal("bad grant exchange")
					}
					scope := ciFull
					switch mode {
					case "scope":
						scope = "READ:USER"
					case "no-user":
						scope = "READ:LIVE_CHAT"
					case "only-chat":
						scope = "READ:USER READ:LIVE_CHAT"
					case "malformed":
						return fixtureResponse(200, `{"code":200,"content":{"tokenType":"Bearer","accessToken":"private-access","expiresIn":-1}}`), nil
					case "type":
						return fixtureResponse(200, `{"code":200,"content":{"tokenType":"Basic","accessToken":"private-access","expiresIn":123}}`), nil
					case "limit":
						return fixtureResponse(429, "private-details"), nil
					case "redirect":
						res := fixtureResponse(307, "private-details")
						res.Header = http.Header{"Location": []string{"https://unrelated.invalid/outside"}}
						return res, nil
					}
					return fixtureResponse(200, `{"code":200,"content":{"accessToken":"private-access","tokenType":"Bearer","refreshToken":"private-reusable","expiresIn":"86400","scope":"`+scope+`"}}`), nil
				case "/api/openapi/open/v1/users/me":
					identities++
					if mode == "wrong-owner" {
						return fixtureResponse(200, `{"code":200,"content":{"channelId":"12","channelHandle":"other"}}`), nil
					}
					if mode == "changed-id" && identities > 1 {
						return fixtureResponse(200, `{"code":200,"content":{"channelId":"93","channelHandle":"handle"}}`), nil
					}
					if mode == "invalid" && identities > 1 {
						return fixtureResponse(401, `{"statusCode":401,"message":"private-account-data"}`), nil
					}
					return fixtureResponse(200, `{"code":200,"content":{"channelId":"12","channelHandle":"handle"}}`), nil
				case "/api/openapi/open/v1/streams/key":
					keys++
					if mode == "rejected-key" {
						return fixtureResponse(401, `{"statusCode":401,"message":"Insufficient scope: READ:LIVE_STREAM_KEY required"}`), nil
					}
					if mode == "bad-key" {
						return fixtureResponse(200, `{"code":200,"content":{"streamKey":"private-key?another"}}`), nil
					}
					return fixtureResponse(200, `{"code":200,"content":{"streamKey":"private-key"}}`), nil
				case "/api/openapi/auth/v1/token/revoke":
					revoke++
					data, _ := io.ReadAll(r.Body)
					var values map[string]string
					if auth != "" || r.Method != "POST" || json.Unmarshal(data, &values) != nil || len(values) != 4 || values["clientSecret"] != "private-secret" || values["token"] != "private-access" || values["tokenTypeHint"] != "access_token" {
						t.Fatal("bad revoke request")
					}
					return fixtureResponse(200, ""), nil
				default:
					t.Fatal("unexpected request")
				}
				return nil, protocolError
			})}
			replies := make(chan chat.Callback, 1)
			g, err := authorizeCiMe(t.Context(), h, "app", "private-secret", "handle", ciRedirect, func(link string) error {
				u, err := url.Parse(link)
				if err != nil || u.Scheme != "https" || u.Host != "ci.me" || u.Path != "/auth/openapi/account-interlock" || u.Query().Get("clientId") != "app" || u.Query().Get("redirectUri") != ciRedirect || u.Query().Get("state") == "" || strings.Contains(link, "private-") {
					t.Fatal("bad auth URL")
				}
				cb := chat.Callback{Code: "private-code", State: u.Query().Get("state")}
				if mode == "state" {
					cb.State += "a"
				}
				if mode == "declined" {
					cb.Code = ""
				}
				replies <- cb
				return nil
			}, replies)
			if err != nil && strings.Contains(err.Error(), "private-") {
				t.Fatal("leaked provider data")
			}
			switch mode {
			case "state", "declined":
				if tokens != 0 || !errors.Is(err, errCiGrant) {
					t.Fatal("invalid callback accepted")
				}
				return
			case "scope", "no-user", "wrong-owner", "malformed", "type", "limit", "redirect":
				if err == nil || g != nil || keys != 0 {
					t.Fatal("accepted incorrect grant")
				}
				return
			}
			if err != nil || g == nil || identities != 1 || tokens != 1 || keys != 0 || revoke != 0 {
				t.Fatal("unexpected authorization side effect", err)
			}
			raw, _ := json.Marshal(g)
			if string(raw) != "{}" || !g.ExpiresAt().After(time.Now()) {
				t.Fatal("serialized secret or expiry missing")
			}
			if mode == "expired" {
				g.token.expires = time.Now().Add(-time.Second)
			}
			base, key, err := g.Ingest(t.Context())
			if base != "" {
				t.Fatal("invented server")
			}
			switch mode {
			case "ok":
				if err != nil || key != "private-key" || keys != 1 || identities != 2 {
					t.Fatal("key fetch")
				}
				if err := g.Revoke(t.Context(), "private-secret"); err != nil || revoke != 1 {
					t.Fatal("revocation", err)
				}
			case "only-chat", "rejected-key":
				if !errors.Is(err, errCiScope) || key != "" || mode == "only-chat" && keys != 0 {
					t.Fatal("scope refusal misclassified")
				}
			case "expired", "invalid", "changed-id":
				if !errors.Is(err, chat.ErrCreatorInvalid) || keys != 0 {
					t.Fatal("stale authorization accepted")
				}
			case "bad-key":
				if err == nil || key != "" {
					t.Fatal("unsafe key")
				}
			}
		})
	}
}

func TestCiMeSocketAddress(t *testing.T) {
	const path = "/?type=OPENAPI_SESSION&sessionKey=p%2Bq"
	for _, host := range []string{"wss://ws.ci.me", "wss://x0x0x0x0x0.execute-api.ap-northeast-2.amazonaws.com/prod", "wss://events.api.ci.me:443"} {
		key, err := ciSocketAddress(host + path)
		if err != nil || key != "p+q" {
			t.Error("valid session rejected")
		}
	}
	for _, raw := range []string{"ws://ws.ci.me" + path, "wss://ws.ci.me.example.org" + path, "wss://ws.ci.me:8443" + path, "wss://ws.ci.me/path/other" + path, "wss://127.0.0.1" + path, "wss://user@ws.ci.me" + path, "wss://ws.ci.me" + path + "#frag", "wss://ws.ci.me" + path + "&sessionKey=q", "wss://ws.ci.me" + path + "&user=1", "wss://ws.ci.me" + path + "%00", "wss://ws.ci.me/?type=OTHER&sessionKey=test"} {
		if _, err := ciSocketAddress(raw); err == nil {
			t.Fatal("unsafe endpoint", raw)
		}
	}
}

func TestCiMeSessionReuse(t *testing.T) {
	for _, partial := range []bool{false, true} {
		ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
		var sockets atomic.Int32
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Header.Get("Authorization") != "" || r.URL.Query().Get("sessionKey") != "p+q" {
				t.Error("bad session credentials")
			}
			ws, err := websocket.Accept(w, r, &websocket.AcceptOptions{OriginPatterns: []string{"ci.me"}})
			if err != nil {
				t.Error(err)
				return
			}
			defer ws.CloseNow()
			number := sockets.Add(1)
			for _, body := range []string{`{"action":"PONG"}`, `{"event":"CHAT","data":{"channelId":"77","content":"other"}}`, `{"event":"DONATION","data":{"channelId":"42","payAmount":"10","donationType":"CHAT"}}`, `{"event":"CHAT","data":{"channelId":"42","content":"ok"}}`} {
				if err := ws.Write(ctx, websocket.MessageText, []byte(body)); err != nil {
					t.Error(err)
					return
				}
			}
			if number == 2 {
				<-ctx.Done()
			}
		}))
		endpoint, _ := url.Parse(srv.URL)
		var sessions int
		var subscribe, unsubscribe []string
		h := &http.Client{Transport: fixtureTransport(func(r *http.Request) (*http.Response, error) {
			if r.URL.Host == "ws.ci.me" {
				req := r.Clone(r.Context())
				req.URL.Scheme = "http"
				req.URL.Host = endpoint.Host
				req.Host = endpoint.Host
				return http.DefaultTransport.RoundTrip(req)
			}
			if r.URL.Host != "ci.me" || r.Header.Get("Authorization") != "Bearer private-access" {
				t.Fatal("wrong API authorization")
			}
			if strings.HasSuffix(r.URL.Path, "/users/me") {
				return fixtureResponse(200, `{"code":200,"content":{"channelId":"42","channelHandle":"example"}}`), nil
			}
			if strings.HasSuffix(r.URL.Path, "/sessions/auth") {
				sessions++
				return fixtureResponse(200, `{"code":200,"content":{"url":"wss://ws.ci.me/?type=OPENAPI_SESSION&sessionKey=p%2Bq"}}`), nil
			}
			if r.Method != "POST" || r.URL.Query().Get("sessionKey") != "p+q" {
				t.Fatal("wrong event request")
			}
			switch {
			case strings.Contains(r.URL.Path, "/unsubscribe/"):
				unsubscribe = append(unsubscribe, r.URL.Path)
			case strings.Contains(r.URL.Path, "/subscribe/"):
				if partial && strings.HasSuffix(r.URL.Path, "donation") {
					return fixtureResponse(401, `{"message":"Insufficient scope: READ:DONATION required"}`), nil
				}
				subscribe = append(subscribe, r.URL.Path)
			default:
				t.Fatal("unexpected API request")
			}
			return fixtureResponse(200, ""), nil
		})}
		g := &CiMeGrant{app: "app", h: h, room: "example", channel: "42", token: creatorToken{AccessToken: "private-access", Scope: ciFull, expires: time.Now().Add(time.Hour)}}
		var kinds []string
		reports, comments := 0, 0
		for range 2 {
			err := g.Read(ctx, chat.Config{ClientID: "app", Room: g.room}, func(e chat.Event) {
				kinds = append(kinds, e.Kind)
				if e.Kind == "text" {
					if e.Text != "ok" {
						t.Error("accepted cross-channel event")
					}
					comments++
					if comments == 2 {
						cancel()
					}
				}
			}, func(state, detail string) {
				if state != "CONNECTED" || (detail != "") != partial {
					t.Error("wrong event coverage")
				}
				reports++
			})
			if err == nil || errors.Is(err, chat.ErrAction) {
				t.Fatalf("expected reconnect or user stop: %v", err)
			}
		}
		cancel()
		srv.Close()
		want := []string{"gift", "text", "gift", "text"}
		if partial {
			want = []string{"text", "text"}
		}
		if len(subscribe) != len(want)/2+1 || len(unsubscribe) != len(subscribe) || sessions != 1 || sockets.Load() != 2 || reports != 2 || !slices.Equal(kinds, want) || g.session.key != "" {
			t.Fatalf("reuse or cleanup: %d sessions %v %v %v", sessions, subscribe, unsubscribe, kinds)
		}
	}
}

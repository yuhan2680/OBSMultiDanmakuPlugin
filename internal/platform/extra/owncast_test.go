package extra

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/chat"
)

type owncastTransport struct {
	server *httptest.Server
}

func (tr owncastTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	if req.URL.Scheme != "https" || req.URL.Host != "stream.example.org" || req.Header.Get("Authorization") != "" || req.Header.Get("Cookie") != "" {
		return nil, errors.New("unexpected request")
	}
	target, _ := url.Parse(tr.server.URL)
	clone := req.Clone(req.Context())
	clone.URL.Host, clone.URL.Scheme = target.Host, target.Scheme
	return tr.server.Client().Transport.RoundTrip(clone)
}

const owncastConfig = `{"version":"0.3.0","chatDisabled":false,"chatRequireAuthentication":false,"nsfw":false}`
const owncastInfo = `{"type":"CONNECTED_USER_INFO","user":{"id":"guest"}}`
const owncastLine = `{"type":"CHAT","visible":true,"user":{"displayName":"Viewer","id":"hidden","isBot":true},"id":"event1","body":"<p>Just &amp; <strong>visible</strong> text</p>","rawBody":"private","timestamp":"2026-10-02T18:00:00Z"}`

func TestOwncastWebGates(t *testing.T) {
	for _, tc := range []struct{ name, config string }{
		{"incomplete", `{"version":"1","chatDisabled":false}`},
		{"auth", strings.Replace(owncastConfig, `"chatRequireAuthentication":false`, `"chatRequireAuthentication":true`, 1)},
		{"disabled", strings.Replace(owncastConfig, `"chatDisabled":false`, `"chatDisabled":true`, 1)},
		{"nsfw", strings.Replace(owncastConfig, `"nsfw":false`, `"nsfw":true`, 1)},
		{"ambiguous", strings.Replace(owncastConfig, `"chatDisabled":false`, `"ChatDisabled":true,"chatDisabled":false`, 1)},
		{"socketOverride", strings.Replace(owncastConfig, "{", `{"socketHostOverride":"other.example.org",`, 1)},
		{"redirect", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var requests atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				requests.Add(1)
				if r.URL.Path != "/api/config" {
					t.Error("registration or redirected request reached server")
				}
				if tc.config == "" {
					http.Redirect(w, r, "/other", 302)
					return
				}
				io.WriteString(w, tc.config)
			}))
			defer server.Close()
			c := chat.Config{Mode: "web", Room: "stream.example.org"}
			run := func() error { return owncastWeb(t.Context(), c, nil, nil, owncastTransport{server}, time.Second) }
			if !errors.Is(run(), chat.ErrAction) || requests.Load() != 0 {
				t.Fatal("request without approval")
			}
			c.DirectReadApproved = true
			if !errors.Is(run(), chat.ErrAction) || requests.Load() != 1 {
				t.Fatal("guest registered on restricted server")
			}
		})
	}
}

func TestOwncastGuest(t *testing.T) {
	for _, fail := range []string{"", "wrong-user", "ambiguous", "denied", "redirect", "expired", "disabled"} {
		t.Run("guest-"+fail, func(t *testing.T) {
			var checks, registrations, sockets atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				switch r.URL.Path {
				case "/api/config":
					if checks.Add(1) > 1 && fail == "expired" {
						io.WriteString(w, `{}`)
						return
					}
					http.SetCookie(w, &http.Cookie{Name: "not-needed", Value: "data"})
					io.WriteString(w, owncastConfig)
				case "/api/chat/register":
					registrations.Add(1)
					b, _ := io.ReadAll(r.Body)
					if r.Method != "POST" || string(b) != "{}" {
						t.Error("invalid guest")
					}
					if fail == "redirect" {
						http.Redirect(w, r, "/other", 307)
						return
					}
					io.WriteString(w, `{"id":"guest","accessToken":"fixture?+token"}`)
				case "/ws":
					sockets.Add(1)
					if r.URL.Query().Get("accessToken") != "fixture?+token" || r.Header.Get("Origin") != "https://stream.example.org" {
						t.Error("incorrect handshake")
					}
					ws, err := websocket.Accept(w, r, nil)
					if err != nil {
						t.Error("accept")
						return
					}
					defer ws.CloseNow()
					data := owncastInfo
					switch fail {
					case "wrong-user":
						data = strings.ReplaceAll(data, "guest", "other")
					case "ambiguous":
						data = `{"type":"ERROR_USER_DISABLED","Type":"CONNECTED_USER_INFO","user":{"id":"guest"}}`
					case "denied":
						data = `{"type":"ERROR_NEEDS_REGISTRATION"}`
					case "disabled":
						data += "\n" + `{"type":"CHAT_DISABLED"}`
					}
					if fail != "expired" {
						data = owncastLine + "\n" + data + "\n" + owncastLine + "\n" + `{"type":"VISIBILITY-UPDATE","visible":false,"ids":["event1","event2"]}`
					}
					if ws.Write(r.Context(), websocket.MessageText, []byte(data)) != nil {
						return
					}
					if fail == "expired" {
						// The client must notice revocation even in a silent room.
						_, _, _ = ws.Read(r.Context())
					}
				default:
					t.Error("unexpected request path")
				}
			}))
			defer server.Close()
			ctx, cancel := context.WithTimeout(t.Context(), 4*time.Second)
			defer cancel()
			var events []chat.Event
			connected := 0
			err := owncastWeb(ctx, chat.Config{Mode: "web", Room: "stream.example.org", DirectReadApproved: true}, func(e chat.Event) { events = append(events, e) }, func(state, _ string) {
				if state == "CONNECTED" {
					connected++
				}
			}, owncastTransport{server}, 100*time.Millisecond)
			if !errors.Is(err, chat.ErrAction) || strings.Contains(err.Error(), "fixture") || registrations.Load() != 1 || sockets.Load() > 1 {
				t.Fatal("bad session", err)
			}
			if fail == "" {
				if connected != 1 || len(events) != 3 || events[0].Text != "Just & visible text" || events[0].Badges != "BOT" || events[0].AuthorID != "" || events[1].Clear != chat.ClearItem || events[1].RelatedID != "event1" || events[2].RelatedID != "event2" {
					t.Fatal(events, connected)
				}
			} else if len(events) != 0 || (fail == "expired" || fail == "disabled") != (connected == 1) {
				t.Fatal("restricted data displayed", events)
			}
		})
	}
}

func TestOwncastHiddenContent(t *testing.T) {
	for _, raw := range []string{`"hidden":true`, `"hiddenAt":"x"`, `"private":true`, `"isPrivate":true`, `"whisper":true`} {
		var m owncastMessage
		if json.Unmarshal([]byte(strings.Replace(owncastLine, "{", "{"+raw+",", 1)), &m) != nil || len(m.events("s", "CHAT")) != 0 {
			t.Fatal(raw)
		}
	}
	for _, body := range []string{`<span hidden>private</span>`, `<script>hidden</script>`, `<iframe>hidden</iframe>`, `<style>hidden</style>`, `<img src="https://bad.example.org/">`} {
		if text, _ := owncastText(body); text != "" {
			t.Fatal(text)
		}
	}
}

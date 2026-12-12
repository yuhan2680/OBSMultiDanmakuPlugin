package extra

import (
	"bytes"
	"context"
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
)

const soopTestGuest = `{"CHANNEL":{"RESULT":1,"BJID":"owner","GRADE":"0","CHDOMAIN":"chat-DEA83649.sooplive.com","CHPT":"9000","BNO":"123","CHATNO":"42","BPWD":"N","TIER_TYPE":0,"P_MIN_TIER":"0"}}`
const soopTestOwner = `{"result":1,"data":[{"id":"owner","chat_ip":"222.168.54.73","chat_port":9000,"broad_no":123,"chat_no":42,"key":"ephemeral"}]}`

func soopFixtureClient(t *testing.T, transport fixtureTransport) {
	t.Helper()
	original := client
	client = &http.Client{Transport: transport, CheckRedirect: original.CheckRedirect}
	t.Cleanup(func() { client = original })
}

func TestSoopAccessBoundaries(t *testing.T) {
	for i, tc := range []struct {
		owner       bool
		room, reply string
		want        error
	}{
		{false, "owner", `{"CHANNEL":{"RESULT":0}}`, chat.ErrWaiting},
		{false, "owner/123", `{"CHANNEL":{"RESULT":"0"}}`, chat.ErrEnded},
		{false, "owner/124", soopTestGuest, chat.ErrEnded},
		{false, "owner", `{"CHANNEL":{"RESULT":-6}}`, chat.ErrAction},
		{false, "owner", `{"CHANNEL":{"RESULT":-14}}`, chat.ErrAction},
		{false, "owner", strings.Replace(soopTestGuest, `"N"`, `"Y"`, 1), chat.ErrAction},
		{false, "owner", strings.Replace(soopTestGuest, `"GRADE":"0"`, `"GRADE":"19"`, 1), chat.ErrAction},
		{false, "owner", strings.Replace(soopTestGuest, `"TIER_TYPE":0`, `"TIER_TYPE":1`, 1), chat.ErrAction},
		{false, "owner", strings.Replace(soopTestGuest, `"P_MIN_TIER":"0"`, `"P_MIN_TIER":"2"`, 1), chat.ErrAction},
		{false, "owner", strings.Replace(soopTestGuest, ".com", ".com.evil", 1), chat.ErrAction},
		{false, "owner", strings.Replace(soopTestGuest, "9000", "443", 1), chat.ErrAction},
		{false, "other", soopTestGuest, chat.ErrAction},
		{true, "owner", `{"result":-1,"msg":"test-token"}`, chat.ErrAction},
		{true, "other", soopTestOwner, chat.ErrAction},
		{true, "owner/999", soopTestOwner, chat.ErrEnded},
		{true, "owner", strings.Replace(soopTestOwner, "222.168.54.73", "127.0.0.1", 1), chat.ErrAction},
		{true, "owner", strings.Replace(soopTestOwner, "222.168.54.73", "192.168.1.2", 1), chat.ErrAction},
		{true, "owner", strings.Replace(soopTestOwner, "ephemeral", `bad\fkey`, 1), chat.ErrAction},
	} {
		t.Run(fmt.Sprint(i), func(t *testing.T) {
			calls := 0
			soopFixtureClient(t, func(req *http.Request) (*http.Response, error) {
				calls++
				if calls > 1 || req.Method != "POST" || (req.URL.String() == soopOwnerAPI) != tc.owner {
					t.Fatal("wrong destination or fallback")
				}
				return ciResponse(200, tc.reply), nil
			})
			ch, _, _ := strings.Cut(tc.room, "/")
			run := SoopWeb
			if tc.owner {
				run = SoopOfficial
			}
			err := run(t.Context(), chat.Config{ClientID: ch, Room: tc.room, Secret: func(string) string { return "test-token" }}, nil, nil)
			if calls != 1 || !errors.Is(err, tc.want) || strings.Contains(err.Error(), "test-token") {
				t.Fatal("wrong access outcome", err)
			}
		})
	}
}

func TestSoopOwnerNoRedirectOrFallback(t *testing.T) {
	calls := 0
	soopFixtureClient(t, func(req *http.Request) (*http.Response, error) {
		calls++
		if req.URL.String() != soopOwnerAPI || calls > 1 {
			t.Fatal("owner token redirected")
		}
		response := ciResponse(307, "")
		response.Header = http.Header{"Location": {"https://example.org/elsewhere"}}
		return response, nil
	})
	cfg := chat.Config{Room: "owner", ClientID: "owner"}
	run := func() {
		t.Helper()
		if !errors.Is(SoopOfficial(t.Context(), cfg, nil, nil), chat.ErrAction) {
			t.Fatal("expected credential refusal")
		}
	}
	run()
	cfg.Secret = func(string) string { return "test-token" }
	cfg.ClientID = "elsewhere"
	run()
	if calls != 0 {
		t.Fatal("token used with wrong room or missing grant")
	}
	cfg.ClientID = "owner"
	run()
	if calls != 1 {
		t.Fatal(calls)
	}
}

func TestSoopFramesAndEvents(t *testing.T) {
	r, _ := soopTarget("owner/123")
	fields := func(parts ...string) string { return "\f" + strings.Join(parts, "\f") + "\f" }
	joined := []byte{}
	for _, tc := range []struct {
		code              int
		body, kind, units string
	}{
		{5, fields("안녕하세요 👋", "u", "", "", "", "guest"), "text", ""},
		{18, fields("owner", "u", "guest", "10"), "gift", "별풍선 × 10"},
		{105, fields("", "owner", "u", "guest", "3"), "gift", "별풍선 × 3"},
		{87, fields("", "owner", "u", "guest", "", "", "", "", "", "25"), "gift", "애드벌룬 × 25"},
		{91, fields("owner", "u", "guest", "1"), "subscription", "× 1 个月"},
		{93, fields("owner", "u", "guest", "21", "", "", "", "2"), "subscription", "Tier 2 × 21 个月"},
		{108, fields("recipient", "other", "u", "guest", "", "", "3"), "subscription", "구독권 × 3"},
		{109, fields("", "", "123_4", "", "", "u", "guest"), "text", ""},
	} {
		packet := soopPacket(tc.code, tc.body)
		joined = append(joined, packet...)
		count := 0
		err := soopFrames(packet, func(kind int, f []string) error {
			count++
			e, ok := r.event(kind, f)
			if !ok || e.RoomID != r.room || e.Kind != tc.kind || e.AuthorID != "u" || e.AuthorName != "guest" || e.SourceUnits != tc.units || e.Amount != nil || kind == 5 && e.Text != "안녕하세요 👋" || kind == 109 && e.Emotes != "OGQ 123_4" {
				t.Fatal(kind, e)
			}
			return nil
		})
		if err != nil || count != 1 {
			t.Fatal(err, count)
		}
	}
	count := 0
	if err := soopFrames(joined, func(int, []string) error { count++; return nil }); err != nil || count != 8 {
		t.Fatal(err, count)
	}
	for _, v := range []string{"-3", "0", "1.5", "9999999999999999999999", "NaN", ""} {
		if _, ok := r.event(18, []string{"", "owner", "u", "guest", v}); ok {
			t.Fatal(v)
		}
	}
	if _, ok := r.event(18, []string{"", "other", "u", "guest", "10"}); ok {
		t.Fatal("wrong recipient")
	}
	for _, kind := range []int{5, 18, 105, 87, 91, 93, 108, 109, 127} {
		if _, ok := r.event(kind, nil); ok {
			t.Fatal(kind)
		}
	}
	for _, bad := range [][]byte{
		nil, []byte("other"), soopPacket(5, "missing separator"), soopPacket(5, "\f\xff\f"),
		[]byte("\x1b\t00-500000100\f"), []byte("\x1b\t00050000-100\f"), []byte("\x1b\t000500000200\f"),
		[]byte("\x1b\t000100000101\f"), bytes.Repeat(soopPacket(0, "\f"), 129), soopPacket(5, strings.Repeat("\f", 257)),
	} {
		if err := soopFrames(bad, func(int, []string) error { return nil }); err == nil {
			t.Fatal("malformed packet accepted")
		}
	}
}

func TestSoopWire(t *testing.T) {
	for _, scenario := range []string{"guest", "owner", "wrong room", "login denied", "join denied", "duplicate login", "cancel"} {
		t.Run(scenario, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), 4*time.Second)
			defer cancel()
			owner := scenario == "owner"
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
				if req.Header.Get("Origin") != soopOrigin || req.Header.Get("Sec-WebSocket-Protocol") != "chat" || req.URL.Path != "/Websocket/owner" {
					t.Error("wrong socket handshake")
					return
				}
				ws, err := websocket.Accept(w, req, &websocket.AcceptOptions{OriginPatterns: []string{"play.sooplive.com"}, Subprotocols: []string{"chat"}})
				if err != nil {
					t.Error(err)
					return
				}
				defer ws.CloseNow()
				send := func(code int, payload string) {
					if err := ws.Write(ctx, websocket.MessageBinary, soopPacket(code, payload)); err != nil {
						t.Error(err)
					}
				}
				expect := func(expected string) bool {
					kind, raw, err := ws.Read(ctx)
					if err != nil || kind != websocket.MessageBinary || string(raw) != expected {
						t.Error("unexpected client command", err)
						return false
					}
					return true
				}
				if !expect("\x1b\t000100000600\f\f\f16\f") {
					return
				}
				if scenario == "login denied" {
					send(1, "\f{\"error\":1}\f")
					return
				}
				send(1, "\f\f0000\f")
				command := "\x1b\t000200000800\f42\f\f\f\f\f"
				if owner {
					command = "\x1b\t000200001800\f42\fephemeral\f5\f\f\f"
				}
				if !expect(command) {
					return
				}
				if scenario == "duplicate login" {
					send(1, "\f\f0000\f")
					return
				}
				if scenario == "join denied" {
					send(2, "\f42\fowner\f{\"error\":1}\f")
					return
				}
				if scenario == "wrong room" {
					send(2, "\f42\fother\f")
					return
				}
				send(5, "\fbefore\fu\f\f\f\fguest\f")
				send(2, "\f42\fowner\f")
				send(4, "\fviewer\f")
				send(5, "\fhello\fu\f\f\f\fguest\f")
				if scenario == "cancel" {
					<-ctx.Done()
					return
				}
				if expect("\x1b\t000000000100\f") {
					send(88, "\f")
				}
			}))
			defer srv.Close()
			target, _ := url.Parse(srv.URL)
			soopFixtureClient(t, func(req *http.Request) (*http.Response, error) {
				if req.Header.Get("Authorization") != "" || req.Header.Get("Cookie") != "" {
					t.Error("leaked credentials")
				}
				if req.URL.String() == "https://chat-dea83649.sooplive.com:9001/Websocket/owner" {
					for _, k := range []string{"Key", "Version", "Protocol"} {
						if len(req.Header["Sec-WebSocket-"+k]) != 1 || len(req.Header["Sec-Websocket-"+k]) != 0 {
							t.Error("non-interoperable upgrade header", k)
						}
					}
					mapped := req.Clone(req.Context())
					mapped.URL.Scheme, mapped.URL.Host, mapped.Host = "http", target.Host, target.Host
					return http.DefaultTransport.RoundTrip(mapped)
				}
				raw, _ := io.ReadAll(req.Body)
				if owner {
					if req.URL.String() != soopOwnerAPI || string(raw) != "access_token=grant%2B123" {
						t.Fatal("invalid owner lookup")
					}
					return ciResponse(200, soopTestOwner), nil
				}
				args, _ := url.ParseQuery(string(raw))
				if req.URL.String() != soopGuestAPI+"owner" || args.Get("bid") != "owner" || args.Get("bno") != "123" || args.Get("access_token") != "" {
					t.Fatal("invalid public lookup")
				}
				return ciResponse(200, soopTestGuest), nil
			})
			r, _ := soopTarget("owner/123")
			var err error
			if owner {
				err = r.owner(ctx, "grant+123")
			} else {
				err = r.guest(ctx)
			}
			if err != nil {
				t.Fatal(err)
			}
			ready, events := false, 0
			err = r.session(ctx, 15*time.Millisecond, func(e chat.Event) {
				events++
				if !ready || e.Text != "hello" {
					t.Error("unverified message")
				}
				if scenario == "cancel" {
					cancel()
				}
			}, func(state, _ string) { ready = state == "CONNECTED" })
			switch scenario {
			case "guest", "owner":
				if !ready || events != 1 || !errors.Is(err, chat.ErrEnded) {
					t.Fatal(ready, events, err)
				}
			case "cancel":
				if !errors.Is(err, context.Canceled) {
					t.Fatal(err)
				}
			default:
				if ready || events != 0 || !errors.Is(err, chat.ErrAction) {
					t.Fatal(ready, events, err)
				}
			}
		})
	}
}

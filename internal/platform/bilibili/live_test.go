package bilibili

import (
	"bytes"
	"compress/zlib"
	"context"
	"crypto/hmac"
	"crypto/md5"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/andybalholm/brotli"
	"github.com/coder/websocket"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/chat"
)

func compressed(t *testing.T, version uint16, data []byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	var w io.WriteCloser
	if version == 2 {
		w = zlib.NewWriter(&buf)
	} else {
		w = brotli.NewWriter(&buf)
	}
	if _, err := w.Write(data); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	p := packet(opEvent, buf.Bytes())
	binary.BigEndian.PutUint16(p[6:8], version)
	return p
}

func TestFrameLimitsAndConcatenation(t *testing.T) {
	line := packet(opEvent, []byte("payload"))
	for _, v := range []uint16{2, 3} {
		count := 0
		p := compressed(t, v, append(append([]byte{}, line...), line...))
		if err := decodeFrame(p, func(op uint32, body []byte) error {
			count++
			if op != opEvent || string(body) != "payload" {
				t.Fatal("incorrect frame")
			}
			return nil
		}); err != nil || count != 2 {
			t.Fatalf("decode ver %d: %v, events=%d", v, err, count)
		}
	}
	oversize := compressed(t, 2, make([]byte, maxDecoded+1))
	nested := compressed(t, 2, compressed(t, 3, compressed(t, 2, line)))
	badlen := append([]byte{}, line...)
	binary.BigEndian.PutUint32(badlen[:4], 0)
	for _, p := range [][]byte{nil, line[:10], badlen, nested, oversize, bytes.Repeat(line, maxPackets+1)} {
		if err := decodeFrame(p, func(uint32, []byte) error { return nil }); !errors.Is(err, errFrame) {
			t.Fatal("invalid frame accepted")
		}
	}
}

func TestSocketDestinations(t *testing.T) {
	for _, u := range []string{"ws://broadcastlv.chat.bilibili.com/sub", "wss://bilibili.com.evil.test", "wss://s@broadcastlv.chat.bilibili.com", "wss://127.0.0.1/sub"} {
		if allowedSocket(u) {
			t.Fatal("invalid endpoint allowed")
		}
	}
	if !allowedSocket("wss://broadcastlv.chat.bilibili.com:443/sub") {
		t.Fatal("valid endpoint rejected")
	}
}

type routedClient struct {
	dest *url.URL
	base http.RoundTripper
}

func (r routedClient) RoundTrip(req *http.Request) (*http.Response, error) {
	cp := req.Clone(req.Context())
	cp.URL.Host = r.dest.Host
	cp.Host = r.dest.Host
	return r.base.RoundTrip(cp)
}

func TestOpenPlatformSession(t *testing.T) {
	const appID = int64(9223372036854775000)
	const fixture = `{"cmd":"LIVE_OPEN_PLATFORM_DM","data":{"room_id":12,"uname":"玩家🐈","open_id":"u","msg":"你好！","msg_id":"m","timestamp":1700000000}}`
	var beats, wsBeats, ended atomic.Int32
	emitted := make(chan chat.Event, 1)
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/sub" {
			conn, err := websocket.Accept(w, r, nil)
			if err != nil {
				return
			}
			defer conn.CloseNow()
			ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
			defer cancel()
			_, first, err := conn.Read(ctx)
			if err != nil {
				return
			}
			if !bytes.Equal(first, packet(opAuth, []byte(`{"token":"fixture"}`))) {
				t.Error("wrong WebSocket auth packet")
				return
			}
			conn.Write(ctx, websocket.MessageBinary, packet(opAuthReply, []byte(`{"code":0}`)))
			for {
				_, p, err := conn.Read(ctx)
				if err != nil {
					return
				}
				if !bytes.Equal(p, packet(opHeartbeat, []byte("{}"))) {
					t.Error("wrong heartbeat packet")
					return
				}
				if wsBeats.Add(1) == 1 {
					conn.Write(ctx, websocket.MessageBinary, packet(opEvent, []byte(fixture)))
				}
				conn.Write(ctx, websocket.MessageBinary, packet(opHeartbeatReply, []byte{0, 0, 0, 0}))
			}
		}
		body, _ := io.ReadAll(r.Body)
		hash := md5.Sum(body)
		want := fmt.Sprintf("x-bili-accesskeyid:operator\nx-bili-content-md5:%x\nx-bili-signature-method:HMAC-SHA256\nx-bili-signature-nonce:%s\nx-bili-signature-version:1.0\nx-bili-timestamp:%s", hash, r.Header.Get("x-bili-signature-nonce"), r.Header.Get("x-bili-timestamp"))
		mac := hmac.New(sha256.New, []byte("secret"))
		mac.Write([]byte(want))
		if r.Header.Get("Authorization") != hex.EncodeToString(mac.Sum(nil)) || r.Header.Get("x-bili-accesskeyid") != "operator" {
			t.Error("incorrect signature")
		}
		switch r.URL.Path {
		case "/start":
			var req struct {
				App  int64  `json:"app_id"`
				Code string `json:"code"`
			}
			if json.Unmarshal(body, &req) != nil || req.App != appID || req.Code != "identity" {
				t.Error("wrong start body")
			}
			fmt.Fprint(w, `{"code":0,"data":{"game_info":{"game_id":"g"},"anchor_info":{"room_id":12},"websocket_info":{"auth_body":"{\"token\":\"fixture\"}","wss_link":["wss://socket.bilibili.com/sub"]}}}`)
		case "/heartbeat":
			if string(body) != `{"game_id":"g"}` {
				t.Error("wrong heartbeat body")
			}
			beats.Add(1)
			fmt.Fprint(w, `{"code":0}`)
		case "/end":
			if !strings.Contains(string(body), `"game_id":"g"`) {
				t.Error("wrong end body")
			}
			ended.Add(1)
			fmt.Fprint(w, `{"code":0}`)
		default:
			t.Errorf("unexpected route %s", r.URL.Path)
		}
	}))
	defer srv.Close()
	dest, _ := url.Parse(srv.URL)
	httpClient := &http.Client{Transport: routedClient{dest, srv.Client().Transport}}
	s := session{api{srv.URL + "/", httpClient, credentials{appID, "operator", "secret", "identity"}}, 10 * time.Millisecond, 15 * time.Millisecond, time.Second}
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	done := make(chan error, 1)
	var counts [4]atomic.Int32
	go func() {
		done <- s.runProject(ctx, "12", func(e chat.Event) { emitted <- e }, func(string, string) {}, func(step chat.ProjectStep) { counts[step].Add(1) })
	}()
	select {
	case event := <-emitted:
		if event.RoomID != "12" || event.AuthorName != "玩家🐈" || event.Text != "你好！" || event.EventID != "m" || event.Kind != "text" {
			t.Fatal("incorrect chat mapping")
		}
	case err := <-done:
		t.Fatalf("session ended early: %v", err)
	case <-ctx.Done():
		t.Fatal("no chat received")
	}
	for beats.Load() == 0 || wsBeats.Load() < 2 || counts[chat.ProjectHeartbeat].Load() == 0 {
		if ctx.Err() != nil {
			t.Fatal("heartbeats missing")
		}
		time.Sleep(time.Millisecond)
	}
	cancel()
	if err := <-done; !errors.Is(err, context.Canceled) {
		t.Fatalf("unexpected shutdown: %v", err)
	}
	if ended.Load() != 1 || counts[chat.ProjectStarted].Load() != 1 || counts[chat.ProjectEnded].Load() != 1 || counts[chat.ProjectUnconfirmed].Load() != 0 {
		t.Fatal("project cleanup missing")
	}
}

func TestForeignRoomAndTermination(t *testing.T) {
	emit := func(chat.Event) { t.Fatal("foreign or unsupported event forwarded") }
	for _, msg := range []string{
		`{"cmd":"LIVE_OPEN_PLATFORM_DM","data":{"room_id":99,"msg":"hello"}}`,
		`{"cmd":"LIVE_OPEN_PLATFORM_DM","data":{"room_id":12,"game_id":"old","msg":"previous session"}}`,
		`{"cmd":"LIVE_OPEN_PLATFORM_LIVE_END","data":{"room_id":12,"game_id":"old"}}`,
		`{"cmd":"DANMU_MSG","data":{"msg":"hello"}}`,
		`{"cmd":"LIVE_OPEN_PLATFORM_INTERACTION_END","data":{"game_id":"old"}}`,
	} {
		if err := handleEvent([]byte(msg), "g", "12", emit); err != nil {
			t.Fatal(err)
		}
	}
	if err := handleEvent([]byte(`{"cmd":"LIVE_OPEN_PLATFORM_INTERACTION_END","data":{"game_id":"g"}}`), "g", "12", emit); !errors.Is(err, chat.ErrEnded) {
		t.Fatal("missing end state")
	}
}

func TestProjectRequiresExplicitEndConfirmation(t *testing.T) {
	for _, response := range []string{
		`{"code":0}`, `{"code":7000}`, `{"code":7003}`, `{"code":5001}`,
		`{"code":0,"code":7003}`, `{"code":7003,"Code":0}`, `{}`, `{"code":null}`, "invalid",
	} {
		t.Run(response, func(t *testing.T) {
			var ended atomic.Int32
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch r.URL.Path {
				case "/start":
					// ID is known but the other metadata is malformed.
					fmt.Fprint(w, `{"code":0,"data":{"game_info":{"game_id":"fixture-private"},"anchor_info":{"room_id":"bad"}}}`)
				case "/end":
					var b struct {
						Project string `json:"game_id"`
					}
					if json.NewDecoder(r.Body).Decode(&b) != nil || b.Project != "fixture-private" {
						t.Error("missing project cleanup id")
					}
					ended.Add(1)
					io.WriteString(w, response)
				default:
					t.Error("unexpected path")
				}
			}))
			defer srv.Close()
			var got []chat.ProjectStep
			s := session{api: api{srv.URL + "/", srv.Client(), credentials{1, "operator", "secret", "identity"}}}
			err := s.runProject(t.Context(), "", func(chat.Event) {}, func(string, string) {}, func(step chat.ProjectStep) { got = append(got, step) })
			want := chat.ProjectUnconfirmed
			if response == `{"code":0}` {
				want = chat.ProjectEnded
			}
			if ended.Load() != 1 || !errors.Is(err, chat.ErrAction) || strings.Contains(err.Error(), "fixture-private") || len(got) != 2 || got[0] != chat.ProjectStarted || got[1] != want {
				t.Fatal("unverified end or orphaned project", got, err)
			}
		})
	}
}

func TestUnknownStartRequiresManualCheck(t *testing.T) {
	for _, scenario := range []string{"lost reply", "invalid", "duplicate", "upstream", "rejected", "before write"} {
		t.Run(scenario, func(t *testing.T) {
			var requests atomic.Int32
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				requests.Add(1)
				if r.URL.Path != "/start" {
					t.Errorf("unexpected path %s", r.URL.Path)
				}
				switch scenario {
				case "lost reply":
					c, _, err := w.(http.Hijacker).Hijack()
					if err != nil {
						t.Error(err)
						return
					}
					c.Close()
				case "invalid":
					io.WriteString(w, "truncated response")
				case "duplicate":
					io.WriteString(w, `{"code":7003,"CODE":0}`)
				case "upstream":
					w.WriteHeader(http.StatusBadGateway)
				case "rejected":
					io.WriteString(w, `{"code":7002}`)
				}
			}))
			defer srv.Close()
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			if scenario == "before write" {
				cancel()
			}
			s := session{api: api{srv.URL + "/", srv.Client(), credentials{1, "operator", "secret", "identity"}}}
			var steps []chat.ProjectStep
			err := s.runProject(ctx, "", func(chat.Event) {}, func(string, string) {}, func(step chat.ProjectStep) { steps = append(steps, step) })
			if scenario == "before write" || scenario == "rejected" {
				if err == nil || len(steps) > 0 || scenario == "before write" && requests.Load() != 0 {
					t.Fatal("known disposition marked uncertain", steps)
				}
			} else if requests.Load() != 1 || !errors.Is(err, errStartUnknown) || !errors.Is(err, chat.ErrAction) || len(steps) != 1 || steps[0] != chat.ProjectStartUnconfirmed {
				t.Fatal("lost start reply hidden or retried", steps, err)
			}
		})
	}
}

func TestStartWithoutGameIDIsNotRetried(t *testing.T) {
	for _, response := range []string{`{"code":0}`, `{"code":0,"data":{"game_info":{"game_id":"  "}}}`, `{"code":0,"data":null}`} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != "/start" {
				t.Error("end request without a project ID")
			}
			io.WriteString(w, response)
		}))
		s := session{api: api{srv.URL + "/", srv.Client(), credentials{1, "operator", "secret", "identity"}}}
		var got []chat.ProjectStep
		err := s.runProject(t.Context(), "", func(chat.Event) {}, func(string, string) {}, func(step chat.ProjectStep) { got = append(got, step) })
		srv.Close()
		if !errors.Is(err, chat.ErrAction) || len(got) != 1 || got[0] != chat.ProjectStartUnconfirmed {
			t.Fatal(got, err)
		}
	}
}

func TestOfficialRoomComparisonClosesMismatchedProject(t *testing.T) {
	var ended atomic.Bool
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/start":
			fmt.Fprint(w, `{"code":0,"data":{"anchor_info":{"room_id":3456789},"game_info":{"game_id":"scene"},"websocket_info":{"auth_body":"{}","wss_link":["wss://comet.chat.bilibili.com/sub"]}}}`)
		case "/end":
			ended.Store(true)
			fmt.Fprint(w, `{"code":0}`)
		default:
			t.Error("unexpected lookup or connection", r.URL.Path)
		}
	}))
	defer srv.Close()
	s := session{api: api{srv.URL + "/", srv.Client(), credentials{1, "operator", "private", "identity"}}}
	err := s.run(t.Context(), "789", func(chat.Event) {}, func(string, string) {})
	if !errors.Is(err, chat.ErrAction) || !strings.Contains(err.Error(), "长房间号") || !ended.Load() {
		t.Fatal("expected canonical-room guidance and project cleanup", err)
	}
}

func TestContinuousEventsCannotMaskMissedHeartbeats(t *testing.T) {
	// This peer delivers a danmaku on every client heartbeat, but never sends
	// the protocol heartbeat reply. Read deadlines alone would never expire.
	var delivered atomic.Int32
	var ended atomic.Bool
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/start":
			fmt.Fprint(w, `{"code":0,"data":{"game_info":{"game_id":"g"},"anchor_info":{"room_id":12},"websocket_info":{"auth_body":"{}","wss_link":["wss://socket.bilibili.com/sub"]}}}`)
		case "/heartbeat":
			fmt.Fprint(w, `{"code":0}`)
		case "/end":
			ended.Store(true)
			fmt.Fprint(w, `{"code":0}`)
		case "/sub":
			ws, err := websocket.Accept(w, r, nil)
			if err != nil {
				return
			}
			defer ws.CloseNow()
			ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
			defer cancel()
			if _, _, err = ws.Read(ctx); err != nil {
				return
			}
			if ws.Write(ctx, websocket.MessageBinary, packet(opAuthReply, []byte(`{"code":0}`))) != nil {
				return
			}
			for {
				if _, _, err = ws.Read(ctx); err != nil {
					return
				}
				if ws.Write(ctx, websocket.MessageBinary, packet(opEvent, []byte(`{"cmd":"LIVE_OPEN_PLATFORM_DM","data":{"room_id":12,"msg":"fixture"}}`))) != nil {
					return
				}
			}
		default:
			t.Errorf("unexpected path %s", r.URL.Path)
		}
	}))
	defer srv.Close()
	dest, _ := url.Parse(srv.URL)
	s := session{api{srv.URL + "/", &http.Client{Transport: routedClient{dest, srv.Client().Transport}}, credentials{12, "operator", "secret", "identity"}}, 20 * time.Millisecond, 10 * time.Millisecond, 100 * time.Millisecond}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	err := s.run(ctx, "12", func(chat.Event) { delivered.Add(1) }, func(string, string) {})
	if err == nil || !strings.Contains(err.Error(), "心跳超时") || delivered.Load() < 2 || !ended.Load() {
		t.Fatalf("missing watchdog/cleanup: err=%v events=%d ended=%v", err, delivered.Load(), ended.Load())
	}
}

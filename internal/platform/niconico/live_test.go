package niconico

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"testing/iotest"
	"time"

	"github.com/coder/websocket"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/chat"
	"google.golang.org/protobuf/encoding/protowire"
)

func data(id protowire.Number, b []byte) []byte {
	return protowire.AppendBytes(protowire.AppendTag(nil, id, protowire.BytesType), b)
}
func num(id protowire.Number, n uint64) []byte {
	return protowire.AppendVarint(protowire.AppendTag(nil, id, protowire.VarintType), n)
}
func frame(b []byte) []byte { return append(protowire.AppendVarint(nil, uint64(len(b))), b...) }
func messageFrame(kind protowire.Number, id string, fields ...[]byte) []byte {
	meta := append(data(1, []byte(id)), data(2, num(1, 1700000000))...)
	return frame(append(data(1, meta), data(2, data(kind, bytes.Join(fields, nil)))...))
}

type roundTrip func(*http.Request) (*http.Response, error)

func (f roundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestWatchHeartbeatViewRotationAndGifts(t *testing.T) {
	const room = "lv123"
	const control = "wss://a.live2.nicovideo.jp/wsapi/v2/watch/123"
	const base = "https://mpn.live.nicovideo.jp"
	ctx, cancel := context.WithTimeout(t.Context(), 6*time.Second)
	defer cancel()
	var keepalive atomic.Bool
	var gotChat atomic.Bool
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/watch/" + room:
			props := fmt.Sprintf(`{"program":{"nicoliveProgramId":"lv123","status":"ON_AIR"},"site":{"relive":{"webSocketUrl":%q}}}`, control)
			fmt.Fprintf(w, `<script data-props="%s" id="embedded-data"></script>`, html.EscapeString(props))
		case "/wsapi/v2/watch/123":
			ws, err := websocket.Accept(w, r, &websocket.AcceptOptions{OriginPatterns: []string{"live.nicovideo.jp"}})
			if err != nil {
				return
			}
			defer ws.CloseNow()
			_, body, err := ws.Read(ctx)
			if err != nil || !strings.Contains(string(body), "startWatching") {
				t.Error("missing watch start")
				return
			}
			for _, msg := range []string{`{"type":"ping"}`, `{"type":"seat","data":{"keepIntervalSec":1}}`, `{"type":"messageServer","data":{"viewUri":"` + base + `/api/view/v4/session"}}`} {
				if ws.Write(ctx, websocket.MessageText, []byte(msg)) != nil {
					return
				}
			}
			pong := false
			for {
				_, body, err := ws.Read(ctx)
				if err != nil {
					return
				}
				var n notice
				json.Unmarshal(body, &n)
				if n.Type == "pong" {
					pong = true
				}
				if n.Type == "keepSeat" && pong {
					keepalive.Store(true)
				}
			}
		case "/api/view/v4/session":
			if r.URL.Query().Get("at") == "now" {
				w.Write(frame(data(2, data(2, data(1, []byte(base+"/data/backward/private"))))))
				w.Write(frame(data(1, data(3, []byte(base+"/data/segment/v4/one")))))
				w.Write(frame(data(4, num(1, 1234))))
				return
			}
			if r.URL.Query().Get("at") != "1234" {
				t.Error("wrong cursor")
				return
			}
			w.Write(frame(data(1, data(3, []byte(base+"/data/segment/v4/two")))))
		case "/data/segment/v4/one":
			w.Write(messageFrame(1, "one", data(1, []byte("メッセージ")), data(2, []byte("作者")), data(6, []byte("hash")), num(4, 1)))
		case "/data/segment/v4/two":
			for !keepalive.Load() || !gotChat.Load() {
				select {
				case <-ctx.Done():
					return
				case <-time.After(10 * time.Millisecond):
				}
			}
			w.Write(messageFrame(8, "two", data(3, []byte("B")), num(4, 300), data(5, []byte("祝")), data(6, []byte("風船"))))
			w.Write(frame(data(4, data(9, num(1, 1)))))
		default:
			t.Error("unexpected endpoint", r.URL.Path)
			http.NotFound(w, r)
		}
	})
	srv := httptest.NewServer(handler)
	defer srv.Close()
	local, _ := url.Parse(srv.URL)
	client := &http.Client{Transport: roundTrip(func(r *http.Request) (*http.Response, error) {
		q := r.Clone(r.Context())
		q.URL.Host = local.Host
		q.URL.Scheme = "http"
		return srv.Client().Transport.RoundTrip(q)
	})}
	var events []chat.Event
	var connected int
	var phases []string
	err := run(ctx, client, room, func(e chat.Event) {
		events = append(events, e)
		if e.EventID == "one" {
			gotChat.Store(true)
		}
	}, func(s, detail string) {
		if s == "CONNECTING" {
			phases = append(phases, detail)
		}
		if s == "CONNECTED" {
			connected++
		}
	})
	if strings.Join(phases, "/") != "正在读取 NicoNico 公开节目页/正在连接 NicoNico 节目服务/正在等待 NicoNico 评论流" {
		t.Fatalf("unexpected connection progress: %q", phases)
	}
	if !errors.Is(err, chat.ErrEnded) || connected != 1 || len(events) != 2 {
		t.Fatalf("err %v, connected %d, events %#v", err, connected, events)
	}
	if e := events[0]; e.RoomID != room || e.Kind != "text" || e.AuthorID != "hash" || e.AuthorName != "作者" || e.Badges != "Premium" || e.Text != "メッセージ" || e.PublishedAt.Unix() != 1700000000 {
		t.Fatal(e)
	}
	if e := events[1]; e.EventID != "two" || e.Kind != "gift" || e.SourceUnits != "300 pt" || e.Text != "風船 · 祝" || e.Amount != nil {
		t.Fatal(e)
	}
}

func TestProgramPageFailure(t *testing.T) {
	for _, tc := range []struct {
		name   string
		status int
		want   error
	}{
		{"transport", 0, chat.ErrRoomPage},
		{"incomplete", 200, chat.ErrRoomPage},
		{"service", 503, chat.ErrRoomPage},
		{"restricted", 403, chat.ErrAction},
		{"rate-limited", 429, chat.ErrLimited},
		{"canceled", -1, context.Canceled},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			client := &http.Client{Transport: roundTrip(func(*http.Request) (*http.Response, error) {
				if tc.status <= 0 {
					if tc.status < 0 {
						cancel()
					}
					return nil, errors.New("private transport details")
				}
				return &http.Response{StatusCode: tc.status, Body: io.NopCloser(iotest.ErrReader(io.ErrUnexpectedEOF))}, nil
			})}
			var phases []string
			err := run(ctx, client, "lv123456", nil, func(s, detail string) {
				phases = append(phases, s+" "+detail)
			})
			if !errors.Is(err, tc.want) || strings.Contains(err.Error(), "private") || strings.Join(phases, "/") != "CONNECTING 正在读取 NicoNico 公开节目页" {
				t.Fatalf("got %v (%v), want %v", err, phases, tc.want)
			}
		})
	}
}

func TestProgramRateLimitKeepsServerDeadline(t *testing.T) {
	client := &http.Client{Transport: roundTrip(func(*http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: 429, Header: http.Header{"Retry-After": {"120"}}, Body: http.NoBody}, nil
	})}
	err := run(t.Context(), client, "lv123456", nil, func(string, string) {})
	if detail, delay := chat.RetryInfo(err); !errors.Is(err, chat.ErrLimited) || delay < 115*time.Second || detail == "" {
		t.Fatal(err, delay)
	}
}

func TestUserBroadcastDiscovery(t *testing.T) {
	const endpoint = "wss://a.live2.nicovideo.jp/unama/wsapi/v2/watch/456"
	client := &http.Client{Transport: roundTrip(func(*http.Request) (*http.Response, error) {
		data := `{"program":{"nicoliveProgramId":"lv5","status":"ON_AIR","commentFollowerOnlyMode":{"isEnabled":true}},` +
			`"userProgramWatch":{"payment":{"hasTicket":false},"isCountryRestrictionTarget":false},"socialGroup":{"isPayChannel":true},` +
			`"site":{"relive":{"webSocketUrl":"` + endpoint + `"}}}`
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`<script id="embedded-data" data-props="` + html.EscapeString(data) + `"></script>`))}, nil
	})}
	if got, err := discover(t.Context(), client, "https://live.nicovideo.jp/watch/lv5", "lv5"); err != nil || got != endpoint {
		t.Fatal(got, err)
	}
}

func TestProgramRestrictionsAndMalformedFrames(t *testing.T) {
	for _, tc := range []struct {
		props  string
		expect error
	}{
		{`"status":"RELEASED"`, chat.ErrWaiting},
		{`"status":"ENDED"`, chat.ErrEnded},
		{`"status":"BEFORE_OPEN"`, chat.ErrWaiting},
		{`"status":"ON_AIR","isMemberOnly":true`, errAccess},
		{`"status":"ON_AIR","isPayProgram":true`, errAccess},
		{`"status":"ON_AIR","isPrivate":true`, errAccess},
		{`"status":"ON_AIR","isTest":true`, errAccess},
		{`"status":"ON_AIR","isFollowerOnly":true`, errAccess},
		{`"status":"ON_AIR"},"userProgramWatch":{"isCountryRestrictionTarget":true`, errAccess},
	} {
		client := &http.Client{Transport: roundTrip(func(*http.Request) (*http.Response, error) {
			v := `{"program":{"nicoliveProgramId":"lv5",` + tc.props + `},"site":{"relive":{"webSocketUrl":"wss://a.live2.nicovideo.jp/wsapi/v2/test"}}}`
			return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`<script id="embedded-data" data-props="` + html.EscapeString(v) + `"></script>`))}, nil
		})}
		if _, err := discover(t.Context(), client, "https://live.nicovideo.jp/watch/lv5", "lv5"); !errors.Is(err, tc.expect) {
			t.Fatalf("program %s: got %v, want %v", tc.props, err, tc.expect)
		}
	}
	for _, raw := range []string{"http://mpn.live.nicovideo.jp/data/segment/x", "https://evil.example/data/segment/x", "https://mpn.live.nicovideo.jp@bad.test/data/segment/x", "https://mpn.live.nicovideo.jp/data/backward/x"} {
		if validEndpoint(raw, "https", "/data/segment/") {
			t.Fatal(raw)
		}
	}
	if err := frames(t.Context(), bytes.NewReader(protowire.AppendVarint(nil, 2<<20)), func([]byte) error { return nil }); !errors.Is(err, chat.ErrAction) {
		t.Fatal(err)
	}
	if err := message([]byte{0xff}, "lv5", func(chat.Event) { t.Fatal("invalid event") }); !errors.Is(err, chat.ErrAction) {
		t.Fatal(err)
	}
	if err := Run(t.Context(), chat.Config{Room: "http://localhost"}, nil, nil); !errors.Is(err, chat.ErrAction) {
		t.Fatal(err)
	}
}

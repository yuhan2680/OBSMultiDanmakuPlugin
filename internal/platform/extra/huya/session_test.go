package huya

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/coder/websocket"

	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/chat"
)

type httpFunc func(*http.Request) (*http.Response, error)

func (f httpFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func approved() chat.Config {
	return chat.Config{Room: "alice", Mode: "web", DirectReadApproved: true}
}

func TestNoPermissionNoTraffic(t *testing.T) {
	s := newService()
	s.client.Transport = httpFunc(func(*http.Request) (*http.Response, error) { t.Fatal("network access"); return nil, nil })
	for _, cfg := range []chat.Config{
		{Room: "alice", Mode: "web"}, {Room: "alice", Mode: "browser", DirectReadApproved: true},
		{Room: "../abc", Mode: "web", DirectReadApproved: true}, {Room: "g", Mode: "web", DirectReadApproved: true},
		{Room: "Search", Mode: "web", DirectReadApproved: true},
	} {
		if err := s.run(t.Context(), cfg, nil, nil); err != errPermission {
			t.Error(err)
		}
	}
}

func TestStopAtPageRefusal(t *testing.T) {
	for _, tc := range []struct {
		status  int
		content string
	}{
		{302, pageFixture}, {403, pageFixture}, {429, pageFixture}, {503, pageFixture}, {200, "not a room"}, {200, pageFixture + strings.Repeat(" ", pageLimit)},
	} {
		s := newService()
		n := 0
		s.client.Transport = httpFunc(func(r *http.Request) (*http.Response, error) {
			n++
			if n > 1 || r.URL.String() != root+"/alice" {
				t.Fatal("redirected or retried")
			}
			return &http.Response{StatusCode: tc.status, Header: http.Header{"Location": {"https://elsewhere.invalid/private"}}, Body: io.NopCloser(strings.NewReader(tc.content))}, nil
		})
		if err := s.run(t.Context(), approved(), nil, nil); !errors.Is(err, chat.ErrAction) || n != 1 {
			t.Fatal(err, n)
		}
	}
}

func stub(t *testing.T, pages func(int32) string, frames func(context.Context, *websocket.Conn)) (service, *atomic.Int32) {
	t.Helper()
	var n atomic.Int32
	// The server is only used for the WebSocket. All HTTPS page requests are
	// served by an in-memory transport, even on invalid requests.
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Origin") != root {
			t.Error("unexpected origin")
			return
		}
		ws, err := websocket.Accept(w, r, &websocket.AcceptOptions{OriginPatterns: []string{"www.huya.com"}})
		if err != nil {
			t.Error(err)
			return
		}
		defer ws.CloseNow()
		ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
		defer cancel()
		for _, want := range [][]byte{sampleRoom.subscribe(), heartbeat()} {
			typ, data, err := ws.Read(ctx)
			if err != nil || typ != websocket.MessageBinary || !bytes.Equal(data, want) {
				t.Errorf("wrong subscription or heartbeat %v", err)
				return
			}
		}
		frames(ctx, ws)
	}))
	t.Cleanup(server.Close)
	s := newService()
	s.socket = "ws" + strings.TrimPrefix(server.URL, "http")
	s.client.Transport = httpFunc(func(r *http.Request) (*http.Response, error) {
		if r.Header.Get("Cookie") != "" || r.Header.Get("Authorization") != "" {
			t.Error("unexpected credentials")
		}
		if r.URL.String() == server.URL {
			return http.DefaultTransport.RoundTrip(r)
		}
		if r.Method != "GET" || r.URL.String() != root+"/alice" {
			t.Error("unexpected request")
			return nil, errors.New("unexpected request")
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(pages(n.Add(1))))}, nil
	})
	return s, &n
}

func TestReadOneBroadcast(t *testing.T) {
	gotBeat := make(chan bool, 1)
	s, n := stub(t, func(i int32) string {
		if i > 1 {
			return strings.Replace(pageFixture, "8912345678901234567", "8912345678901234568", 1)
		}
		return pageFixture
	}, func(ctx context.Context, ws *websocket.Conn) {
		for _, p := range [][]byte{
			single("chat:42", message), wrap(cmdHeartbeatAck, "\x0c"), []byte(registered), single("live:43", message), single("chat:42", message),
			batch("live:42", 1, item(giftURI, gift, 8)),
		} {
			if err := ws.Write(ctx, websocket.MessageBinary, p); err != nil {
				t.Error(err)
				return
			}
		}
		typ, data, err := ws.Read(ctx)
		gotBeat <- err == nil && typ == websocket.MessageBinary && bytes.Equal(data, heartbeat())
		for err == nil {
			_, _, err = ws.Read(ctx)
		}
	})
	s.beat = 10 * time.Millisecond
	s.recheck = 150 * time.Millisecond
	var events []chat.Event
	connected := 0
	ctx, cancel := context.WithTimeout(t.Context(), 4*time.Second)
	defer cancel()
	err := s.run(ctx, approved(), func(e chat.Event) {
		if connected != 1 {
			t.Error("event without acceptance")
		}
		events = append(events, e)
	}, func(state, _ string) {
		if state == "CONNECTED" {
			connected++
		}
	})
	if !errors.Is(err, chat.ErrAction) || connected != 1 || n.Load() != 2 || len(events) != 2 || events[0].Kind != "text" || events[1].Kind != "gift" {
		t.Fatal(err, connected, n.Load(), events)
	}
	select {
	case beat := <-gotBeat:
		if !beat {
			t.Fatal("missing heartbeat")
		}
	default:
		t.Fatal("heartbeat was never received")
	}
}

func TestRequirePositiveSubscription(t *testing.T) {
	for _, reply := range [][]byte{wrap(cmdSubscribed, "\x00\x01"), wrap(cmdSubscribed, "\x1c"), wrap(cmdDeregistered, ""), []byte{0, cmdSubscribed}, nil} {
		s, n := stub(t, func(int32) string { return pageFixture }, func(ctx context.Context, ws *websocket.Conn) {
			if reply == nil {
				_, _, _ = ws.Read(ctx)
				return
			}
			_ = ws.Write(ctx, websocket.MessageBinary, reply)
			_ = ws.Write(ctx, websocket.MessageBinary, single("chat:42", message))
		})
		if reply == nil {
			s.login = 350 * time.Millisecond
		}
		err := s.run(t.Context(), approved(), func(chat.Event) { t.Error("premature message") }, func(string, string) { t.Error("premature status") })
		if !errors.Is(err, chat.ErrAction) || n.Load() != 1 {
			t.Fatal(err, n.Load())
		}
	}
}

func TestCancellationLeavesNoPolling(t *testing.T) {
	s, n := stub(t, func(int32) string { return pageFixture }, func(ctx context.Context, ws *websocket.Conn) {
		_ = ws.Write(ctx, websocket.MessageBinary, []byte(registered))
		_, _, _ = ws.Read(ctx)
	})
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	err := s.run(ctx, approved(), func(chat.Event) { t.Error("unexpected event") }, func(string, string) { cancel() })
	if !errors.Is(err, context.Canceled) || n.Load() != 1 {
		t.Fatal(err, n.Load())
	}
}

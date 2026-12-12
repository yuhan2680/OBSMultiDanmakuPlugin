package extra

import (
	"context"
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

	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/chat"
)

func altTestChannel(start time.Time) string {
	return fmt.Sprintf(`{"data":{"username":"artist","allStreamsAdult":false,"isAdult":false,"stream":{"isLive":true,"isAdult":false,"startedAt":%q}}}`, start.UTC().Format(time.RFC3339Nano))
}

func TestAltstreamPublicChannelAccess(t *testing.T) {
	start := time.Now().Add(-2 * time.Hour)
	profile := altTestChannel(start)
	checks := 0
	useFixtureClient(t, func(r *http.Request) (*http.Response, error) {
		checks++
		if r.URL.String() != altBase+"v1/channels/artist" || r.Header.Get("Authorization") != "" || r.Header.Get("Cookie") != "" {
			t.Fatal("unexpected request")
		}
		return fixtureResponse(200, profile), nil
	})
	for _, room := range []string{"", "./artist", "api", "aa?room=1", "artist/other"} {
		if _, err := altStart(t.Context(), room); !errors.Is(err, chat.ErrAction) {
			t.Fatal("accepted room", room)
		}
	}
	if checks != 0 {
		t.Fatal("outgoing request for non-channel")
	}
	s := altSession{started: start, timeline: altTimeline{room: "artist", since: time.Now().UnixMilli()}}
	for _, d := range []time.Duration{0, -280 * time.Millisecond, 34831 * time.Millisecond, time.Minute, 61 * time.Second, -61 * time.Second, 2 * time.Hour} {
		profile = altTestChannel(start.Add(d))
		err := s.verify(t.Context())
		if d.Abs() <= time.Minute && err != nil || d.Abs() > time.Minute && !errors.Is(err, chat.ErrEnded) {
			t.Fatal("start drift", d, err)
		}
	}
	s.timeline.since = start.Add(18 * time.Second).UnixMilli()
	profile = altTestChannel(start.Add(19 * time.Second))
	if !errors.Is(s.verify(t.Context()), chat.ErrEnded) {
		t.Fatal("accepted new start after joining")
	}
	for _, tc := range []struct {
		old, new string
		want     error
	}{
		{"artist", "other", chat.ErrAction},
		{`"allStreamsAdult":false`, `"allStreamsAdult":true`, chat.ErrAction},
		{`"isAdult":false`, `"isAdult":true`, chat.ErrAction},
		{`"isLive":true,"isAdult":false`, `"isLive":true,"isAdult":true`, chat.ErrAction},
		{`"isLive":true`, `"isLive":true,"private":true`, chat.ErrAction},
		{`"isLive":true`, `"isLive":false`, chat.ErrEnded},
		{`"isLive":true`, `"isLive":null`, chat.ErrAction},
		{`"isLive":true`, `"isLive":false,"IsLive":true`, chat.ErrAction},
	} {
		profile = strings.Replace(altTestChannel(start), tc.old, tc.new, 1)
		if _, err := altStart(t.Context(), "artist"); !errors.Is(err, tc.want) {
			t.Fatal(tc.new, err)
		}
	}
}

func TestAltstreamPollingOnlyNewEvents(t *testing.T) {
	now := time.Now()
	polls := 0
	useFixtureClient(t, func(req *http.Request) (*http.Response, error) {
		switch req.URL.String() {
		case altBase + "v1/channels/artist":
			if polls >= 3 {
				return fixtureResponse(200, altTestChannel(now.Add(-time.Minute))), nil
			}
			return fixtureResponse(200, altTestChannel(now.Add(-time.Hour))), nil
		case altBase + "chat?channel=artist&limit=50":
			polls++
			rows := altTestRow("910", now.UnixMilli(), `"type":"clear"`)
			if polls > 1 {
				rows += "," + altTestRow("19", time.Now().UnixMilli(), `"type":"message","author":"viewer","text":"hello"`)
			}
			return fixtureResponse(200, "["+rows+"]"), nil
		}
		t.Fatal("poll tried to switch transports")
		return nil, nil
	})
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
	defer cancel()
	s, err := altStart(ctx, "artist")
	if err != nil || s.cursor != "910" {
		t.Fatal(err)
	}
	n := 0
	err = s.poll(ctx, func(e chat.Event) {
		n++
		if e.Text != "hello" || e.EventID != "19" {
			t.Error("stale message")
		}
	}, 5*time.Millisecond)
	if !errors.Is(err, chat.ErrEnded) || n != 1 || polls != 3 {
		t.Fatal("poll boundaries", n, polls, err)
	}
}

func TestAltstreamEventSource(t *testing.T) {
	for _, scenario := range []string{"events", "idle", "redirect", "refused", "rate", "html", "oversized", "duplicate", "offline", "cancel before response", "network loss"} {
		t.Run(scenario, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), 4*time.Second)
			defer cancel()
			start := time.Now().Add(-time.Hour)
			old := altTestRow("abc", start.UnixMilli(), `"type":"clear"`)
			var profiles atomic.Int32
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != "/api/chat/stream" || r.URL.Query().Get("channel") != "artist" || r.URL.Query().Get("lastId") != "abc" || r.Header.Get("Accept") != "text/event-stream" {
					t.Error("bad cursor or headers")
				}
				switch scenario {
				case "cancel before response":
					cancel()
					<-r.Context().Done()
					return
				case "redirect":
					http.Redirect(w, r, "https://example.invalid", 302)
					return
				case "refused":
					http.Error(w, "refused", 403)
					return
				case "rate":
					http.Error(w, "rate", 429)
					return
				case "html":
					w.Header().Set("Content-Type", "text/html")
					return
				}
				w.Header().Set("Content-Type", "text/event-stream; charset=utf-8")
				flush := w.(http.Flusher)
				switch scenario {
				case "idle":
					flush.Flush()
				case "oversized":
					_, _ = io.WriteString(w, "data: "+strings.Repeat("x", 512<<10)+"\n\n")
				case "duplicate":
					_, _ = io.WriteString(w, "data: [{\"type\":\"clear\",\"TYPE\":\"message\"}]\n\n")
				case "network loss":
					_, _ = io.WriteString(w, ": ping\n\n")
					return
				default:
					row := altTestRow("msg", time.Now().UnixMilli(), `"type":"message","author":"x","text":"hello"`)
					_, _ = fmt.Fprintf(w, ": ping\r\n\r\ndata: [%s,\r\ndata: %s,%s]\r\n\r\n", old, row, row)
				}
				flush.Flush()
				<-r.Context().Done()
			}))
			defer srv.Close()
			origin, _ := url.Parse(srv.URL)
			useFixtureClient(t, func(r *http.Request) (*http.Response, error) {
				if r.URL.Host != "altstream.online" || r.URL.Scheme != "https" || r.Header.Get("Authorization") != "" || r.Header.Get("Cookie") != "" || r.Method != "GET" {
					t.Error("redirect or credential disclosure")
					return nil, errors.New("blocked")
				}
				switch r.URL.Path {
				case "/api/v1/channels/artist":
					p := altTestChannel(start)
					if profiles.Add(1) > 1 && scenario == "offline" {
						p = strings.Replace(p, `"isLive":true`, `"isLive":false`, 1)
					}
					return fixtureResponse(200, p), nil
				case "/api/chat":
					return fixtureResponse(200, "["+old+"]"), nil
				case "/api/chat/stream":
					mapped := r.Clone(r.Context())
					mapped.URL.Scheme, mapped.URL.Host, mapped.Host = "http", origin.Host, origin.Host
					return http.DefaultTransport.RoundTrip(mapped)
				default:
					t.Error("unknown endpoint")
					return nil, errors.New("unexpected")
				}
			})
			s, err := altStart(ctx, "artist")
			if err != nil {
				t.Fatal(err)
			}
			ready, count := false, 0
			idle := 2 * time.Second
			if scenario == "idle" {
				idle = 120 * time.Millisecond
			}
			err = s.stream(ctx, func(e chat.Event) {
				if !ready || e.Text != "hello" || e.EventID != "msg" {
					t.Error("unexpected delivery")
				}
				count++
				cancel()
			}, func(state, detail string) { ready = state == "CONNECTED" }, 0, idle)
			var want error = chat.ErrAction
			switch scenario {
			case "events", "cancel before response":
				want = context.Canceled
			case "idle", "network loss":
				want = altNetwork
			case "offline":
				want = chat.ErrEnded
			}
			if !errors.Is(err, want) || ready != (scenario == "events" || scenario == "network loss") || count > 1 || (count == 1) != (scenario == "events") {
				t.Fatal("mismatch", err, ready, count)
			}
		})
	}
}

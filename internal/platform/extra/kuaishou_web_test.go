package extra

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/chat"
)

func ksGranted(t *testing.T) chat.Config {
	return chat.Config{Room: "alice", Mode: "web", DirectReadApproved: true, Secret: func(string) string {
		t.Fatal("must not read application secrets")
		return ""
	}}
}

func TestKuaishouApprovalRequired(t *testing.T) {
	useFixtureClient(t, func(*http.Request) (*http.Response, error) {
		t.Fatal("unapproved connection sent a request")
		return nil, nil
	})
	for _, c := range []chat.Config{
		{Room: "alice", Mode: "web"},
		{Room: "alice", Mode: "official", DirectReadApproved: true},
		{Room: "../path", Mode: "web", DirectReadApproved: true},
		{Room: "alice?sid=private", Mode: "web", DirectReadApproved: true},
	} {
		if err := KuaishouWeb(t.Context(), c, nil, nil); !errors.Is(err, chat.ErrAction) {
			t.Fatal(err)
		}
	}
}

func TestKuaishouStopOnDenial(t *testing.T) {
	for _, status := range []int{200, 302, 401, 403, 429, 503} {
		calls := 0
		useFixtureClient(t, func(req *http.Request) (*http.Response, error) {
			calls++
			switch calls {
			case 1:
				return fixtureResponse(200, ksHTML), nil
			case 2:
				r := fixtureResponse(status, `{"result":2,"error":"secret"}`)
				r.Header = http.Header{"Location": {"https://example.org/private"}}
				return r, nil
			default:
				t.Fatal("followed redirect or retried after refusal")
				return nil, nil
			}
		})
		err := KuaishouWeb(t.Context(), ksGranted(t), nil, func(string, string) { t.Fatal("reported success before receiving feed") })
		if !errors.Is(err, chat.ErrAction) || strings.Contains(err.Error(), "secret") || calls != 2 {
			t.Fatalf("status %d: %v", status, err)
		}
	}
}

func TestKuaishouReadOnlySession(t *testing.T) {
	var calls, delivered, connected, waits int
	useFixtureClient(t, func(req *http.Request) (*http.Response, error) {
		calls++
		if req.Method != "GET" || req.Body != nil || req.Header.Get("Cookie") != "" || req.Header.Get("Authorization") != "" {
			t.Fatal("unexpected credentials or method")
		}
		var url, body string
		switch calls {
		case 1, 3, 5:
			url, body = "https://live.kuaishou.com/u/alice", ksHTML
		case 2:
			url, body = ksEndpoint+"?liveStreamId=live-1", ksSample
		case 4, 6:
			url = ksEndpoint + "?cursor=last-1&liveStreamId=live-1"
			body = `{"result":1,"pullCycleSeconds":60,"liveStreamFeeds":[]}`
		case 7:
			url, body = "https://live.kuaishou.com/u/alice", strings.Replace(ksHTML, "live-1", "live-2", 1)
		default:
			t.Fatal("followed another broadcast")
		}
		if req.URL.String() != url {
			t.Fatalf("unexpected request %d", calls)
		}
		return fixtureResponse(200, body), nil
	})
	r := ksReader{client, 0, func(_ context.Context, d time.Duration) error {
		waits++
		if waits == 1 && d != 4*time.Second || waits > 1 && d != time.Minute {
			t.Fatalf("delay %s", d)
		}
		return nil
	}}
	err := r.run(t.Context(), ksGranted(t), func(e chat.Event) {
		delivered++
	}, func(state, _ string) {
		if state == "CONNECTED" {
			connected++
		}
	})
	if !errors.Is(err, chat.ErrAction) || delivered != 2 || connected != 1 || calls != 7 || waits != 3 {
		t.Fatalf("delivered %d, connections %d, calls %d, waits %d, err %v", delivered, connected, calls, waits, err)
	}
}

func TestKuaishouCancel(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	useFixtureClient(t, func(req *http.Request) (*http.Response, error) {
		if req.URL.Host == "live.kuaishou.com" {
			return fixtureResponse(200, ksHTML), nil
		}
		return fixtureResponse(200, ksSample), nil
	})
	n := 0
	err := KuaishouWeb(ctx, ksGranted(t), func(chat.Event) { n++; cancel() }, func(string, string) {})
	if n != 1 || !errors.Is(err, context.Canceled) || !errors.Is(ksWait(ctx, time.Hour), context.Canceled) {
		t.Fatal("read continued after cancellation")
	}
}

func FuzzKuaishouGuest(f *testing.F) {
	f.Add([]byte(ksHTML))
	f.Add([]byte(ksSample))
	f.Add([]byte(`{"result":1,"liveStreamFeeds":[]}`))
	f.Fuzz(func(t *testing.T, data []byte) {
		if id, ok := ksPage(data, "alice"); ok && !ksStreamID.MatchString(id) {
			t.Fatal("invalid live ID")
		}
		if p, ok := ksFeed(data, "alice", "live-1"); ok {
			if p.delay < 3*time.Second || p.delay > time.Hour || !ksCursor.MatchString(p.cursor) {
				t.Fatal("unsafe poll parameters")
			}
			for _, e := range p.events {
				if e.RoomID != "alice" || len(e.EventID) != 35 || e.Text == "" || e.Kind != "text" && e.Kind != "gift" {
					t.Fatal("invalid event")
				}
			}
		}
	})
}

package extra

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/chat"
)

func TestShowroomScopedLiveEvent(t *testing.T) {
	old := client
	defer func() { client = old }()
	client = &http.Client{Transport: fixtureTransport(func(r *http.Request) (*http.Response, error) {
		if strings.HasPrefix(r.URL.Host, "127.0.0.1:") {
			return http.DefaultTransport.RoundTrip(r)
		}
		if r.URL.RequestURI() == "/api/live/live_info?room_id=12" {
			return fixtureResponse(200, `{"room_id":12,"live_id":101,"premium_room_type":0,"age_verification_status":0}`), nil
		}
		if r.URL.RequestURI() != "/api/live/comment_log?room_id=12" {
			t.Errorf("unexpected path: %s", r.URL.Path)
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"comment_log":[]}`))}, nil
	})}
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ws, err := websocket.Accept(w, r, &websocket.AcceptOptions{OriginPatterns: []string{"www.showroom-live.com"}})
		if err != nil {
			t.Error(err)
			return
		}
		defer ws.CloseNow()
		for _, cmd := range []string{"SUB\tfixture:channel", "PING\tshowroom"} {
			if _, b, err := ws.Read(r.Context()); err != nil || string(b) != cmd {
				t.Error("command mismatch")
				return
			}
		}
		for _, msg := range []string{
			"ACK\tshowroom",
			"MSG\tfixture:channel\t" + `{"t":1,"cm":"past","u":4,"created_at":15}`,
			"MSG\tother\t" + `{"t":1,"cm":"foreign","u":4,"created_at":20}`,
			"MSG\tfixture:channel\t" + `{"t":1,"cm":"Hello","ac":"Name","cl":7,"u":4,"created_at":20}`,
			"MSG\tfixture:channel\t" + `{"t":2,"g":42,"gt":2,"n":3,"ac":"Name","cl":7,"u":4,"created_at":21}`} {
			if err := ws.Write(r.Context(), websocket.MessageText, []byte(msg)); err != nil {
				t.Error(err)
				return
			}
		}
		_, _, _ = ws.Read(r.Context())
	}))
	defer s.Close()
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	var events []chat.Event
	gifts := catalog{{42, 2}: {Name: "Star", Free: true, Points: 10}}
	err := showroomSession(ctx, "ws"+s.URL[4:], srStatus{ID: 12, LiveID: 101, Started: 18, Key: "fixture:channel"}, "alias", "", gifts, func(e chat.Event) {
		events = append(events, e)
		if len(events) == 2 {
			cancel()
		}
	}, func(state, _ string) {
		if state != "CONNECTED" {
			t.Error(state)
		}
	})
	if !errors.Is(err, context.Canceled) || len(events) != 2 {
		t.Fatal(err, events)
	}
	if events[0].Text != "Hello" || events[0].RoomID != "alias" || events[0].Badges != "Lv. 7" || events[1].Badges != "Lv. 7 · Free" || events[1].Text != "Star" || events[1].Kind != "gift" || events[1].SourceUnits != "× 3 · 10 pt / 1" || events[1].Amount != nil {
		t.Fatal(events)
	}
	if e, ok := srEvent([]byte(`{"t":2,"g":44,"gt":1,"n":4,"u":1,"created_at":20}`), "alias", gifts); !ok || e.Text != "Gift #44" {
		t.Fatal("no fallback", e)
	}
}

func TestShowroomRestrictsNodeAndPremiumRooms(t *testing.T) {
	old := client
	defer func() { client = old }()
	for _, host := range []string{"other.invalid", srHost} {
		client = &http.Client{Transport: fixtureTransport(func(r *http.Request) (*http.Response, error) {
			if r.URL.Host != "www.showroom-live.com" {
				t.Error("unexpected websocket")
			}
			msg := `{"room_id":2,"room_url_key":"alias","is_live":true,"started_at":42,"live_id":1,"broadcast_host":"` + host + `","broadcast_key":"foo:bar"}`
			if r.URL.Path == "/api/live/live_info" && host != srHost {
				msg = `{"room_id":2,"live_id":1,"premium_room_type":0,"age_verification_status":0}`
			} else if r.URL.Path == "/api/live/live_info" {
				msg = `{"room_id":2,"live_id":1,"premium_room_type":1,"age_verification_status":0}`
			}
			return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(msg))}, nil
		})}
		want := protocolError
		if host == srHost {
			want = errShowroomAccess
		}
		if err := ShowroomLive(t.Context(), chat.Config{Room: "alias"}, nil, nil); !errors.Is(err, want) || !errors.Is(err, chat.ErrAction) {
			t.Fatal("room restriction", host)
		}
	}
}

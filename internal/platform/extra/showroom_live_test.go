package extra

import (
	"context"
	"encoding/json"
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

func srEvent(body []byte, room string, gifts catalog) (chat.Event, bool) {
	var d srPacket
	if json.Unmarshal(body, &d) != nil {
		return chat.Event{}, false
	}
	return d.event(room, gifts)
}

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
	gifts := srListing{Normal: []srGift{{ID: 42, Type: 2, Name: "Star", Free: true, Points: 10}}}.catalog()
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

func TestShowroomGiftCatalogue(t *testing.T) {
	const origin = "https://static.showroom-live.com/image/gift/"
	list := srListing{
		Normal: []srGift{
			{ID: 123, Type: 1, Name: "Twinkle\n star", Image: origin + "123_s.png?v=23", Points: 5},
			{ID: 124, Type: 1, Name: "Paid", Points: 3}, {ID: 124, Type: 2, Name: "Free", Free: true},
			{ID: 125, Type: 2, Name: "Hidden", Hidden: true},
			{ID: 126, Type: 2, Name: "Other", Image: origin + "123_s.png"},
		},
		Enquete: []srGift{{ID: 10001, Type: 2, Name: "1", Free: true}},
	}
	gifts := list.catalog()
	for _, tt := range []struct {
		fields, want string
		art          bool
	}{
		{`"g":"123","gt":"1"`, "Twinkle star", true},
		{`"g":123`, "Twinkle star", true},
		{`"g":123,"gt":2`, "Gift #123", false},
		{`"g":124`, "Gift #124", false},
		{`"g":124,"gt":2`, "Free", false},
		{`"g":125,"gt":2`, "", false},
		{`"g":126,"gt":2`, "Other", false},
		{`"g":10001,"gt":2`, "", false},
		{`"g":10001`, "", false},
		{`"g":1.1`, "", false},
		{`"g":999999999999999999999999`, "", false},
	} {
		e, ok := srEvent([]byte(`{"t":"2","u":"1","n":"3","created_at":"25",`+tt.fields+`}`), "demo", gifts)
		if ok != (tt.want != "") || e.Text != tt.want || (e.Icons != nil) != tt.art || e.Amount != nil {
			t.Fatal(tt.fields, e, ok)
		}
		if tt.art {
			if e.SourceUnits != "× 3 · 5 pt / 1" || (*e.Icons)[0].File != "123_s.png" {
				t.Fatal("incorrect artwork or nominal value")
			}
			e.Protocol = "web"
			b := chat.NewBuffer()
			b.Publish(e)
			if len(b.RecentIcons("showroom", "demo", "web", 24)) != 1 || b.Snapshot("showroom")[0].Icons != nil {
				t.Fatal("gift availability or export")
			}
			e.Kind = "text"
			b.Clear("showroom")
			b.Publish(e)
			if len(b.RecentIcons("showroom", "demo", "web", 24)) != 0 {
				t.Fatal("text chose artwork")
			}
		}
	}
}

func TestShowroomBroadcastBoundary(t *testing.T) {
	const prefix = "MSG\tfixture:channel\t"
	for _, tt := range []struct {
		name             string
		frames           []string
		initial, refresh int
	}{
		{"finish as first frame", []string{prefix + `{"created_at":22,"t":101}`}, 0, 0},
		{"finish after join", []string{"ACK\tshowroom", "MSG\tother:channel\t" + `{"created_at":22,"t":101}`, prefix + `{"created_at":2,"t":101}`, prefix + `{"created_at":"23","t":"101"}`}, 1, 0},
		{"replacement before history", []string{prefix + `{"created_at":22,"t":104}`}, 0, 1},
		{"replacement after join", []string{"ACK\tshowroom", prefix + `{"created_at":22,"t":104}`}, 1, 1},
	} {
		t.Run(tt.name, func(t *testing.T) {
			old := client
			defer func() { client = old }()
			var histories, rechecks, accepted int
			client = &http.Client{Transport: fixtureTransport(func(r *http.Request) (*http.Response, error) {
				if strings.HasPrefix(r.URL.Host, "127.0.0.1:") {
					return http.DefaultTransport.RoundTrip(r)
				}
				switch r.URL.RequestURI() {
				case "/api/live/live_info?room_id=12":
					return fixtureResponse(200, `{"room_id":12,"live_id":101,"premium_room_type":0,"age_verification_status":0}`), nil
				case "/api/live/comment_log?room_id=12":
					histories++
					return fixtureResponse(200, `{"comment_log":[]}`), nil
				case "/api/room/status?room_url_key=demo":
					rechecks++
					return fixtureResponse(200, `{"room_id":12,"live_id":102,"started_at":22,"is_live":true}`), nil
				}
				t.Errorf("unexpected lookup %q", r.URL.Path)
				return fixtureResponse(404, ""), nil
			})}
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				ws, err := websocket.Accept(w, r, &websocket.AcceptOptions{OriginPatterns: []string{"www.showroom-live.com"}})
				if err != nil {
					t.Error(err)
					return
				}
				defer ws.CloseNow()
				for range 2 {
					if _, _, err := ws.Read(r.Context()); err != nil {
						return
					}
				}
				for _, v := range tt.frames {
					if err := ws.Write(r.Context(), websocket.MessageText, []byte(v)); err != nil {
						return
					}
				}
				_, _, _ = ws.Read(r.Context())
			}))
			defer server.Close()
			ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
			defer cancel()
			err := showroomSession(ctx, "ws"+server.URL[4:], srStatus{ID: 12, LiveID: 101, Started: 18, Alias: "demo", Key: "fixture:channel"}, "demo", "room_url_key=demo", nil, func(chat.Event) { t.Error("unexpected event after room change") }, func(state, _ string) {
				if state == "CONNECTED" {
					accepted++
				}
			})
			if !errors.Is(err, chat.ErrEnded) || histories != tt.initial || accepted != tt.initial || rechecks != tt.refresh {
				t.Fatal("unexpected boundary", err, histories, accepted, rechecks)
			}
		})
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

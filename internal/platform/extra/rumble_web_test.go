package extra

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/chat"
)

const rumbleInitial = `{"type":"init","data":{"config":{"message_length_max":200},"messages":[{"id":1,"time":"2024-01-01T00:00:01Z","user_id":5,"text":"history"}],"users":[{"id":5,"username":"author"}]}}`

func TestRumbleWebGate(t *testing.T) {
	n, status, body := 0, 200, ""
	useFixtureClient(t, func(r *http.Request) (*http.Response, error) {
		n++
		if r.Method != "GET" || r.URL.String() != "https://web7.rumble.com/chat/api/chat/36/stream" || r.Header.Get("Accept") != "text/event-stream" || r.Header.Get("Cookie") != "" || r.Header.Get("Authorization") != "" || r.Header.Get("Referer") != "" {
			t.Fatal("unexpected web origin, authorization or redirect")
		}
		resp := fixtureResponse(status, body)
		resp.Header = http.Header{"Content-Type": {"text/event-stream; charset=utf-8"}, "Location": {"https://example.invalid/"}}
		return resp, nil
	})
	approved := chat.Config{Room: "36", Mode: "web", DirectReadApproved: true}
	ready := 0
	var got []chat.Event
	connect := func(c chat.Config) error {
		return RumbleWeb(t.Context(), c, func(e chat.Event) {
			if ready != 1 {
				t.Fatal("early message")
			}
			got = append(got, e)
		}, func(s, detail string) {
			if s != "CONNECTED" || detail != "" {
				t.Fatal("state")
			}
			ready++
		})
	}
	for _, edit := range []func(*chat.Config){
		func(c *chat.Config) { c.DirectReadApproved = false },
		func(c *chat.Config) { c.Mode = "official" },
		func(c *chat.Config) { c.Room = "../36" },
		func(c *chat.Config) { c.ClientID = "36" },
		func(c *chat.Config) { c.Secret = func(string) string { t.Fatal("owner grant accessed"); return "" } },
	} {
		c := approved
		edit(&c)
		if !errors.Is(connect(c), chat.ErrAction) || n != 0 {
			t.Fatal("opened without proper consent")
		}
	}
	body = "test server error"
	for code, want := range map[int]error{204: chat.ErrEnded, 302: rumbleWebAccess, 403: rumbleWebAccess, 429: rumbleBusy, 503: rumbleWebClosed} {
		status = code
		before := n
		if err := connect(approved); !errors.Is(err, want) || strings.Contains(err.Error(), "server") || n != before+1 || ready != 0 {
			t.Fatal("unsafe response", code)
		}
	}
	status = 200
	body = ": alive\n\ndata: " + rumbleInitial + "\n\ndata: " + `{"type":"messages","data":{
data: "video_id":"36","users":[{"id":5,"username":"author","badges":["premium"]}],
data: "messages":[{"id":"11","time":"2024-01-01T00:00:02+0000","user_id":5,"text":"new"}]}}

data: {"type":"delete_messages","data":{"message_ids":[11]}}

`
	if err := connect(approved); !errors.Is(err, rumbleWebClosed) || ready != 1 || len(got) != 2 {
		t.Fatal(err, ready, len(got))
	}
	if got[0].Text != "new" || got[0].Kind != "text" || got[0].AuthorName != "author" || got[0].Badges != "premium" || len(got[0].EventID) != 32 || got[1].Clear != chat.ClearItem || got[1].RelatedID != got[0].EventID {
		t.Fatal("incoming or retracted message")
	}
}

func TestRumbleWebSelectedAuthorAndEvents(t *testing.T) {
	v := rumbleViewer{room: "36"}
	var got []chat.Event
	consume := func(data string) error { return v.frame([]byte(data), func(e chat.Event) { got = append(got, e) }) }
	for _, bad := range []string{
		`{"type":"messages","data":{}}`,
		`{"type":"init","data":{}}`,
		`{"type":"init","data":{"config":{"is_private":true}}}`,
		`{"type":"init","data":{"config":{},"video_id":37}}`,
	} {
		if !errors.Is(consume(bad), chat.ErrAction) || v.ready {
			t.Fatal("invalid init")
		}
	}
	if consume(rumbleInitial) != nil || !v.ready || len(got) != 0 {
		t.Fatal("initial snapshot")
	}
	for _, bad := range []string{
		rumbleInitial,
		`{"type":"messages","data":{"hidden":true,"Hidden":false}}`,
		`{"type":"messages","data":{"users":[{"id":2},{"id":"2"}]}}`,
		`{"type":"messages","data":{"video_id":37}}`,
		`{"type":"messages","data":{"subscribers_only":true}}`,
	} {
		if !errors.Is(consume(bad), chat.ErrAction) {
			t.Fatal("ambiguous response")
		}
	}
	var messages []string
	for i, body := range []string{
		`"channel_id":71,"text":"channel","rant":{"price_cents":130}`,
		`"channel_id":71,"gift_purchase_notification":{"total_gifts":7}`,
		`"channel_id":71,"raid_notification":{"viewer_count":3}`,
		`"channel_id":72,"text":"unknown owner"`,
		`"private":true,"text":"private"`,
		`"text":"invalid","rant":{"price_cents":0}`,
	} {
		messages = append(messages, fmt.Sprintf(`{"user_id":5,"time":"2024-01-01T00:00:03Z","id":%d,%s}`, i+10, body))
	}
	body := `{"type":"messages","data":{"users":[{"id":5,"username":"account-name"}],"channels":[{"id":71,"username":"public-channel"}],"messages":[` + strings.Join(messages, ",") + `]}}`
	if err := consume(body); err != nil || len(got) != 3 {
		t.Fatal(err, len(got))
	}
	exposed, _ := json.Marshal(got)
	if strings.Contains(string(exposed), "account-name") || got[0].AuthorName != "public-channel" || got[0].Kind != "super_chat" || got[0].Amount == nil || got[0].Amount.Decimal != "1.30" || got[1].Kind != "subscription" || got[1].SourceUnits != "× 7" || got[2].Kind != "raid" {
		t.Fatal("wrong channel, Rant or gift")
	}
	if consume(`{"type":"delete_non_rant_messages","data":{"message_ids":["11","x"]}}`) != nil || len(got) != 4 || got[3].RelatedID != got[1].EventID {
		t.Fatal("missing removal")
	}
}

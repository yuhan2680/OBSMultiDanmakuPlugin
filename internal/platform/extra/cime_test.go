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
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/chat"
)

func TestCiMePublicEvents(t *testing.T) {
	var got []chat.Event
	parse := func(v any) error {
		raw, err := json.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		return ciWebPacket("handle", raw, func(e chat.Event) { got = append(got, e) })
	}
	var msg map[string]any
	if err := json.Unmarshal([]byte(`{"Type":"MESSAGE","Id":"m-1","Content":"公共留言","SendTime":"2026-01-03T05:06:07.123Z","Attributes":{"sid":"private"},"Sender":{"UserId":"private-account","Attributes":{"user":"{\"ch\":{\"id\":\"4\",\"na\":\"example\"},\"bg\":[{\"na\":\"徽章\",\"ig\":\"https://example.invalid/x\"}]}"}}}`), &msg); err != nil {
		t.Fatal(err)
	}
	if err := parse(msg); err != nil {
		t.Fatal(err)
	}
	event := func(name, extra string) error {
		return parse(map[string]any{"Type": "EVENT", "Id": "event", "EventName": name, "Attributes": map[string]string{"extra": extra}})
	}
	for kind, extra := range [][2]string{
		{"DONATION_CHAT", `{"prof":{"ch":{"na":"private-name"}},"anon":true,"amt":90,"msg":"hi"}`},
		{"SUBSCRIPTION_MESSAGE", `{"msg":"hi","prof":{"ch":{"id":21,"na":"viewer"}},"sub":{"ti":2,"du":3}}`},
		{"SUBSCRIPTION_GIFT_MESSAGE", `{"cnt":2,"anon":true,"prof":{"ch":{"id":"44","na":"private-name"}}}`},
		{"DONATION_VIDEO", `{"amt":-1}`}, {"DONATION_CHAT", `{broken`}, {"unknown", `{}`},
	} {
		if err := event(extra[0], extra[1]); err != nil {
			t.Fatalf("%d: %v", kind, err)
		}
	}
	for _, field := range []string{"MessageId", "MessageID"} {
		if err := parse(map[string]any{"Type": "EVENT", "EventName": "aws:DELETE_MESSAGE", "Attributes": map[string]string{field: "m-1"}}); err != nil {
			t.Fatal(err)
		}
	}
	if err := event("LIVE_ENDED", ""); !errors.Is(err, chat.ErrEnded) {
		t.Fatal(err)
	}
	if len(got) != 6 || got[0].EventID != "m-1" || got[0].PublishedAt.IsZero() || got[0].Badges != "徽章" || got[0].AuthorName != "example" || got[0].AuthorID != "4" || got[1].Amount == nil || got[1].Amount.Decimal != "90" || got[1].Amount.Currency != "빔" || got[2].SourceUnits != "Tier 2 × 3 个月" || got[2].AuthorID != "21" || got[3].SourceUnits != "× 2" || got[3].AuthorID != "" || got[4].Kind != "deletion" || got[4].RelatedID != "m-1" || got[5].RelatedID != "m-1" {
		t.Fatalf("events %+v", got)
	}
	encoded, _ := json.Marshal(got)
	if strings.Contains(string(encoded), "private") || strings.Contains(string(encoded), "example.invalid") {
		t.Error("private data in guest event")
	}
}

func TestCiMeOfficialEvents(t *testing.T) {
	for _, tc := range []struct{ event, data, kind, author, text, amount, units string }{
		{"CHAT", `"senderChannelId":"18","profile":{"nickname":"player","badges":[{"name":"LV3"}]},"content":"Welcome :hi:","messageTime":"2025-01-01T00:00:00Z","emojis":{":hi:":"https://example.invalid/image"}`, "text", "player", "Welcome :hi:", "", ""},
		{"DONATION", `"donationType":"CHAT","donatorChannelId":null,"donatorNickname":"private","donatorBadges":[{"name":"private"}],"payAmount":"123","payAmountNumber":123,"donationText":"支持"`, "gift", "", "支持", "123 빔", ""},
		{"DONATION", `"donationType":"VIDEO","donatorChannelId":"33","donatorNickname":"test","payAmountNumber":44`, "gift", "test", "视频赞助", "44 빔", ""},
		{"DONATION", `"donationType":"CHEERING","payAmount":"80","cheeringItems":[{"cnt":3,"type":"CONCERT_1","imageUrl":"https://example.invalid/img"},{"cnt":1,"type":"CONCERT_4"}]`, "gift", "", "应援礼物", "80 빔", "CONCERT_1 × 3 · CONCERT_4 × 1"},
		{"SUBSCRIPTION", `"subscriberChannelId":"33","subscriberChannelName":"sub","month":2,"tierName":"fan","subscriptionText":"订阅"`, "subscription", "sub", "订阅", "", "fan × 2 个月"},
		{"SUBSCRIPTION", `"subscriberChannelName":"private","month":2,"tierNo":1`, "subscription", "", "订阅了频道", "", "Tier 1 × 2 个月"},
		{"GOODS_PURCHASE", `"senderChannelId":null,"profile":{"nickname":"private"},"content":"goods","representativeItemName":"sticker","itemCount":2,"currency":"KRW","totalAmount":4500`, "purchase", "", "goods", "4500 KRW", "sticker · 2 种"},
		{"DROPS", `"count":15,"rewardTitle":"gift"`, "reward", "", "gift", "", "15 人获奖"},
		{"DONATION", `"donationType":"CHAT","payAmountNumber":5,"payAmount":"4"`, "", "", "", "", ""},
		{"DONATION", `"donationType":"CHAT","payAmountNumber":-11`, "", "", "", "", ""},
		{"DONATION", `"donationType":"INVALID","payAmount":"100"`, "", "", "", "", ""},
		{"CHAT", `"content":""`, "", "", "", "", ""},
		{"UNKNOWN", `"content":"ignored"`, "", "", "", "", ""},
	} {
		raw := []byte(`{"event":"` + tc.event + `","data":{"channelId":"42",` + tc.data + `}}`)
		if _, ok := ciOfficialEvent("handle", "43", raw); ok {
			t.Fatal("wrong channel accepted")
		}
		e, ok := ciOfficialEvent("handle", "42", raw)
		if ok != (tc.kind != "") {
			t.Fatalf("wrong acceptance for %s %+v", tc.event, tc)
		}
		if !ok {
			continue
		}
		amount := ""
		if e.Amount != nil {
			amount = e.Amount.Decimal + " " + e.Amount.Currency
		}
		if e.Platform != "cime" || e.RoomID != "handle" || e.AuthorName != tc.author || e.Kind != tc.kind || e.Text != tc.text || amount != tc.amount || e.SourceUnits != tc.units {
			t.Fatalf("%+v: %+v %s", tc, e, amount)
		}
		if tc.event == "CHAT" && (e.Emotes != ":hi:" || e.Badges != "LV3" || e.PublishedAt.IsZero()) {
			t.Fatal(e)
		}
		encoded, _ := json.Marshal(e)
		if strings.Contains(string(encoded), "private") || strings.Contains(string(encoded), "example.invalid") {
			t.Fatal("leaked metadata")
		}
	}
}

func ciResponse(code int, raw string) *http.Response {
	return &http.Response{StatusCode: code, Body: io.NopCloser(strings.NewReader(raw))}
}

func TestCiMeGuestBoundaries(t *testing.T) {
	original := client
	defer func() { client = original }()
	cases := []struct {
		meta string
		err  error
	}{
		{`"isLive":false,"isHide":false,"isBanned":false`, chat.ErrWaiting},
		{`"isLive":true,"isHide":true,"isBanned":false`, protocolError},
		{`"isLive":true,"isHide":false,"isBanned":true`, protocolError},
		{`"isLive":true`, protocolError},
	}
	for _, tc := range cases {
		calls := 0
		client = &http.Client{Transport: fixtureTransport(func(r *http.Request) (*http.Response, error) {
			calls++
			if r.Method != "GET" || r.URL.String() != "https://ci.me/api/app/channels/fixture" {
				t.Fatal("unnecessary token request")
			}
			return ciResponse(200, `{"code":200,"data":{"slug":"fixture",`+tc.meta+`}}`), nil
		})}
		if err := CiMeWeb(t.Context(), chat.Config{Room: "fixture"}, nil, nil); !errors.Is(err, tc.err) || calls != 1 {
			t.Fatalf("calls %d err %v", calls, err)
		}
		if err := CiMeWeb(t.Context(), chat.Config{Room: "fixture/../other"}, nil, nil); !errors.Is(err, protocolError) || calls != 1 {
			t.Fatal("bad handle was requested")
		}
	}
}

func TestCiMeGuestSession(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Origin") != "https://ci.me" || r.Header.Get("Sec-WebSocket-Protocol") != "guest-session" || r.Header.Get("Authorization") != "" || r.URL.RawQuery != "" {
			t.Error("unexpected guest handshake")
		}
		ws, err := websocket.Accept(w, r, &websocket.AcceptOptions{OriginPatterns: []string{"ci.me"}})
		if err != nil {
			t.Error(err)
			return
		}
		defer ws.CloseNow()
		for _, packet := range []string{`{"Type":"MESSAGE","Content":"test","Id":"1"}`, `{"Type":"EVENT","EventName":"LIVE_ENDED"}`} {
			if err := ws.Write(r.Context(), websocket.MessageText, []byte(packet)); err != nil {
				t.Error(err)
				return
			}
		}
	}))
	defer srv.Close()
	endpoint, _ := url.Parse(srv.URL)
	original := client
	defer func() { client = original }()
	client = &http.Client{Transport: fixtureTransport(func(r *http.Request) (*http.Response, error) {
		if r.Header.Get("Cookie") != "" || r.Header.Get("Authorization") != "" {
			t.Error("credentials shared")
		}
		switch r.URL.String() {
		case "https://ci.me/api/app/channels/fixture":
			return ciResponse(200, `{"code":200,"data":{"slug":"fixture","isLive":true,"isHide":false,"isBanned":false}}`), nil
		case "https://ci.me/api/app/channels/fixture/chat-token":
			data, _ := io.ReadAll(r.Body)
			if r.Method != "POST" || string(data) != "{}" {
				t.Error("wrong token exchange")
			}
			return ciResponse(200, `{"code":200,"data":{"token":"guest-session"}}`), nil
		case "https://edge.ivschat.ap-northeast-2.amazonaws.com/":
			req := r.Clone(r.Context())
			req.URL.Scheme = "http"
			req.URL.Host = endpoint.Host
			req.Host = endpoint.Host
			return http.DefaultTransport.RoundTrip(req)
		default:
			t.Fatal("unexpected remote contact")
		}
		return nil, protocolError
	})}
	ctx, cancel := context.WithTimeout(t.Context(), 4*time.Second)
	defer cancel()
	var events []chat.Event
	connected := 0
	err := CiMeWeb(ctx, chat.Config{Room: "fixture"}, func(e chat.Event) { events = append(events, e) }, func(s, _ string) {
		if s == "CONNECTED" {
			connected++
		}
	})
	if !errors.Is(err, chat.ErrEnded) || connected != 1 || len(events) != 1 || events[0].Text != "test" {
		t.Fatal(err, connected, events)
	}
}

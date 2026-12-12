package extra

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/base64"
	"encoding/json"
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

const live17Profile = `{"status":2,"beginTime":1704067200,"liveStreamID":123,"userID":"owner","userInfo":{"roomID":"123","userID":"owner"}}`
const live17Grant = `{"provider":1,"token":"guest.synthetic"}`

func approved17() chat.Config { return chat.Config{Room: "123", Mode: "web", DirectReadApproved: true} }

func TestLive17WebScope(t *testing.T) {
	asked := 0
	meta, grant := live17Profile, live17Grant
	useFixtureClient(t, func(r *http.Request) (*http.Response, error) {
		asked++
		switch r.URL.String() {
		case api17Base + "lives/123":
			return fixtureResponse(200, meta), nil
		case api17Base + "messenger/auth":
			return fixtureResponse(200, grant), nil
		default:
			t.Fatal("connection without verified session")
		}
		return nil, nil
	})
	connect := func(c chat.Config) error {
		return Live17Web(t.Context(), c, func(chat.Event) { t.Error("event without consent") }, func(string, string) { t.Error("premature connection") })
	}
	for _, edit := range []func(*chat.Config){
		func(c *chat.Config) { c.Mode = "obs17" },
		func(c *chat.Config) { c.Room = "123/abc" },
		func(c *chat.Config) { c.Room = "00123" },
		func(c *chat.Config) { c.Room = "1234567890123" },
		func(c *chat.Config) { c.DirectReadApproved = false },
		func(c *chat.Config) { c.ClientID = "owner" },
		func(c *chat.Config) { c.Dock = chat.DockPorts{HTTP: 43333, Socket: 43334} },
		func(c *chat.Config) { c.Secret = func(string) string { t.Fatal("account accessed"); return "" } },
	} {
		c := approved17()
		edit(&c)
		if !errors.Is(connect(c), chat.ErrAction) || asked != 0 {
			t.Fatal("consent or ID check failed")
		}
	}
	for _, bad := range []string{
		`"isPrivate":true`, `"private":true,"Private":false`, `"isHidden":true`, `"isAdult":1`, `"isRestricted":"yes"`, `"premiumType":1`,
		`"premiumContent":{"premiumType":1}`, `"premiumContent":{"premiumType":2,"paymentInfo":{"paid":true}}`, `"premiumContent":{"premiumType":3}`,
		`"premiumContent":{"premiumType":0,"isLocked":true}`, `"premiumContent":{}`,
	} {
		meta = "{" + bad + "," + live17Profile[1:]
		before := asked
		if !errors.Is(connect(approved17()), chat.ErrAction) || asked != before+1 {
			t.Fatal("joined gated room", bad)
		}
	}
	for _, change := range [][2]string{
		{`"roomID":"123"`, `"roomID":"124"`}, {`"liveStreamID":123`, `"liveStreamID":124`}, {"owner", "changed"}, {"1704067200", "0"}, {`"status":2`, `"status":1`},
	} {
		meta = strings.Replace(live17Profile, change[0], change[1], 1)
		if !errors.Is(connect(approved17()), chat.ErrAction) {
			t.Fatal("unexpected session accepted")
		}
	}
	meta = strings.Replace(live17Profile, `"status":2`, `"status":0`, 1)
	if !errors.Is(connect(approved17()), chat.ErrEnded) {
		t.Fatal("offline")
	}
	meta = live17Profile
	for _, bad := range []string{
		`{"provider":2,"token":"guest.synthetic"}`, `{"provider":1,"token":""}`, `{"provider":1,"token":"bad&guest.synthetic"}`,
		`{"provider":1,"token":"first","Token":"guest.synthetic"}`, `{"provider":"1","token":"guest.synthetic"}`, `{"provider":1,"token":"` + strings.Repeat("x", 4097) + `"}`,
	} {
		grant = bad
		if err := connect(approved17()); !errors.Is(err, chat.ErrAction) || strings.Contains(err.Error(), "synthetic") {
			t.Fatal("invalid guest grant")
		}
	}
}

func pack17(t *testing.T, s string) string {
	t.Helper()
	var b bytes.Buffer
	z := gzip.NewWriter(&b)
	if _, err := z.Write([]byte(s)); err != nil {
		t.Fatal(err)
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	return base64.StdEncoding.EncodeToString(b.Bytes())
}

func TestLive17WebTransport(t *testing.T) {
	for _, scenario := range []string{"events", "cancel", "early", "redirect", "refusal", "closed", "renewal", "repeated renewal", "changed", "limited", "wrong-session"} {
		t.Run(scenario, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), 4*time.Second)
			defer cancel()
			packed := pack17(t, `{"type":3,"commentMsg":{"content":"hello","sendTime":1704067201000,"displayUser":{"displayName":"Viewer","level":42}}}`)
			end := pack17(t, `{"type":5}`)
			post := fmt.Sprintf(`{"action":15,"channel":"123","messages":[{"serial":"opaque-origin","id":"msg","data":%q}]}`, packed)
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				ws, err := websocket.Accept(w, r, &websocket.AcceptOptions{OriginPatterns: []string{"17.live"}})
				if err != nil {
					t.Error(err)
					return
				}
				defer ws.CloseNow()
				send := func(raw string) { _ = ws.Write(ctx, websocket.MessageText, []byte(raw)) }
				if scenario == "early" {
					send(post)
					return
				}
				if scenario == "closed" {
					_ = ws.Close(websocket.StatusPolicyViolation, "guest.synthetic")
					return
				}
				send(`{"action":4}`)
				_, b, err := ws.Read(ctx)
				if err != nil || string(b) != `{"action":10,"channel":"123"}` {
					t.Error("bad ATTACH")
					return
				}
				send(`{"action":0}`)
				send(`{"action":11,"channel":"123"}`)
				if scenario == "renewal" || scenario == "repeated renewal" {
					send(`{"action":17}`)
					_, b, err = ws.Read(ctx)
					if err != nil || string(b) != `{"action":17,"auth":{"accessToken":"renewed.synthetic"}}` {
						t.Error("bad renewal")
						return
					}
					if scenario == "repeated renewal" {
						send(`{"action":17}`)
						return
					}
					send(`{"action":4}`)
				}
				if scenario == "cancel" {
					_, _, _ = ws.Read(ctx)
					return
				}
				send(strings.Replace(post, `"123"`, `"456"`, 1))
				send(post)
				send(`{"action":15,"channel":"123","messages":[{"action":2,"serial":"opaque-origin"}]}`)
				send(fmt.Sprintf(`{"action":15,"channel":"123","messages":[{"id":"last","data":%q}]}`, end))
			}))
			defer server.Close()
			origin, _ := url.Parse(server.URL)
			lookups, grants := 0, 0
			useFixtureClient(t, func(r *http.Request) (*http.Response, error) {
				if r.Header.Get("Cookie") != "" || r.Header.Get("Authorization") != "" {
					t.Error("unexpected credential")
				}
				switch r.URL.String() {
				case api17Base + "lives/123":
					lookups++
					profile := live17Profile
					if lookups > 3 {
						switch scenario {
						case "changed":
							profile = strings.ReplaceAll(profile, "owner", "changed")
						case "limited":
							profile = `{"premiumType":2,` + profile[1:]
						case "wrong-session":
							profile = strings.Replace(profile, "1704067200", "1704067201", 1)
						}
					}
					return fixtureResponse(200, profile), nil
				case api17Base + "messenger/auth":
					grants++
					body, _ := io.ReadAll(r.Body)
					if r.Method != "POST" || string(body) != "{}" {
						t.Error("non-guest request")
					}
					if grants > 1 {
						return fixtureResponse(200, strings.Replace(live17Grant, "guest.", "renewed.", 1)), nil
					}
					return fixtureResponse(200, live17Grant), nil
				}
				q := r.URL.Query()
				if r.URL.Host != "17media.realtime.ably.net" || r.URL.Scheme != "https" || r.URL.Path != "/" || len(q) != 4 || q.Get("access_token") != "guest.synthetic" || q.Get("format") != "json" || q.Get("heartbeats") != "true" || q.Get("v") != "3" {
					t.Error("wrong transport or redirect")
					return nil, errors.New("wrong host")
				}
				switch scenario {
				case "redirect":
					resp := fixtureResponse(302, "guest.synthetic")
					resp.Header = http.Header{"Location": {"https://wrong.invalid/"}}
					return resp, nil
				case "refusal":
					return fixtureResponse(403, "guest.synthetic"), nil
				}
				mapped := r.Clone(r.Context())
				mapped.URL.Scheme, mapped.URL.Host, mapped.Host = "http", origin.Host, origin.Host
				return http.DefaultTransport.RoundTrip(mapped)
			})
			var events []chat.Event
			connected := 0
			period := time.Hour
			if scenario == "changed" || scenario == "limited" || scenario == "wrong-session" {
				period = 0
			}
			err := run17(ctx, approved17(), func(e chat.Event) {
				if connected != 1 {
					t.Fatal("event before join")
				}
				events = append(events, e)
			}, func(state, detail string) {
				if state != "CONNECTED" || detail != "" {
					t.Error("unexpected report")
				}
				connected++
				if scenario == "cancel" {
					cancel()
				}
			}, period)
			if err == nil || strings.Contains(err.Error(), "synthetic") || strings.Contains(err.Error(), "access_token") {
				t.Fatal("credential leak or missing close")
			}
			switch scenario {
			case "renewal", "events":
				if !errors.Is(err, chat.ErrEnded) || connected != 1 || len(events) != 2 || events[0].Badges != "Lv.42" || events[0].Text != "hello" || events[0].PublishedAt.Unix() != 1704067201 || len(events[0].EventID) != 32 || events[1].RelatedID != events[0].EventID || events[1].Clear != chat.ClearItem {
					t.Fatal(err, connected, len(events))
				}
				return
			case "changed", "wrong-session":
				if !errors.Is(err, chat.ErrEnded) {
					t.Fatal("wrong broadcast", err)
				}
			case "cancel":
				if !errors.Is(err, context.Canceled) {
					t.Fatal(err)
				}
			default:
				if !errors.Is(err, chat.ErrAction) {
					t.Fatal(err)
				}
			}
			if len(events) != 0 || grants > 2 {
				t.Fatal("unexpected events or grant loop")
			}
		})
	}
}

func TestLive17WebFrames(t *testing.T) {
	s := session17{"123", "owner", 1704067200}
	var got []chat.Event
	deliver := func(data string) error {
		raw := fmt.Sprintf(`{"channel":"123","id":"opaque","timestamp":1704067205000,"messages":[{"data":%q}]}`, data)
		var f frame17
		if json.Unmarshal([]byte(raw), &f) != nil {
			t.Fatal("test setup")
		}
		return s.deliver(f, func(e chat.Event) { got = append(got, e) })
	}
	for _, bad := range []string{
		"bad", base64.StdEncoding.EncodeToString([]byte("not compressed")), pack17(t, strings.Repeat(" ", (256<<10)+1)), pack17(t, `{"type":3,"type":13}`), pack17(t, `{"type":3,"roomID":999}`),
	} {
		if !errors.Is(deliver(bad), chat.ErrAction) {
			t.Fatal("invalid frame")
		}
	}
	for _, p := range []string{
		`{"type":3,"commentMsg":{"content":"hidden","isDirtyWord":true}}`, `{"type":3,"commentMsg":{"content":"hidden","displayUser":{"isDirtyUser":true}}}`,
		`{"type":3,"commentMsg":{"content":"stale","sendTime":1704067100000}}`, `{"type":13,"giftMsg":{"giftID":"g","private":true}}`,
		`{"type":18,"commentMsg":{"displayUser":{"displayName":"hidden","isInvisible":true}}}`,
		`{"type":3,"commentMsg":{"comment":{"text":"fallback"},"isAnonymous":true,"displayUser":{"displayName":"masked"}}}`,
		`{"type":32,"giftMsg":{"giftID":"lucky","point":350,"resultPoint":120}}`,
		`{"type":27,"subscriberEnterMsg":{"displayName":"member","level":23}}`,
		`{"type":64,"freshUserEnterMsg":{"user":{"displayName":"new"}}}`,
	} {
		if err := deliver(pack17(t, p)); err != nil {
			t.Fatal(err)
		}
	}
	if len(got) != 4 || got[0].AuthorName != "匿名" || got[0].Text != "fallback" || got[0].PublishedAt.Unix() != 1704067205 || got[1].SourceUnits != "350 point · 120 resultPoint" || got[1].Amount != nil || got[2].Badges != "Lv.23" || got[3].AuthorName != "new" {
		t.Fatal("visibility, point fields or grouping")
	}
}

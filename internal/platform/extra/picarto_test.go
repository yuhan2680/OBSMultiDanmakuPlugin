package extra

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/chat"
)

const picartoLiveProfile = `{"user_id":42,"name":"Artist","online":true,"adult":false,"private":false}`
const picartoTestToken = "test+bot/fixture=="

func picartoTestConfig() chat.Config {
	return chat.Config{Room: "artist", ClientID: "artist", Secret: func(k string) string {
		if k == "credential" {
			return picartoTestToken
		}
		return ""
	}}
}

func TestPicartoChannelBoundary(t *testing.T) {
	count := 0
	profile := picartoLiveProfile
	useFixtureClient(t, func(req *http.Request) (*http.Response, error) {
		count++
		if req.URL.String() != "https://api.picarto.tv/api/v1/channel/name/artist" || req.Header.Get("Authorization") != "" || req.Header.Get("Cookie") != "" {
			t.Fatal("unexpected access")
		}
		return fixtureResponse(200, profile), nil
	})
	connect := func(c chat.Config) error {
		return Picarto(t.Context(), c, func(chat.Event) { t.Error("event without grant") }, func(string, string) { t.Error("connected without grant") })
	}
	for _, bad := range []string{"", strings.Repeat("x", 2049), "a?b", "bad\nheader", "&channel=x", "name:password", "https://example.invalid/"} {
		c := picartoTestConfig()
		c.Secret = func(string) string { return bad }
		if !errors.Is(connect(c), chat.ErrAction) {
			t.Fatal("accepted invalid token")
		}
	}
	c := picartoTestConfig()
	c.ClientID = "unrelated"
	if !errors.Is(connect(c), chat.ErrAction) || count != 0 {
		t.Fatal("request made without a scoped bot token")
	}
	for _, tc := range []struct {
		from, to string
		want     error
	}{
		{`"private":false`, `"private":true`, chat.ErrAction},
		{`"adult":false`, `"adult":true`, chat.ErrAction},
		{`"online":true`, `"online":false`, chat.ErrEnded},
		{`"online":true`, `"online":null`, chat.ErrAction},
		{`"adult":false,`, "", chat.ErrAction},
		{`"private":false`, `"private":true,"Private":false`, chat.ErrAction},
		{`"user_id":42`, `"user_id":0`, chat.ErrAction},
		{"Artist", "Artiſt", chat.ErrAction},
		{"Artist", "Other", chat.ErrAction},
	} {
		profile = strings.Replace(picartoLiveProfile, tc.from, tc.to, 1)
		if err := connect(picartoTestConfig()); !errors.Is(err, tc.want) {
			t.Fatal(tc.to, err)
		}
	}
}

func TestPicartoBotTransport(t *testing.T) {
	for _, scenario := range []string{"cancel", "refused", "redirect", "error", "ambiguous", "close reason", "changed", "offline", "private"} {
		t.Run(scenario, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
			defer cancel()
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
				if req.URL.EscapedPath() != "/bot/username=Artist&password="+url.QueryEscape(picartoTestToken) || req.URL.RawQuery != "" || req.Header.Get("User-Agent") != "PTV-BOT-Artist" {
					t.Error("incorrect bot upgrade")
					return
				}
				ws, err := websocket.Accept(w, req, &websocket.AcceptOptions{OriginPatterns: []string{"picarto.tv"}})
				if err != nil {
					t.Error(err)
					return
				}
				defer ws.CloseNow()
				ack := `{"t":"authentication","success":true}`
				switch scenario {
				case "refused":
					ack = `{"t":"authentication","success":false,"reason":"` + picartoTestToken + `"}`
				case "ambiguous":
					ack = `{"t":"authentication","success":false,"Success":true}`
				}
				if err := ws.Write(ctx, websocket.MessageText, []byte(ack)); err != nil {
					t.Error(err)
					return
				}
				switch scenario {
				case "cancel":
					if err := ws.Write(ctx, websocket.MessageText, []byte(`{"t":"c","m":{"n":"viewer","m":"hello"}}`)); err != nil {
						t.Error(err)
					}
				case "close reason":
					_ = ws.Close(websocket.StatusPolicyViolation, picartoTestToken)
					return
				}
				if _, _, err := ws.Read(ctx); err == nil {
					t.Error("a read-only bot wrote data")
				}
			}))
			defer srv.Close()
			origin, _ := url.Parse(srv.URL)
			lookups := 0
			useFixtureClient(t, func(req *http.Request) (*http.Response, error) {
				if req.Header.Get("Authorization") != "" || req.Header.Get("Cookie") != "" {
					t.Error("credentials outside WSS path")
				}
				if req.URL.String() == "https://api.picarto.tv/api/v1/channel/name/artist" {
					lookups++
					profile := picartoLiveProfile
					if lookups > 1 {
						switch scenario {
						case "changed":
							profile = strings.Replace(profile, "42", "43", 1)
						case "offline":
							profile = strings.Replace(profile, `"online":true`, `"online":false`, 1)
						case "private":
							profile = strings.Replace(profile, `"private":false`, `"private":true`, 1)
						}
					}
					return fixtureResponse(200, profile), nil
				}
				if req.URL.Scheme != "https" || req.URL.Host != "chat.picarto.tv" {
					t.Error("followed a redirect or wrong host")
					return nil, errors.New("blocked")
				}
				switch scenario {
				case "redirect":
					resp := fixtureResponse(307, picartoTestToken)
					resp.Header = http.Header{"Location": []string{"https://untrusted.invalid/"}}
					return resp, nil
				case "error":
					return nil, errors.New(picartoTestToken)
				}
				mapped := req.Clone(req.Context())
				mapped.URL.Scheme, mapped.URL.Host, mapped.Host = "http", origin.Host, origin.Host
				return http.DefaultTransport.RoundTrip(mapped)
			})
			ready, count := false, 0
			emit := func(e chat.Event) {
				count++
				if !ready || e.Text != "hello" || e.RoomID != "artist" {
					t.Error("unverified event")
				}
				cancel()
			}
			var err error
			want := error(picartoAccess)
			switch scenario {
			case "changed", "offline", "private":
				info, e := picartoCheck(ctx, "artist")
				if e != nil {
					t.Fatal(e)
				}
				ws, e := picartoOpen(ctx, info.Name, picartoTestToken)
				if e != nil {
					t.Fatal(e)
				}
				defer ws.CloseNow()
				err = picartoRead(ctx, ws, "artist", info.ID.String(), emit, 10*time.Millisecond)
				if scenario == "offline" {
					want = chat.ErrEnded
				}
				if lookups != 2 {
					t.Fatal("missing channel recheck")
				}
			default:
				err = Picarto(ctx, picartoTestConfig(), emit, func(state, detail string) { ready = state == "CONNECTED" && detail == "" })
				if scenario == "cancel" {
					want = context.Canceled
				}
				if scenario == "close reason" || scenario == "error" {
					want = picartoDisconnected
				}
			}
			if err == nil || strings.Contains(err.Error(), picartoTestToken) || !errors.Is(err, want) {
				t.Fatal("leaked grant or returned wrong error category")
			}
			if ready != (scenario == "cancel" || scenario == "close reason") || count != 0 && scenario != "cancel" || count != 1 && scenario == "cancel" {
				t.Fatal("invalid readiness or delivery")
			}
		})
	}
}

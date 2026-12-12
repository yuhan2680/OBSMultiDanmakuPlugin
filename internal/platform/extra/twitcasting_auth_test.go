package extra

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/chat"
)

func TestTwitCastingGrantAndSignedIngest(t *testing.T) {
	const redirect = "http://127.0.0.1:17864/oauth/twitcasting"
	const server = "rtmp://rtmp02.twitcasting.tv/publish_tool/c:example?user=c%3Aexample&key=test%2Bsignature%3D&client_type=public_api"
	const identity = `{"app":{"client_id":"test-app"},"user":{"id":"u123","screen_id":"c:example"}}`
	const tokenData = `{"access_token":"test-bearer","token_type":"bearer","expires_in":7200}`
	validURL := func(s string) string { return `{"enabled":true,"url":"` + s + `","stream_key":"opaque-name"}` }
	for _, variant := range []string{
		"valid", "cancel", "bad-state", "wrong owner", "wrong app", "switched", "invalid lifetime", "denied",
		"not enabled", "foreign server", "wrong user", "ambiguous user", "empty user", "malformed query",
		"token expired", "denied ingest", "cancelled context", "revoked",
	} {
		t.Run(variant, func(t *testing.T) {
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			callbacks := make(chan chat.Callback, 1)
			launch := func(link string) error {
				u, err := url.Parse(link)
				if err != nil || u.Scheme != "https" || u.Host != "apiv2.twitcasting.tv" || u.Path != "/oauth2/authorize" || strings.Contains(link, "test-secret") || u.Query().Get("client_id") != "test-app" || u.Query().Get("response_type") != "code" || len(u.Query().Get("state")) < 24 {
					t.Fatal("authorization URL")
				}
				c := chat.Callback{Code: "test-code", State: u.Query().Get("state")}
				switch variant {
				case "bad-state":
					c.State += "stale"
				case "cancel":
					c.Code = ""
				case "cancelled context":
					cancel()
					return nil
				}
				callbacks <- c
				return nil
			}
			var calls, verifications, ingests int
			h := &http.Client{Transport: fixtureTransport(func(q *http.Request) (*http.Response, error) {
				calls++
				if q.URL.Host != "apiv2.twitcasting.tv" || q.URL.RawQuery != "" {
					t.Error("unexpected endpoint or query")
				}
				status, body := 200, ""
				if q.URL.Path == "/oauth2/access_token" {
					if q.Method != "POST" || q.ParseForm() != nil || q.Form.Get("redirect_uri") != redirect || q.Form.Get("client_secret") != "test-secret" || q.Form.Get("code") != "test-code" || q.Form.Get("client_id") != "test-app" || q.Form.Get("grant_type") != "authorization_code" {
						t.Fatal("token exchange")
					}
					body = tokenData
					if variant == "invalid lifetime" {
						body = strings.Replace(body, "7200", "0", 1)
					}
					if variant == "denied" {
						status = 401
						body = "test-secret"
					}
				} else {
					if q.Method != "GET" || q.Header.Get("Authorization") != "Bearer test-bearer" || q.Header.Get("X-Api-Version") != "2.0" {
						t.Fatal("bearer API call")
					}
					switch q.URL.Path {
					case "/verify_credentials":
						verifications++
						body = identity
						if variant == "wrong owner" {
							body = strings.Replace(body, "c:example", "other", 1)
						}
						if variant == "wrong app" {
							body = strings.Replace(body, "test-app", "other", 1)
						}
						if variant == "switched" && verifications > 1 {
							body = strings.Replace(body, "u123", "u456", 1)
						}
					case "/rtmp_url":
						ingests++
						body = validURL(server)
						switch variant {
						case "not enabled":
							body = `{"enabled":false}`
						case "foreign server":
							body = validURL(strings.Replace(server, ".twitcasting.tv/", ".twitcasting.tv.invalid/", 1))
						case "wrong user":
							body = validURL(strings.Replace(server, "user=c%3Aexample", "user=another", 1))
						case "ambiguous user":
							body = validURL(server + "&user=another")
						case "empty user":
							body = validURL(strings.Replace(server, "user=c%3Aexample", "user=", 1))
						case "malformed query":
							body = validURL(server + "&user=%xx")
						case "denied ingest":
							status = 403
							body = "test-bearer"
						case "revoked":
							status = 401
							body = "test-bearer"
						}
					default:
						t.Error("unrecognized API path")
					}
				}
				return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(body))}, nil
			})}
			g, err := authorizeTC(ctx, h, "test-app", "test-secret", "c:example", redirect, launch, callbacks)
			if err != nil {
				if !(errors.Is(err, chat.ErrAction) || errors.Is(err, context.Canceled)) || strings.Contains(err.Error(), "test-") {
					t.Fatal("grant failure leaked data or was not actionable")
				}
				switch variant {
				case "cancel", "bad-state", "cancelled context":
					if calls != 0 {
						t.Fatal("exchanged a denied code")
					}
				case "wrong app", "wrong owner", "denied", "invalid lifetime":
				default:
					t.Fatal(err)
				}
				return
			}
			raw, _ := json.Marshal(g)
			if string(raw) != "{}" || time.Until(g.ExpiresAt()) <= 0 {
				t.Fatal("grant exported information")
			}
			if variant == "token expired" {
				g.expires = time.Now().Add(-time.Second)
			}
			u, key, err := g.Ingest(ctx)
			if errors.Is(err, chat.ErrCreatorInvalid) != (variant == "token expired" || variant == "revoked") {
				t.Fatal("incorrect authorization status")
			}
			if variant == "valid" {
				if err != nil || u != server || key != "opaque-name" || verifications != 2 || ingests != 1 {
					t.Fatal("signed destination changed")
				}
			} else if !errors.Is(err, chat.ErrAction) || strings.Contains(err.Error(), "test-") || u != "" || key != "" {
				t.Fatal("unconfirmed or foreign target accepted")
			}
			if (variant == "switched" || variant == "token expired") && ingests != 0 {
				t.Fatal("ingest requested without valid identity")
			}
		})
	}
}

func TestTwitCastingGiftCursorAndOwner(t *testing.T) {
	reply := `{"movie":{"id":"42","user_id":"foreign","is_live":true}}`
	path := "/users/c:example/current_live"
	h := &http.Client{Transport: fixtureTransport(func(q *http.Request) (*http.Response, error) {
		if q.Header.Get("Authorization") != "Bearer verified" || q.URL.RequestURI() != path {
			t.Error("gift scope or cursor")
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(reply))}, nil
	})}
	g := &TwitGrant{client: h, room: "c:example", app: "app", owner: "u123", token: "verified", expires: time.Now().Add(time.Hour)}
	r := g.reader()
	if !errors.Is(r.status(t.Context()), chat.ErrAction) || r.movie != "" {
		t.Fatal("foreign movie")
	}
	reply = strings.ReplaceAll(reply, "foreign", "u123")
	if err := r.status(t.Context()); err != nil {
		t.Fatal(err)
	}
	path = "/gifts"
	reply = `{"slice_id":9007199254740992,"gifts":[{"id":9007199254740993,"item_name":"花火","item_mp":10,"message":"🎉","user_screen_id":"screen","user_name":"Guest"},{"id":"2124","item_id":"tea","item_mp":0,"user_screen_name":"tea-fan"}]}`
	var events []chat.Event
	collect := func(e chat.Event) { events = append(events, e) }
	if err := r.gifts(t.Context(), collect); err != nil || len(events) != 2 {
		t.Fatal(err, len(events))
	}
	large := events[1]
	if events[0].SourceUnits != "0 MP" || events[0].AuthorName != "tea-fan" || large.EventID != "42/gift/9007199254740993" || large.Kind != "gift" || large.Text != "花火 · 🎉" || large.SourceUnits != "10 MP" || large.AuthorID != "screen" || large.AuthorName != "Guest" || large.RoomID != g.room {
		t.Fatal("gift metadata")
	}
	path = "/gifts?slice_id=9007199254740992"
	if err := r.gifts(t.Context(), collect); err != nil || len(events) != 2 {
		t.Fatal("duplicate gifts")
	}
	reply = `{"slice_id":100,"gifts":[]}`
	if err := r.gifts(t.Context(), collect); err != nil || r.giftCursor != "9007199254740992" {
		t.Fatal("cursor moved backwards")
	}
	reply = `{"slice_id":-2,"gifts":[]}`
	if !errors.Is(r.gifts(t.Context(), collect), chat.ErrAction) {
		t.Fatal("bad cursor")
	}
}

package extra

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/chat"
)

// Local format fixture, not a signed or usable platform credential.
func fixturePicartoGuest(claims string) string {
	f := base64.RawURLEncoding.EncodeToString
	return f([]byte(`{"alg":"HS256"}`)) + "." + f([]byte(claims)) + "." + f(make([]byte, 32))
}

func TestPicartoGuestScope(t *testing.T) {
	channel := picartoChannel{ID: "42", Name: "Artist"}
	ok := fixturePicartoGuest(`{"userId":0,"channelId":42,"channelName":"artist"}`)
	if !guestPicartoKey(ok, channel) {
		t.Fatal("expected anonymous viewer")
	}
	for _, s := range []string{
		ok + "/other", ok + "?key=x", ok[:len(ok)-1], "not.a.grant", ok + "\r\n", strings.Repeat("a", 4097),
		fixturePicartoGuest(`{"userId":3}`), fixturePicartoGuest(`{"userId":0,"channelId":44}`),
		fixturePicartoGuest(`{"userId":0,"channelName":"other"}`), fixturePicartoGuest(`{"userId":0,"exp":1000}`),
		fixturePicartoGuest(`{"userId":0,"userId":12}`), fixturePicartoGuest(`{"userId":0,"UserId":0}`), fixturePicartoGuest(`{}`),
	} {
		if guestPicartoKey(s, channel) {
			t.Error("invalid or unrelated key")
		}
	}
	useFixtureClient(t, func(*http.Request) (*http.Response, error) { t.Fatal("request before consent"); return nil, nil })
	for _, cfg := range []chat.Config{
		{Mode: "web", Room: "artist"}, {Mode: "official", Room: "artist", DirectReadApproved: true},
		{Mode: "web", Room: "artist/page", DirectReadApproved: true},
		{Mode: "web", Room: "artist", DirectReadApproved: true, ClientID: "artist"},
		{Mode: "web", Room: "artist", DirectReadApproved: true, Secret: func(string) string { t.Fatal("accessed bot grant"); return "" }},
	} {
		if !errors.Is(PicartoWeb(t.Context(), cfg, nil, nil), chat.ErrAction) {
			t.Fatal("unexpected config")
		}
	}
}

func TestPicartoGuestEvents(t *testing.T) {
	var events []chat.Event
	decode := func(raw string) error {
		return decodePicartoFrame("artist", "42", []byte(raw), 1000, func(e chat.Event) { events = append(events, e) })
	}
	for _, frame := range []string{
		`{"t":"c","m":[{"c":"42","u":"17","n":"Viewer","rn":"Artist","m":"hello","id":"abc","d":1234},
             {"c":"42","n":"Viewer","m":"history","d":999},{"c":"42","n":"Viewer","m":"no timestamp"},
             {"c":"43","n":"Viewer","m":"elsewhere","d":1234},{"n":"Viewer","m":"unbound","d":1234},
             {"c":"42","n":"Viewer","m":"private","whisper":true,"d":1234},{"c":"42","n":"Viewer","m":"previous","history":true,"d":1234}]}`,
		`{"t":"ct","c":"42","d":1234,"m":{"n":"hidden","anonymous":true,"x":99,"id":32}}`,
		`{"t":"ns","c":"42","m":[{"n":"artist","sn":"Sender","sg":1,"md":3,"d":1234}]}`,
		`{"t":"rm","c":"42","m":{"id":"abc"}}`,
		`{"t":"cm","c":"42","m":{"u":17}}`,
		`{"t":"ur","m":[{"u":"17","n":"hidden"}]}`,
		`{"t":"c","c":"42","d":1234,"p":1,"m":[{"n":"hidden","m":"history"}]}`,
		`{"t":"c","c":"42","d":1234,"m":{"t":"rm","id":"abc"}}`,
		`{"t":"rm","m":{"id":"abc"}}`,
		`{"t":"rm","c":"43","m":{"id":"abc"}}`,
	} {
		if err := decode(frame); err != nil {
			t.Fatal(err)
		}
	}
	if len(events) != 5 || events[0].Text != "hello" || events[0].EventID == "" || events[0].EventID == "abc" || events[1].SourceUnits != "99 Chips" || events[1].AuthorName != "" || events[2].Kind != "subscription" || events[2].SourceUnits != "3 个月" || events[3].RelatedID != events[0].EventID || events[4].AuthorID != events[0].AuthorID || events[4].Clear != chat.ClearUserComments {
		t.Fatalf("viewer events: %+v", events)
	}
	for _, frame := range []string{
		`{"type":"stream","m":{"id":42,"name":"other"}}`,
		`{"type":"stream","messages":{"id":41,"name":"Artist"}}`,
		`{"type":"stream","m":{"id":42,"private":true}}`,
		`{"type":"stream","m":{"id":42,"adult":true}}`,
		`{"t":"error","m":"private reason"}`,
	} {
		if !errors.Is(decode(frame), chat.ErrAction) {
			t.Fatal("continued after channel refusal", frame)
		}
	}
	if !errors.Is(decode(`{"type":"stream","messages":{"id":42,"online":false}}`), chat.ErrEnded) {
		t.Fatal("missed end of session")
	}
}

func TestPicartoGuestTransport(t *testing.T) {
	for _, test := range []string{"comment", "age", "private", "unlisted", "offline", "denied", "ambiguous", "login", "rejected", "redirect", "socket error", "ended", "swap", "changed", "lost"} {
		t.Run(test, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), 4*time.Second)
			defer cancel()
			key := fixturePicartoGuest(`{"userId":0,"channelId":42}`)
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != "/chat/token="+key || r.URL.RawQuery != "" || strings.Contains(r.Header.Get("User-Agent"), "PTV-BOT") {
					t.Error("unexpected viewer handshake")
					return
				}
				ws, err := websocket.Accept(w, r, &websocket.AcceptOptions{OriginPatterns: []string{"picarto.tv"}})
				if err != nil {
					t.Error("accept")
					return
				}
				defer ws.CloseNow()
				first := `{"type":"stream","m":{"id":42,"name":"Artist","online":true}}`
				switch test {
				case "comment":
					first = fmt.Sprintf(`{"t":"c","m":[{"id":"first","c":42,"d":%d,"n":"Viewer","m":"live"}]}`, time.Now().UnixMilli())
				case "rejected":
					first = `{"success":false,"reason":"private reason"}`
				case "ended":
					first = `{"type":"stream","m":{"id":42,"online":false}}`
				case "swap":
					first = `{"type":"stream","m":{"id":43}}`
				}
				if err := ws.Write(ctx, websocket.MessageText, []byte(first)); err != nil {
					t.Error("first frame")
					return
				}
				if test == "lost" {
					_ = ws.Close(websocket.StatusPolicyViolation, "private reason")
					return
				}
				if _, _, err := ws.Read(ctx); err == nil {
					t.Error("viewer sent chat data")
				}
			}))
			defer srv.Close()
			origin, _ := url.Parse(srv.URL)
			profiles, grants, connections := 0, 0, 0
			useFixtureClient(t, func(r *http.Request) (*http.Response, error) {
				if r.Header.Get("Authorization") != "" || r.Header.Get("Cookie") != "" || r.URL.Scheme != "https" {
					t.Error("unwanted credentials or scheme")
				}
				switch r.URL.Host {
				case "api.picarto.tv":
					profiles++
					if r.URL.Path != "/api/v1/channel/name/artist" || r.Method != "GET" {
						t.Error("wrong channel")
					}
					profile := strings.TrimSuffix(picartoLiveProfile, "}") + `,"last_live":"s1"}`
					switch test {
					case "age":
						profile = strings.Replace(profile, `"adult":false`, `"adult":true`, 1)
					case "private":
						profile = strings.Replace(profile, `"private":false`, `"private":true`, 1)
					case "unlisted":
						profile = strings.Replace(profile, `"private":false`, `"private":null`, 1)
					case "offline":
						profile = strings.Replace(profile, `"online":true`, `"online":false`, 1)
					case "changed":
						if profiles > 1 {
							profile = strings.Replace(profile, "s1", "s2", 1)
						}
					}
					return fixtureResponse(200, profile), nil
				case "ptvintern.picarto.tv":
					grants++
					var payload struct {
						Query     string
						Variables map[string]string
					}
					if r.Method != "POST" || r.URL.Path != "/ptvapi" || r.URL.RawQuery != "" || json.NewDecoder(r.Body).Decode(&payload) != nil || !strings.Contains(payload.Query, "generateJwtToken(channel_name: $room)") || len(payload.Variables) != 1 || payload.Variables["room"] != "Artist" || strings.Contains(payload.Query, "user_id") {
						t.Error("unexpected grant request")
					}
					switch test {
					case "denied":
						return fixtureResponse(403, key), nil
					case "ambiguous":
						return fixtureResponse(200, `{"errors":[{"message":"private reason"}],"data":{"generateJwtToken":{"key":"`+key+`"}}}`), nil
					case "login":
						return fixtureResponse(200, `{"data":{"generateJwtToken":{"key":"`+fixturePicartoGuest(`{"userId":1}`)+`"}}}`), nil
					}
					return fixtureResponse(200, `{"data":{"generateJwtToken":{"key":"`+key+`"}}}`), nil
				case "chat.picarto.tv":
					connections++
					if test == "redirect" {
						resp := fixtureResponse(307, key)
						resp.Header = http.Header{"Location": []string{"https://untrusted.invalid/"}}
						return resp, nil
					}
					if test == "socket error" {
						return nil, errors.New("private reason " + key)
					}
					mapped := r.Clone(r.Context())
					mapped.URL.Scheme, mapped.URL.Host, mapped.Host = "http", origin.Host, origin.Host
					return http.DefaultTransport.RoundTrip(mapped)
				default:
					t.Error("unexpected host")
					return nil, errors.New("blocked")
				}
			})
			seen, ready := 0, 0
			cfg := chat.Config{Mode: "web", DirectReadApproved: true, Room: "artist"}
			err := runPicartoViewer(ctx, cfg, func(e chat.Event) {
				if ready != 1 || e.Text != "live" || e.RoomID != "artist" {
					t.Error("unexpected viewer event")
				}
				seen++
				cancel()
			}, func(state, detail string) {
				if state != "CONNECTED" || detail != "" {
					t.Error("viewer status")
				}
				ready++
			}, 25*time.Millisecond)
			if err == nil || strings.Contains(err.Error(), "private reason") || strings.Contains(err.Error(), key) {
				t.Fatal("private failure reason or unexpected success")
			}
			wantErr, wantGrant, wantWS, wantProfile, wantReady, wantSeen := chat.ErrAction, 1, 1, 1, 0, 0
			switch test {
			case "comment":
				wantErr, wantReady, wantSeen = context.Canceled, 1, 1
			case "age", "private", "unlisted":
				wantGrant, wantWS = 0, 0
			case "offline":
				wantErr, wantGrant, wantWS = chat.ErrEnded, 0, 0
			case "ended":
				wantErr = chat.ErrEnded
			case "login", "denied", "ambiguous":
				wantWS = 0
			case "changed":
				wantProfile, wantReady = 2, 1
			case "lost":
				wantReady = 1
			}
			if !errors.Is(err, wantErr) || grants != wantGrant || connections != wantWS || profiles != wantProfile || ready != wantReady || seen != wantSeen {
				t.Fatalf("unexpected guest session: %v g%d w%d p%d r%d s%d", err, grants, connections, profiles, ready, seen)
			}
		})
	}
}

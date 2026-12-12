package bilibili

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/chat"
)

const fixtureImages = `"wbi_img":{"img_url":"https://fixture.invalid/00112233445566778899aabbccddeeff.png","sub_url":"https://fixture.invalid/ffeeddccbbaa99887766554433221100.png"}`

func TestAuthorizedRoomDiscoverySignature(t *testing.T) {
	var nav navigation
	if err := json.Unmarshal([]byte("{"+fixtureImages+"}"), &nav); err != nil {
		t.Fatal(err)
	}
	query, err := nav.discovery(99, time.Unix(1700000000, 0))
	if err != nil || query != "/xlive/web-room/v1/index/getDanmuInfo?id=99&type=0&wts=1700000000&w_rid=5a7b697fe83e6c28b6f8ccb8a62b3c4f" {
		t.Fatal(query, err)
	}
	nav.Images.Sub = "missing"
	if _, err = nav.discovery(99, time.Now()); !errors.Is(err, chat.ErrAction) {
		t.Fatal("missing signing material should stop discovery")
	}
}

func TestPublicRoomWSS(t *testing.T) {
	for _, manual := range []bool{false, true} {
		t.Run(fmt.Sprint("manual=", manual), func(t *testing.T) {
			var apiCalls atomic.Int32
			srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Header.Get("Cookie") != "" || r.Header.Get("Authorization") != "" {
					t.Error("guest read sent credentials")
				}
				switch r.URL.Path {
				case "/room/v1/Room/room_init":
					apiCalls.Add(1)
					if r.URL.Query().Get("id") != "1" {
						t.Error("wrong short room")
					}
					fmt.Fprint(w, `{"code":0,"data":{"room_id":99,"live_status":1}}`)
				case "/x/web-interface/nav":
					fmt.Fprint(w, `{"code":-101,"data":{"isLogin":false,`+fixtureImages+`}}`)
				case "/xlive/web-room/v1/index/getDanmuInfo":
					if len(r.URL.Query().Get("w_rid")) != 32 || r.URL.Query().Get("wts") == "" {
						t.Error("unsigned discovery")
					}
					apiCalls.Add(1)
					if r.URL.Query().Get("id") != "99" {
						t.Error("short room not resolved")
					}
					fmt.Fprint(w, `{"code":0,"data":{"token":"room-ticket","host_list":[{"host":"comet.chat.bilibili.com","wss_port":443}]}}`)
				case "/sub":
					ws, err := websocket.Accept(w, r, nil)
					if err != nil {
						return
					}
					defer ws.CloseNow()
					ctx, done := context.WithTimeout(r.Context(), 2*time.Second)
					defer done()
					_, frame, err := ws.Read(ctx)
					if err != nil {
						return
					}
					if err = decodeFrame(frame, func(op uint32, raw []byte) error {
						var auth struct {
							Key      string
							RoomID   int64
							UID      int
							Platform string
						}
						if json.Unmarshal(raw, &auth) != nil || op != opAuth || auth.Key != "room-ticket" || auth.RoomID != 99 || auth.UID != 0 || auth.Platform != "web" {
							t.Error("bad auth envelope")
						}
						return nil
					}); err != nil {
						t.Error(err)
					}
					_ = ws.Write(ctx, websocket.MessageBinary, packet(opAuthReply, []byte(`{"code":0}`)))
					_, _, _ = ws.Read(ctx)
					_ = ws.Write(ctx, websocket.MessageBinary, append(packet(opEvent, []byte(`{"cmd":"DANMU_MSG","info":[[],"你好",[0,"访客"]]}`)), packet(opEvent, []byte(`{"cmd":"PREPARING"}`))...))
				}
			}))
			defer srv.Close()
			dest, _ := url.Parse(srv.URL)
			client := &http.Client{Transport: routedClient{dest, srv.Client().Transport}}
			c := chat.Config{Room: "1", DirectReadApproved: true, Secret: func(string) string { return "" }}
			if manual {
				c.Room = "99"
				c.Secret = func(n string) string {
					return map[string]string{"webEndpoint": "wss://comet.chat.bilibili.com/sub", "webToken": "room-ticket"}[n]
				}
			}
			var out []chat.Event
			err := publicSession(t.Context(), c, client, srv.URL, func(e chat.Event) { out = append(out, e) }, func(string, string) {})
			if !errors.Is(err, chat.ErrEnded) || len(out) != 1 || out[0].RoomID != "99" || out[0].Text != "你好" {
				t.Fatal("public room cycle", err, out)
			}
			if (manual && apiCalls.Load() != 0) || (!manual && apiCalls.Load() != 2) {
				t.Fatal("unexpected discovery path")
			}
		})
	}
}

func TestWebOperatorCookieScope(t *testing.T) {
	for _, tc := range []struct {
		name       string
		account    int
		code       int
		expectChat bool
	}{
		{"owner", 71, 0, true}, {"other-account", 72, 0, false}, {"expired", 0, -101, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var websocketSeen, discoverySeen atomic.Bool
			srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch r.URL.Path {
				case "/room/v1/Room/room_init":
					if r.Header.Get("Cookie") != "" {
						t.Error("room metadata sent private cookie")
					}
					fmt.Fprint(w, `{"code":0,"data":{"room_id":99,"uid":71,"live_status":1}}`)
				case "/x/web-interface/nav":
					if cookie, err := r.Cookie("SESSDATA"); err != nil || cookie.Value != "owner-session" {
						t.Error("missing operator login")
					}
					fmt.Fprintf(w, `{"code":%d,"data":{"isLogin":true,"mid":%d,`+fixtureImages+`}}`, tc.code, tc.account)
				case "/xlive/web-room/v1/index/getDanmuInfo":
					discoverySeen.Store(true)
					if r.URL.Query().Get("id") != "99" {
						t.Error("unresolved room")
					}
					for n, v := range map[string]string{"SESSDATA": "owner-session", "buvid3": "owner-device"} {
						if c, err := r.Cookie(n); err != nil || c.Value != v {
							t.Errorf("missing operator %s", n)
						}
					}
					fmt.Fprint(w, `{"code":0,"data":{"token":"ticket","host_list":[{"host":"comet.chat.bilibili.com","wss_port":443}]}}`)
				case "/sub":
					websocketSeen.Store(true)
					if r.Header.Get("Cookie") != "" {
						t.Error("WebSocket received login cookie")
					}
					ws, err := websocket.Accept(w, r, nil)
					if err != nil {
						return
					}
					defer ws.CloseNow()
					ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
					defer cancel()
					_, frame, err := ws.Read(ctx)
					if err != nil {
						return
					}
					err = decodeFrame(frame, func(op uint32, data []byte) error {
						var auth struct {
							UID        int64
							Buvid, Key string
							RoomID     int64
						}
						if json.Unmarshal(data, &auth) != nil || op != opAuth || auth.UID != 71 || auth.Buvid != "owner-device" || auth.Key != "ticket" || auth.RoomID != 99 || strings.Contains(string(data), "owner-session") {
							t.Error("incorrect scoped authentication")
						}
						return nil
					})
					if err != nil {
						t.Error(err)
					}
					ws.Write(ctx, websocket.MessageBinary, packet(opAuthReply, []byte(`{"code":0}`)))
					ws.Read(ctx)
					ws.Write(ctx, websocket.MessageBinary, packet(opEvent, []byte(`{"cmd":"PREPARING"}`)))
				default:
					t.Error("unexpected route", r.URL.Path)
				}
			}))
			defer srv.Close()
			dest, _ := url.Parse(srv.URL)
			client := &http.Client{Transport: routedClient{dest, srv.Client().Transport}, CheckRedirect: publicClient().CheckRedirect}
			config := chat.Config{Room: "1", DirectReadApproved: true, Secret: func(k string) string {
				return map[string]string{"sessdata": "owner-session", "buvid3": "owner-device"}[k]
			}}
			err := publicSession(t.Context(), config, client, roomAPI, func(chat.Event) {}, func(string, string) {})
			if tc.expectChat {
				if !errors.Is(err, chat.ErrEnded) || !websocketSeen.Load() || !discoverySeen.Load() {
					t.Fatal("owner connection failed", err)
				}
			} else if !errors.Is(err, chat.ErrAction) || websocketSeen.Load() || discoverySeen.Load() {
				t.Fatal("account rejection ignored", err)
			}
		})
	}
}

func TestNativeWebEventSamples(t *testing.T) {
	for _, tc := range []struct{ raw, kind, text, badges, emotes, units, id string }{
		{`{"cmd":"DANMU_MSG:4:0","info":[[0,1,25,0,1700000000000,0,0,0,0,0,0,0,1,{"emoticon_unique":"official_13"}],"[笑]",[71,"冬舟",1],[6,"星光"]]}`, "text", "[笑]", "房管 · 星光 6级", "official_13", "", ""},
		{`{"cmd":"LIKE_INFO_V3_CLICK","data":{"uname":"冬舟","like_text":"给主播点赞","like_count":3}}`, "like", "给主播点赞", "", "", "3 次", ""},
		{`{"cmd":"INTERACT_WORD","data":{"uname":"冬舟","msg_type":3,"roomid":99}}`, "share", "分享了直播间", "", "", "", ""},
		{`{"cmd":"INTERACT_WORD_V2","data":{"pb":"CEcSBuWGrOiInygCOIDiz6oG"}}`, "follow", "关注了主播", "", "", "", ""},
		{`{"cmd":"SEND_GIFT_V2","data":{"pb":"CEcSBuWGrOiInygDUh8SA+aYnxgCONAPQgRnb2xkSgdvcmRlci0xUIDiz6oG"}}`, "gift", "星 ×2", "舰长", "", "2000 gold", biliKey("gift", "order-1")},
	} {
		var events []chat.Event
		err := webEvent([]byte(tc.raw), "99", func(e chat.Event) { events = append(events, e) })
		if err != nil || len(events) != 1 {
			t.Fatalf("decode: %v %v", err, events)
		}
		e := events[0]
		if e.Kind != tc.kind || e.Text != tc.text || e.AuthorName != "冬舟" || e.Badges != tc.badges || e.Emotes != tc.emotes || e.SourceUnits != tc.units || e.EventID != tc.id {
			t.Fatal(e)
		}
	}
	for _, bad := range []string{`{"cmd":"INTERACT_WORD_V2","data":{"pb":"!"}}`, `{"cmd":"SEND_GIFT_V2","data":{"pb":"//8="}}`} {
		if err := webEvent([]byte(bad), "99", func(chat.Event) { t.Fatal("invalid event emitted") }); !errors.Is(err, errFrame) {
			t.Fatal(err)
		}
	}
	if err := webEvent([]byte(`{"cmd":"LIKE_INFO_V3_CLICK","data":{"room_id":98,"like_count":5}}`), "99", func(chat.Event) { t.Fatal("foreign room") }); err != nil {
		t.Fatal(err)
	}
}

func TestOpenPlatformInteractions(t *testing.T) {
	var events []chat.Event
	for _, s := range []string{
		`{"cmd":"LIVE_OPEN_PLATFORM_LIKE","data":{"room_id":99,"uname":"冬舟","msg_id":"l","like_count":2,"like_text":"点赞"}}`,
		`{"cmd":"LIVE_OPEN_PLATFORM_LIVE_ROOM_ENTER","data":{"room_id":99,"uname":"冬舟","msg_id":"j"}}`,
		`{"cmd":"LIVE_OPEN_PLATFORM_DM","data":{"room_id":99,"uname":"冬舟","msg":"[笑]","dm_type":1,"fans_medal_wearing_status":true,"fans_medal_name":"星光","fans_medal_level":6,"guard_level":3,"is_admin":1}}`,
	} {
		if err := handleEvent([]byte(s), "g", "99", func(e chat.Event) { events = append(events, e) }); err != nil {
			t.Fatal(err)
		}
	}
	if len(events) != 3 || events[0].Kind != "like" || events[0].SourceUnits != "2 次" || events[1].Kind != "join" || events[2].Badges != "星光 6级 · 舰长 · 房管" || events[2].Emotes != "[笑]" {
		t.Fatal(events)
	}
}

func TestInvalidCookieStaysLocal(t *testing.T) {
	for _, bad := range []string{"x; another=secret", "foo bar", "x\nx", "\"foo\"", strings.Repeat("x", 4097)} {
		if _, err := readWebAccess(chat.Config{Secret: func(string) string { return bad }}); !errors.Is(err, chat.ErrAction) || strings.Contains(err.Error(), bad) {
			t.Fatal("invalid cookie admitted or echoed")
		}
	}
	if err := roomGET(t.Context(), publicClient(), "https://example.invalid", webCookies{session: "test"}, nil); !errors.Is(err, chat.ErrAction) {
		t.Fatal("untrusted cookie destination")
	}
}

func TestUnavailableOptionalCredentialStopsBeforeDiscovery(t *testing.T) {
	var requests atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { requests.Add(1) }))
	defer srv.Close()
	for _, unavailable := range []string{"webEndpoint", "webToken", "sessdata", "buvid3"} {
		t.Run(unavailable, func(t *testing.T) {
			c := chat.Config{
				Room: "1", DirectReadApproved: true,
				OptionalSecret: func(name string) (string, error) {
					if name == unavailable {
						return "", errors.New("test-private-vault-detail")
					}
					return "", nil
				},
				Secret: func(string) string { t.Fatal("used legacy credential fallback"); return "" },
			}
			verify := func(err error) {
				t.Helper()
				if !errors.Is(err, chat.ErrAction) || !strings.Contains(err.Error(), unavailable) || strings.Contains(err.Error(), "test-private") {
					t.Fatal("expected actionable redacted credential error", err)
				}
			}
			verify(publicSession(t.Context(), c, srv.Client(), srv.URL, nil, nil))
			// Cancel the context to ensure that even a regression cannot use a live
			// service. Credential errors are detected before an outbound request.
			ctx, cancel := context.WithCancel(t.Context())
			cancel()
			live, err := IsLive(ctx, c)
			verify(err)
			if live || requests.Load() != 0 {
				t.Fatal("attempted guest discovery with an unreadable credential")
			}
		})
	}
}

func TestWebSocketDenialStopsFailover(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { calls.Add(1); w.WriteHeader(http.StatusTooManyRequests) }))
	defer srv.Close()
	dest, _ := url.Parse(srv.URL)
	s := session{api: api{client: &http.Client{Transport: routedClient{dest, srv.Client().Transport}}}}
	_, err := s.dial(t.Context(), []string{"wss://first.chat.bilibili.com/sub", "wss://second.chat.bilibili.com/sub"})
	if !errors.Is(err, chat.ErrAction) || calls.Load() != 1 {
		t.Fatal("denial must stop before another node", err, calls.Load())
	}
}
func TestPublicDenialStops(t *testing.T) {
	var count atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { count.Add(1); fmt.Fprint(w, `{"code":-412}`) }))
	defer srv.Close()
	c := chat.Config{Room: "9", Secret: func(string) string { return "" }}
	if err := publicSession(t.Context(), c, srv.Client(), srv.URL, nil, nil); !errors.Is(err, chat.ErrAction) || count.Load() != 0 {
		t.Fatal("unconfirmed Web access must stop before discovery")
	}
	if _, err := IsLive(t.Context(), c); !errors.Is(err, webPermission) {
		t.Fatal("unconfirmed Web access cannot poll room status")
	}
	c.DirectReadApproved = true
	err := publicSession(t.Context(), c, srv.Client(), srv.URL, func(chat.Event) {}, func(string, string) {})
	if !errors.Is(err, chat.ErrAction) || count.Load() != 1 {
		t.Fatal("denial did not stop connection", err)
	}
	if webSocketAllowed("wss://foreign.invalid/sub") || webSocketAllowed("wss://user@comet.chat.bilibili.com/sub") {
		t.Fatal("unsafe destination")
	}
}
func TestOfficialAndPublicRichEvents(t *testing.T) {
	var out []chat.Event
	emit := func(e chat.Event) { out = append(out, e) }
	for _, raw := range []string{`{"cmd":"LIVE_OPEN_PLATFORM_SEND_GIFT","data":{"room_id":8,"gift_name":"花","gift_num":2,"price":1000,"paid":true}}`,
		`{"cmd":"LIVE_OPEN_PLATFORM_SUPER_CHAT","data":{"room_id":8,"message_id":10,"rmb":30,"message":"好"}}`,
		`{"cmd":"LIVE_OPEN_PLATFORM_SUPER_CHAT_DEL","data":{"room_id":8,"message_ids":[10,11]}}`,
		`{"cmd":"LIVE_OPEN_PLATFORM_GUARD","data":{"room_id":8,"user_info":{"uname":"甲"},"guard_level":3,"guard_num":2,"guard_unit":"月"}}`,
		`{"cmd":"LIVE_OPEN_PLATFORM_LIVE_START","data":{"room_id":8}}`} {
		if err := handleEvent([]byte(raw), "g", "8", emit); err != nil {
			t.Fatal(err)
		}
	}
	if len(out) != 6 || out[0].SourceUnits != "1000 金瓜子/个" || out[1].Amount.Decimal != "30" || out[2].RelatedID != out[1].EventID || out[3].RelatedID != "sc:11" || out[4].AuthorName != "甲" || out[5].Kind != "stream_start" {
		t.Fatal(out)
	}
	out = nil
	for _, raw := range []string{`{"cmd":"SEND_GIFT","data":{"giftName":"星","num":1,"coin_type":"silver","total_coin":20}}`, `{"cmd":"SUPER_CHAT_MESSAGE","data":{"id":10,"price":60,"user_info":{"uname":"甲"},"message":"你好"}}`, `{"cmd":"GUARD_BUY","data":{"guard_level":3,"username":"乙","num":1}}`} {
		if err := webEvent([]byte(raw), "8", emit); err != nil {
			t.Fatal(err)
		}
	}
	if len(out) != 3 || !strings.Contains(out[0].SourceUnits, "silver") || out[1].Amount.Currency != "CNY" || out[2].AuthorName != "乙" {
		t.Fatal(out)
	}
}

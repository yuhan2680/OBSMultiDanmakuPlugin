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
				case "/xlive/web-room/v1/index/getDanmuInfo":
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
					if n == "webEndpoint" {
						return "wss://comet.chat.bilibili.com/sub"
					}
					return "room-ticket"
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

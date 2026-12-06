package twitch

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/chat"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/platform/oauth"
)

func TestIRCReceiveAndDenial(t *testing.T) {
	unconfirmed := chat.Config{Room: "fixture", Secret: func(string) string { return "" }}
	if err := RunIRC(t.Context(), unconfirmed, nil, nil); !errors.Is(err, chat.ErrAction) || !strings.Contains(err.Error(), "书面许可") {
		t.Fatal("guest connection attempted without confirmation", err)
	}
	for _, tc := range []struct {
		name, token string
		reject      bool
	}{{"guest", "", false}, {"account", "local-fixture", false}, {"denied", "", true}} {
		t.Run(tc.name, func(t *testing.T) {
			nick := "tester"
			if tc.token == "" {
				nick = guestNick
			}
			ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
			defer cancel()
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				ws, err := websocket.Accept(w, r, nil)
				if err != nil {
					return
				}
				defer ws.CloseNow()
				read := func() string {
					_, data, err := ws.Read(ctx)
					if err != nil {
						t.Error("unexpected socket close")
					}
					return string(data)
				}
				write := func(s string) { _ = ws.Write(ctx, websocket.MessageText, []byte(s+"\r\n")) }
				if !strings.HasPrefix(read(), "CAP REQ ") {
					t.Error("expected CAP")
				}
				if tc.token != "" && read() != "PASS oauth:local-fixture\r\n" {
					t.Error("expected fixture auth")
				}
				if read() != "NICK "+nick+"\r\n" {
					t.Error("unexpected login")
				}
				if tc.reject {
					write(":tmi NOTICE * :Login authentication failed")
					return
				}
				write(":tmi 001 " + nick + " :welcome")
				if read() != "JOIN #room\r\n" {
					t.Error("wrong room")
				}
				write(":" + nick + "!t@x JOIN #room\r\nPING :tmi.twitch.tv")
				if read() != "PONG :tmi.twitch.tv\r\n" {
					t.Error("missing PONG")
				}
				write("@id=f;bits=100;user-id=7;badges=subscriber/3;display-name=用户;emotes=a:0-3;tmi-sent-ts=1700000000000 :u!x PRIVMSG #room :欢呼\r\n@msg-id=sub;id=s;system-msg=月度订阅 :tmi USERNOTICE #room\r\n@target-msg-id=f :tmi CLEARMSG #room :deleted\r\n:tmi RECONNECT")
			}))
			defer srv.Close()
			var events []chat.Event
			var connected bool
			endpoint := strings.Replace(srv.URL, "http", "ws", 1)
			emit := func(e chat.Event) { events = append(events, e) }
			state := func(s, d string) { connected = s == "CONNECTED" }
			var err error
			if tc.token == "" {
				c := chat.Config{Room: "room", DirectReadApproved: true, Secret: func(string) string { return "" }}
				err = runIRC(ctx, c, endpoint, emit, state)
			} else {
				err = ircSession(ctx, endpoint, nick, tc.token, "room", emit, state)
			}
			if tc.reject {
				if !errors.Is(err, chat.ErrAction) || connected {
					t.Fatal("denial bypassed")
				}
				return
			}
			if err == nil || !connected || len(events) != 3 || events[0].SourceUnits != "100 Bits" || events[0].Badges != "subscriber/3" || events[0].Emotes != "a:0-3" || events[1].Kind != "subscription" || events[2].RelatedID != "f" {
				t.Fatal("unexpected IRC lifecycle", err, events)
			}
		})
	}
}

func TestHelixOptInOperations(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/ingests":
			if r.Header.Get("Authorization") != "" {
				t.Error("bearer sent to public discovery")
			}
			fmt.Fprint(w, `{"ingests":[{"availability":1,"url_template_secure":"rtmps://foreign.invalid/app/{stream_key}"},{"availability":1,"url_template_secure":"rtmps://ingest.global-contribute.live-video.net/app/{stream_key}"}]}`)
		case "/streams/key":
			if r.URL.Query().Get("broadcaster_id") != "7" {
				t.Error("incorrect broadcaster")
			}
			fmt.Fprint(w, `{"data":[{"stream_key":"fixture"}]}`)
		case "/chat/messages":
			var v map[string]string
			json.NewDecoder(r.Body).Decode(&v)
			if v["broadcaster_id"] != "7" || v["sender_id"] != "7" || v["reply_parent_message_id"] != "original" || v["message"] != "你好" {
				t.Error("bad send")
			}
			fmt.Fprint(w, `{"data":[{"is_sent":true}]}`)
		case "/streams":
			fmt.Fprint(w, `{"data":[{"type":"live","user_id":"7"}]}`)
		}
	}))
	defer srv.Close()
	c := chat.Config{Mode: "irc", ClientID: "fixture", Secret: func(string) string { return `{"access_token":"demo","token_type":"Bearer"}` }}
	if strings.Join(scopes(c), " ") != "chat:read" {
		t.Fatal("excess read scopes")
	}
	if !errors.Is(Send(t.Context(), c, "hi", ""), chat.ErrAction) {
		t.Fatal("disabled send")
	}
	if _, _, err := Ingest(t.Context(), c); !errors.Is(err, chat.ErrAction) {
		t.Fatal("disabled ingest")
	}
	c.SendEnabled = true
	c.IngestAccess = true
	if strings.Join(scopes(c), " ") != "chat:read user:write:chat channel:read:stream_key" {
		t.Fatal("scope opt-ins")
	}
	a := api{clientID: c.ClientID, source: &oauth.Source{Ctx: t.Context(), Settings: c, Config: config(c)}, helix: srv.URL}
	base, key, err := a.ingest(t.Context(), "7", srv.URL+"/ingests")
	if err != nil || base != "rtmps://ingest.global-contribute.live-video.net/app" || key != "fixture" {
		t.Fatal("discovery failed", err)
	}
	if err = a.send(t.Context(), "7", "你好", "original"); err != nil {
		t.Fatal(err)
	}
	if ok, err := a.live(t.Context(), "7"); err != nil || !ok {
		t.Fatal("online lookup failed")
	}
}

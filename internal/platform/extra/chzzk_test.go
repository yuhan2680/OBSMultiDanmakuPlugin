package extra

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/chat"
)

const testCzRoom = "0123456789abcdef0123456789abcdef"

func TestChzzkWebRoomGuard(t *testing.T) {
	old := client
	t.Cleanup(func() { client = old })
	for _, tt := range []struct {
		name, content string
		requests      int
		want          error
	}{
		{"closed", `{"status":"CLOSE"}`, 1, chat.ErrEnded},
		{"different", `{"status":"OPEN","chatChannelId":"h123","channelId":"other"}`, 1, chat.ErrAction},
		{"members", `{"status":"OPEN","chatChannelId":"h123","membersOnly":true}`, 1, chat.ErrAction},
		{"restricted", `{"status":"OPEN","chatChannelId":"h123","adult":true}`, 1, chat.ErrAction},
		{"disabled", `{"status":"OPEN","chatChannelId":"h123","chatActive":false}`, 1, chat.ErrAction},
		{"wrong chat id", `{"status":"OPEN","chatChannelId":"abc&other=x"}`, 1, chat.ErrAction},
		{"refused chat grant", `{"status":"OPEN","chatChannelId":"h123","chatActive":true}`, 2, chat.ErrAction},
	} {
		t.Run(tt.name, func(t *testing.T) {
			count := 0
			client = &http.Client{Transport: fixtureTransport(func(r *http.Request) (*http.Response, error) {
				count++
				if r.Method != "GET" || r.Header.Get("Cookie") != "" || r.Header.Get("Authorization") != "" || r.URL.Scheme != "https" {
					t.Fatal("not anonymous")
				}
				if r.UserAgent() != "OBSMultiDanmakuPlugin (+https://github.com/yuhan2680/OBSMultiDanmakuPlugin)" {
					t.Fatal("missing guest application identity")
				}
				status, body := 200, `{"code":200,"content":`+tt.content+"}"
				switch r.URL.String() {
				case "https://api.chzzk.naver.com/polling/v3.1/channels/" + testCzRoom + "/live-status":
				case "https://comm-api.game.naver.com/nng_main/v1/chats/access-token?channelId=h123&chatType=STREAMING":
					status, body = 403, ""
				default:
					t.Fatal("unexpected destination")
				}
				return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(body)), Request: r}, nil
			})}
			err := ChzzkWeb(t.Context(), chat.Config{Room: testCzRoom}, nil, nil)
			if !errors.Is(err, tt.want) || count != tt.requests {
				t.Fatal(count, err)
			}
		})
	}
}

// Opt-in, read-only check for an active public guest channel. Only log
// aggregate counts, never the channel, guest grant or message content.
func TestChzzkLiveRead(t *testing.T) {
	room := os.Getenv("MULTISTREAM_TEST_CHZZK_CHANNEL")
	if room == "" {
		t.Skip("set MULTISTREAM_TEST_CHZZK_CHANNEL for a permitted public channel")
	}
	ctx, stop := context.WithTimeout(t.Context(), 75*time.Second)
	defer stop()
	start := time.Now()
	var joined time.Time
	var messages, icons, badges int
	err := ChzzkWeb(ctx, chat.Config{Room: room, Mode: "web"}, func(e chat.Event) {
		if e.RoomID != room || joined.IsZero() {
			t.Fatal("unexpected guest event scope")
		}
		messages++
		if e.Icons != nil {
			icons++
		}
		if e.Badges != "" {
			badges++
		}
	}, func(state, _ string) {
		if state == "CONNECTED" {
			joined = time.Now()
		}
	})
	if joined.IsZero() || ctx.Err() == nil && !errors.Is(err, chat.ErrEnded) {
		t.Fatalf("guest connection failed (%T)", err)
	}
	t.Logf("join %.2fs connected %.2fs events=%d withIcons=%d withBadges=%d", joined.Sub(start).Seconds(), time.Since(joined).Seconds(), messages, icons, badges)
}

func TestChzzkRedactedMessage(t *testing.T) {
	e, ok := czWebMessage("room", "c1", []byte(`{"uid":"sender","msgTime":"1728000000001","msgTypeCode":"1","msg":"hello"}`))
	if !ok || e.EventID == "" || e.Text != "hello" {
		t.Fatal("string message type or timestamp rejected")
	}
	removed, ok := czWebMessage("room", "c1", []byte(`{"uid":"sender","messageTime":1728000000001,"messageStatusType":"BLIND","content":"private","profile":"redacted","extras":"removed"}`))
	if !ok || removed.Kind != "deletion" || removed.RelatedID != e.EventID || strings.Contains(removed.Text, "private") {
		t.Fatal("incomplete payload prevented moderation")
	}
}

func TestChzzkPublicSession(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ws, err := websocket.Accept(w, r, &websocket.AcceptOptions{OriginPatterns: []string{"chzzk.naver.com"}})
		if err != nil {
			t.Error(err)
			return
		}
		defer ws.CloseNow()
		var hello struct {
			Cmd        int
			Cid, SvcID string
			Bdy        struct{ Auth, Uid, AccTkn string }
		}
		_, raw, err := ws.Read(ctx)
		if err != nil || json.Unmarshal(raw, &hello) != nil || hello.Cmd != 100 || hello.Cid != "c1" || hello.SvcID != "game" || hello.Bdy.Auth != "READ" || hello.Bdy.AccTkn != "temporary" || hello.Bdy.Uid != "" {
			t.Error("guest handshake")
			return
		}
		send := func(body string) {
			if err := ws.Write(ctx, websocket.MessageText, []byte(body)); err != nil {
				t.Error(err)
			}
		}
		const msg = `{"uid":"u1","cid":"c1","msgTypeCode":1,"msg":"hello","msgTime":1728000000001,"profile":"{\"nickname\":\"sample\",\"userRoleCode\":\"streamer\",\"verifiedMark\":true}","extras":{"emojis":{"Smile":"https://example.org/secret"}}}`
		send(`{"cmd":93101,"bdy":[` + msg + `]}`)
		send(`{"cmd":10100,"bdy":{"sid":"fixture"}}`)
		send(`{"cmd":0}`)
		_, pong, err := ws.Read(ctx)
		if err != nil || !strings.Contains(string(pong), `"cmd":10000`) {
			t.Error("missing pong")
			return
		}
		send(`{"cmd":93101,"cid":"wrong","bdy":[` + msg + `]}`)
		send(`{"cmd":93101,"bdy":[` + strings.Replace(msg, `"c1"`, `"wrong"`, 1) + `]}`)
		send(`{"cmd":93101,"cid":"c1","bdy":[` + msg + `]}`)
		send(`{"cmd":93102,"bdy":[{"uid":"unlisted","msgTypeCode":10,"msg":"nice","profile":{"nickname":"hidden"},"extras":"{\"isAnonymous\":true,\"payAmount\":3500}"}]}`)
		send(`{"cmd":93101,"bdy":{"messageList":[{"messageTypeCode":11,"profile":{"nickname":"viewer"},"extras":{"month":8,"tierName":"Gold"}}]}}`)
		send(`{"cmd":93101,"bdy":[{"msgTypeCode":1,"uid":"u2","msgTime":1728000000040,"msgStatusType":"HIDDEN","msg":"secret"}]}`)
		send(`{"cmd":94008,"bdy":{"channelId":"c1","messageTime":1728000000001,"userId":"u1"}}`)
		_, _, _ = ws.Read(ctx)
	}))
	defer srv.Close()
	var events []chat.Event
	ready := false
	err := chzzkWebSession(ctx, "ws"+strings.TrimPrefix(srv.URL, "http"), testCzRoom, "c1", "temporary", func(e chat.Event) {
		if !ready {
			t.Fatal("event arrived before ready")
		}
		events = append(events, e)
		if len(events) >= 5 {
			cancel()
		}
	}, func(state, _ string) { ready = state == "CONNECTED" })
	if !ready || len(events) != 5 {
		t.Fatal(events, err)
	}
	if events[0].Text != "hello" || events[0].EventID == "" || events[0].AuthorName != "sample" || events[0].Emotes != "Smile" || !strings.Contains(events[0].Badges, "streamer") ||
		events[1].Amount == nil || events[1].Amount.Decimal != "3500" || events[1].Kind != "gift" || events[1].AuthorName != "" || events[1].AuthorID != "" ||
		events[2].Kind != "subscription" || !strings.Contains(events[2].SourceUnits, "8") || events[3].Kind != "deletion" || events[4].RelatedID != events[0].EventID {
		t.Fatal(events)
	}
	for _, e := range events {
		b, _ := json.Marshal(e)
		if e.RoomID != testCzRoom || strings.Contains(string(b), "secret") || strings.Contains(string(b), "hidden") {
			t.Fatal(e)
		}
	}
}

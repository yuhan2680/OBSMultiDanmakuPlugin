//go:build windows && obscheck

package obscheck

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/coder/websocket"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/platform/bilisign"
)

func (p *platformPeers) twitchAPI(w http.ResponseWriter, r *http.Request) bool {
	if r.Header.Get("Authorization") != p.authorization("twitch") || r.Header.Get("Client-Id") != "fixture-twitch" {
		return false
	}
	switch r.URL.Path {
	case "/oauth2/validate":
		io.WriteString(w, `{"user_id":"123","client_id":"fixture-twitch","scopes":["channel:read:stream_key","user:read:chat"]}`)
	case "/helix/users":
		io.WriteString(w, `{"data":[{"id":"123","login":"owner"}]}`)
	case "/helix/streams/key":
		if r.URL.Query().Get("broadcaster_id") != "123" {
			return false
		}
		io.WriteString(w, `{"data":[{"stream_key":"local-fixture-twitch"}]}`)
	case "/helix/eventsub/subscriptions":
		if p.rotate && p.twRenewals.Load() == 0 {
			w.WriteHeader(http.StatusUnauthorized)
			return true
		}
		var sub struct {
			Type      string
			Condition map[string]string
			Transport map[string]string
		}
		if r.Method != "POST" || json.NewDecoder(r.Body).Decode(&sub) != nil ||
			sub.Condition["user_id"] != "123" || sub.Condition["broadcaster_user_id"] != "123" ||
			sub.Transport["method"] != "websocket" || sub.Transport["session_id"] != "local-chat" {
			return false
		}
		p.mu.Lock()
		defer p.mu.Unlock()
		if p.subs[sub.Type] {
			return false
		}
		switch sub.Type {
		case "channel.chat.message", "channel.chat.message_delete", "channel.chat.notification", "channel.chat.clear", "channel.chat.clear_user_messages":
			p.subs[sub.Type] = true
		default:
			return false
		}
		if len(p.subs) == 5 {
			close(p.subscribed)
		}
		w.WriteHeader(http.StatusAccepted)
	default:
		return false
	}
	return true
}

func (p *platformPeers) twitchChat(w http.ResponseWriter, r *http.Request) {
	ws, err := websocket.Accept(w, r, nil)
	if err != nil {
		p.t.Error("Twitch socket handshake failed")
		return
	}
	p.sockets.Add(1)
	defer p.sockets.Add(-1)
	defer ws.CloseNow()
	ctx := ws.CloseRead(r.Context())
	send := func(msg string) error { return ws.Write(ctx, websocket.MessageText, []byte(msg)) }
	if send(`{"metadata":{"message_type":"session_welcome"},"payload":{"session":{"id":"local-chat","keepalive_timeout_seconds":15}}}`) != nil {
		return
	}
	select {
	case <-ctx.Done():
		return
	case <-p.subscribed:
	}
	// Repeat a delivery to exercise EventSub deduplication before accounting.
	for range 2 {
		if send(`{"metadata":{"message_id":"delivery","message_type":"notification","subscription_type":"channel.chat.message"},"payload":{"event":{"message_id":"tw-1","broadcaster_user_id":"123","chatter_user_id":"124","message":{"text":"fixture-comment"}}}}`) != nil {
			return
		}
	}
	tick := time.NewTicker(5 * time.Second)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
			if send(`{"metadata":{"message_type":"session_keepalive"}}`) != nil {
				return
			}
		}
	}
}

func (p *platformPeers) biliAPI(w http.ResponseWriter, r *http.Request) bool {
	body, err := io.ReadAll(io.LimitReader(r.Body, 4096))
	if err != nil || r.Method != "POST" || !strings.HasPrefix(r.URL.Path, "/v2/app/") {
		return false
	}
	ts, err := strconv.ParseInt(r.Header.Get("X-Bili-Timestamp"), 10, 64)
	nonce := r.Header.Get("X-Bili-Signature-Nonce")
	if err != nil || nonce == "" {
		return false
	}
	want := &http.Request{Header: make(http.Header)}
	bilisign.Sign(want, body, "local-access", "local-secret", "1.0", time.Unix(ts, 0), nonce)
	for name := range want.Header {
		if r.Header.Get(name) != want.Header.Get(name) {
			return false
		}
	}
	var q struct {
		App  int `json:"app_id"`
		Code string
		Game string `json:"game_id"`
	}
	if json.Unmarshal(body, &q) != nil {
		return false
	}
	switch r.URL.Path {
	case "/v2/app/start":
		if q.App != 321 || q.Code != "local-identity" {
			return false
		}
		io.WriteString(w, `{"code":0,"data":{"game_info":{"game_id":"session-1"},"anchor_info":{"room_id":12345},"websocket_info":{"auth_body":"local-socket","wss_link":["wss://fixture.biliapi.com/sub"]}}}`)
	case "/v2/app/heartbeat":
		if q.Game != "session-1" {
			return false
		}
		io.WriteString(w, `{"code":0}`)
	case "/v2/app/end":
		if q.App != 321 || q.Game != "session-1" {
			return false
		}
		p.projectEnds.Add(1)
		io.WriteString(w, `{"code":0}`)
	default:
		return false
	}
	return true
}

func (p *platformPeers) biliChat(w http.ResponseWriter, r *http.Request) {
	ws, err := websocket.Accept(w, r, nil)
	if err != nil {
		p.t.Error("Bilibili socket handshake failed")
		return
	}
	p.sockets.Add(1)
	defer p.sockets.Add(-1)
	defer ws.CloseNow()
	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()
	send := func(op uint32, body string) bool {
		frame := make([]byte, 16+len(body))
		binary.BigEndian.PutUint32(frame, uint32(len(frame)))
		binary.BigEndian.PutUint16(frame[4:], 16)
		binary.BigEndian.PutUint16(frame[6:], 1)
		binary.BigEndian.PutUint32(frame[8:], op)
		binary.BigEndian.PutUint32(frame[12:], 1)
		copy(frame[16:], body)
		return ws.Write(ctx, websocket.MessageBinary, frame) == nil
	}
	for n := 0; ; n++ {
		kind, b, err := ws.Read(ctx)
		if err != nil {
			return
		}
		if kind != websocket.MessageBinary || len(b) < 16 {
			p.t.Error("invalid Bilibili frame")
			return
		}
		op := binary.BigEndian.Uint32(b[8:12])
		switch {
		case n == 0 && op == 7 && string(b[16:]) == "local-socket":
			if !send(8, `{"code":0}`) {
				return
			}
		case n > 0 && op == 2:
			if !send(3, "") {
				return
			}
			if n == 1 && !send(5, `{"cmd":"LIVE_OPEN_PLATFORM_DM","data":{"room_id":12345,"game_id":"session-1","msg_id":"bl-1","msg":"fixture-comment","uname":"test","open_id":"test"}}`) {
				return
			}
		default:
			p.t.Error("unexpected Bilibili authentication/heartbeat")
			return
		}
	}
}

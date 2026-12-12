package extra

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/coder/websocket"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/chat"
)

// The 17LIVE OBS plugin 1.3.1 exposes a local multi-client ChatDock.
// https://github.com/17media/obs-plugin/blob/1.3.1/docs/local-protocol.md
// Only register as a listener. Never request account or stream information,
// access /lapi, replay messages into OBS, or search for ports.
var (
	errOBS17Open   = fmt.Errorf("请核对 17LIVE 官方插件的本场 Chat URL，保持 OBS 聊天窗口打开：%w", chat.ErrAction)
	errOBS17Closed = fmt.Errorf("17LIVE 插件连接或场次已改变，请重新核对并连接：%w", chat.ErrAction)
)

func ValidOBS17Ports(ports chat.DockPorts) bool {
	return ports.HTTP >= 32768 && ports.Socket >= 32768 && ports.HTTP != ports.Socket
}

func OBS17(ctx context.Context, c chat.Config, emit Emit, report Report) error {
	if !ValidOBS17Ports(c.Dock) || !obs17Number(c.Room, 18) {
		return errOBS17Open
	}
	dialer := &net.Dialer{Timeout: 3 * time.Second}
	transport := &http.Transport{DialContext: dialer.DialContext, DisableCompression: true}
	defer transport.CloseIdleConnections()
	local := &http.Client{Transport: transport, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	opening, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	ping := fmt.Sprintf("http://127.0.0.1:%d/ping", c.Dock.HTTP)
	req, err := http.NewRequestWithContext(opening, http.MethodGet, ping, nil)
	if err != nil {
		return errOBS17Open
	}
	resp, err := local.Do(req)
	if err != nil {
		return errOBS17Open
	}
	pong, err := io.ReadAll(io.LimitReader(resp.Body, 5))
	resp.Body.Close()
	if err != nil || resp.StatusCode != http.StatusOK || string(pong) != "PONG" {
		return errOBS17Open
	}
	endpoint := fmt.Sprintf("ws://127.0.0.1:%d/", c.Dock.Socket)
	ws, err := dialWithClient(opening, local, endpoint, fmt.Sprintf("http://localhost:%d", c.Dock.HTTP))
	cancel()
	if err != nil {
		return errOBS17Open
	}
	defer ws.CloseNow()
	ws.SetReadLimit(256 << 10)
	if err = write(ctx, ws, websocket.MessageText, []byte(`{"type":"action","payload":{"type":"register_chatdock"}}`)); err != nil {
		return errOBS17Open
	}
	report("CONNECTING", "已连接 17LIVE 插件，等待本场聊天")
	active := false
	for {
		kind, data, err := ws.Read(ctx)
		if err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			return errOBS17Closed
		}
		if kind != websocket.MessageText {
			continue
		}
		e, connection, err := decodeOBS17(c.Room, data)
		if err != nil || connection && active {
			return errOBS17Closed
		}
		if !active && (connection || e.Kind != "") {
			report("CONNECTED", "来自本机 17LIVE 官方插件，房间已手动核对")
			active = true
		}
		if e.Kind != "" {
			emit(e)
		}
	}
}

func obs17Number(v string, limit int) bool {
	return v != "" && len(v) <= limit && v[0] != '0' && strings.Trim(v, "0123456789") == ""
}

// Only public presentation fields are mapped. displayUser.roomID is the
// viewer's own channel and must never be used to infer the current room.
type obs17User struct {
	DisplayName            string
	Level                  json.Number
	Anonymous, IsAnonymous bool
}

type obs17Message struct {
	Type                   int
	Status                 string
	RoomID                 json.RawMessage
	Anonymous, IsAnonymous bool
	CommentMsg             struct {
		Content                string
		DisplayUser            obs17User
		Anonymous, IsAnonymous bool
	}
	GiftMsg struct {
		GiftID                 string
		GiftPoint              json.Number
		DisplayUser            obs17User
		Anonymous, IsAnonymous bool
	}
	ReactMsg struct {
		Type                  int
		DisplayUser, UserInfo obs17User
	}
}

func decodeOBS17(room string, data []byte) (chat.Event, bool, error) {
	var envelope struct {
		Type    string
		Payload json.RawMessage
	}
	var e chat.Event
	if json.Unmarshal(data, &envelope) != nil || (envelope.Type != "ably_chat_connected" && envelope.Type != "ably_chat_message") {
		return e, false, nil
	}
	var m obs17Message
	if json.Unmarshal(envelope.Payload, &m) != nil {
		return e, false, nil
	}
	if len(m.RoomID) > 0 {
		var id json.Number
		if json.Unmarshal(m.RoomID, &id) != nil || id.String() != room {
			return e, false, errOBS17Closed
		}
	}
	if envelope.Type == "ably_chat_connected" {
		if m.Status != "connected" {
			return e, false, errOBS17Closed
		}
		return e, true, nil
	}
	var user obs17User
	anonymous := m.Anonymous || m.IsAnonymous
	switch m.Type {
	case 3, 18:
		comment := m.CommentMsg
		user = comment.DisplayUser
		anonymous = anonymous || comment.Anonymous || comment.IsAnonymous
		if m.Type == 3 {
			e.Kind, e.Text = "text", strings.TrimSpace(comment.Content)
			if e.Text == "" || len(e.Text) > 8192 {
				return chat.Event{}, false, nil
			}
		} else {
			if user.DisplayName == "" && !anonymous && !user.Anonymous && !user.IsAnonymous {
				return chat.Event{}, false, nil
			}
			e.Kind, e.Text = "join", "进入直播间"
		}
	case 13, 32:
		gift := m.GiftMsg
		user = gift.DisplayUser
		anonymous = anonymous || gift.Anonymous || gift.IsAnonymous
		if gift.GiftID == "" || len(gift.GiftID) > 80 || strings.Trim(gift.GiftID, "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789-_") != "" {
			return e, false, nil
		}
		e.Kind, e.Text = "gift", "礼物 #"+gift.GiftID
		if m.Type == 32 {
			e.Text = "福袋 #" + gift.GiftID
		}
		if v := gift.GiftPoint.String(); obs17Number(v, 18) {
			e.SourceUnits = v + " giftPoint"
		}
	case 28:
		if m.ReactMsg.Type != 2 {
			return e, false, nil
		}
		user = m.ReactMsg.UserInfo
		if user.DisplayName == "" && !user.Anonymous && !user.IsAnonymous {
			user = m.ReactMsg.DisplayUser
		}
		e.Kind, e.Text = "like", "点赞"
	default:
		return e, false, nil
	}
	e.RoomID = room
	if anonymous || user.Anonymous || user.IsAnonymous {
		e.AuthorName = "匿名"
	} else {
		if len(user.DisplayName) <= 640 {
			e.AuthorName = strings.TrimSpace(user.DisplayName)
		}
		if n, err := strconv.ParseUint(user.Level.String(), 10, 16); err == nil && n > 0 {
			e.Badges = "Lv." + strconv.FormatUint(n, 10)
		}
	}
	return e, false, nil
}

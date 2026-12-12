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
		if err == chat.ErrEnded {
			return err
		}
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
type live17Visibility struct {
	IsDirty, IsDirtyWord, IsDirtyUser, IsFraud               bool
	Private, IsPrivate, Hidden, IsHidden, Deleted, IsDeleted bool
	IsInvisible, Anonymous, IsAnonymous                      bool
	AnonymousInfo                                            struct{ IsInvisible, IsAnonymous bool }
}

func (p live17Visibility) suppressed() bool {
	return p.IsDirty || p.IsDirtyWord || p.IsDirtyUser || p.IsFraud ||
		p.Private || p.IsPrivate || p.Hidden || p.IsHidden || p.Deleted || p.IsDeleted || p.IsInvisible || p.AnonymousInfo.IsInvisible
}

func (p live17Visibility) masked() bool {
	return p.Anonymous || p.IsAnonymous || p.AnonymousInfo.IsAnonymous
}

type obs17User struct {
	live17Visibility
	DisplayName string
	Level       json.Number
}

type obs17Message struct {
	live17Visibility
	Type       int
	Status     string
	RoomID     json.RawMessage
	CommentMsg struct {
		live17Visibility
		Content     string
		Comment     struct{ Text string }
		SendTime    json.Number
		DisplayUser obs17User
	}
	GiftMsg struct {
		live17Visibility
		GiftID                        string
		GiftPoint, Point, ResultPoint json.Number
		DisplayUser                   obs17User
	}
	ReactMsg struct {
		live17Visibility
		Type                  int
		DisplayUser, UserInfo obs17User
	}
	SubscriberEnterMsg obs17User
	FreshUserEnterMsg  struct {
		live17Visibility
		User obs17User
	}
}

func decodeOBS17(room string, data []byte) (chat.Event, bool, error) {
	var envelope struct {
		Type    string
		Payload json.RawMessage
	}
	var e chat.Event
	if !viewerDocument(data) || json.Unmarshal(data, &envelope) != nil || (envelope.Type != "ably_chat_connected" && envelope.Type != "ably_chat_message") {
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
	if m.Type == 5 {
		return e, false, chat.ErrEnded
	}
	return m.event(room), false, nil
}

func (m obs17Message) event(room string) chat.Event {
	var e chat.Event
	if m.suppressed() {
		return e
	}
	var user obs17User
	anonymous := m.masked()
	switch m.Type {
	case 3, 18:
		c := m.CommentMsg
		if c.suppressed() {
			return e
		}
		user = c.DisplayUser
		anonymous = anonymous || c.masked()
		if m.Type == 3 {
			e.Kind, e.Text = "text", firstNonempty(strings.TrimSpace(c.Content), strings.TrimSpace(c.Comment.Text))
			if e.Text == "" || len(e.Text) > 8192 {
				return chat.Event{}
			}
		} else {
			e.Kind, e.Text = "join", "进入直播间"
		}
		if ts, err := c.SendTime.Int64(); err == nil && ts >= 946684800000 && ts < 4102444800000 {
			e.PublishedAt = time.UnixMilli(ts).UTC()
		}
	case 27:
		user = m.SubscriberEnterMsg
		e.Kind, e.Text = "join", "进入直播间"
	case 64:
		if m.FreshUserEnterMsg.suppressed() {
			return e
		}
		user = m.FreshUserEnterMsg.User
		anonymous = anonymous || m.FreshUserEnterMsg.masked()
		e.Kind, e.Text = "join", "进入直播间"
	case 13, 32:
		gift := m.GiftMsg
		if gift.suppressed() || gift.GiftID == "" || len(gift.GiftID) > 80 || strings.Trim(gift.GiftID, "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789-_") != "" {
			return e
		}
		user = gift.DisplayUser
		anonymous = anonymous || gift.masked()
		e.Kind, e.Text = "gift", "礼物 #"+gift.GiftID
		if m.Type == 32 {
			e.Text = "福袋 #" + gift.GiftID
		}
		// Separate source fields can disagree for lucky bags. A recipient's
		// points are not necessarily the price paid by the sender.
		var units []string
		for _, part := range []struct {
			name  string
			value json.Number
		}{
			{"giftPoint", gift.GiftPoint}, {"point", gift.Point}, {"resultPoint", gift.ResultPoint},
		} {
			if n := part.value.String(); obs17Number(n, 18) {
				units = append(units, n+" "+part.name)
			}
		}
		e.SourceUnits = strings.Join(units, " · ")
	case 28:
		r := m.ReactMsg
		if r.Type != 2 || r.suppressed() || r.UserInfo.suppressed() || r.DisplayUser.suppressed() {
			return e
		}
		anonymous = anonymous || r.masked() || r.DisplayUser.masked() || r.UserInfo.masked()
		user = r.UserInfo
		if user.DisplayName == "" {
			user = r.DisplayUser
		}
		e.Kind, e.Text = "like", "点赞"
	default:
		return e
	}
	if user.suppressed() {
		return chat.Event{}
	}
	e.RoomID = room
	if anonymous || user.masked() {
		e.AuthorName = "匿名"
	} else {
		if len(user.DisplayName) <= 640 {
			e.AuthorName = strings.TrimSpace(user.DisplayName)
		}
		if e.AuthorName == "" && e.Kind == "join" {
			return chat.Event{}
		}
		if n, err := strconv.ParseUint(user.Level.String(), 10, 16); err == nil && n > 0 {
			e.Badges = "Lv." + strconv.FormatUint(n, 10)
		}
	}
	return e
}

package extra

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/coder/websocket"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/chat"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/rooms"
)

const ciGuestSocket = "wss://edge.ivschat.ap-northeast-2.amazonaws.com/"

func CiMeWeb(ctx context.Context, c chat.Config, emit Emit, report Report) error {
	if _, err := rooms.Extra("cime", c.Room); err != nil {
		return protocolError
	}
	prefix := ciOrigin + "/api/app/channels/" + c.Room
	var room struct {
		Code int
		Data struct {
			Slug                     string
			IsLive, IsHide, IsBanned *bool
		}
	}
	if err := request(ctx, prefix, nil, &room); err != nil {
		return err
	}
	r := room.Data
	if room.Code != 200 || r.Slug != c.Room || r.IsHide == nil || *r.IsHide || r.IsBanned == nil || *r.IsBanned || r.IsLive == nil {
		return protocolError
	}
	if !*r.IsLive {
		return chat.ErrWaiting
	}
	var access struct {
		Code int
		Data struct{ Token string }
	}
	if err := request(ctx, prefix+"/chat-token", []byte("{}"), &access); err != nil {
		return err
	}
	token := access.Data.Token
	if access.Code != 200 || token == "" || len(token) > 16384 || strings.Contains(token, ",") || strings.IndexFunc(token, func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) }) >= 0 {
		return protocolError
	}
	return ciGuestChat(ctx, ciGuestSocket, c.Room, token, emit, report)
}

func ciGuestChat(ctx context.Context, address, room, token string, emit Emit, report Report) error {
	start, cancel := context.WithTimeout(ctx, 12*time.Second)
	ws, resp, err := websocket.Dial(start, address, &websocket.DialOptions{
		HTTPClient: client, HTTPHeader: http.Header{"Origin": []string{ciOrigin}}, Subprotocols: []string{token},
	})
	cancel()
	if err != nil {
		if resp != nil && resp.StatusCode >= 400 && resp.StatusCode < 500 {
			return protocolError
		}
		return errors.New("无法连接聊天室")
	}
	defer ws.CloseNow()
	ws.SetReadLimit(512 << 10)
	report("CONNECTED", "")
	return ciReceive(ctx, ws, false, 30*time.Second, func(raw []byte) error { return ciWebPacket(room, raw, emit) })
}

// IVS guests only send WebSocket control frames. The official event
// service uses a JSON heartbeat. Neither path posts chat messages.
func ciReceive(parent context.Context, ws *websocket.Conn, official bool, interval time.Duration, parse func([]byte) error) error {
	ctx, cancel := context.WithCancel(parent)
	done := make(chan struct{})
	defer func() { cancel(); <-done }()
	go func() {
		defer close(done)
		tick := time.NewTicker(interval)
		defer tick.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-tick.C:
				var err error
				if official {
					err = write(ctx, ws, websocket.MessageText, []byte(`{"type":"PING"}`))
				} else {
					child, stop := context.WithTimeout(ctx, 8*time.Second)
					err = ws.Ping(child)
					stop()
				}
				if err != nil {
					cancel()
					return
				}
			}
		}
	}()
	for {
		child, stop := context.WithTimeout(ctx, 2*interval+15*time.Second)
		// IVS can be quiet indefinitely. ws.Ping handles its own timeout;
		// a WebSocket control pong is not a data message.
		readCtx := child
		if !official {
			readCtx = ctx
		}
		kind, b, err := ws.Read(readCtx)
		stop()
		if err != nil {
			if parent.Err() != nil {
				return parent.Err()
			}
			return errors.New("CiMe 聊天连接中断")
		}
		if kind != websocket.MessageText {
			return protocolError
		}
		if err := parse(b); err != nil {
			return err
		}
	}
}

type ciSession struct {
	address, key string
	until        time.Time
	subscribed   []string
}

func (g *CiMeGrant) Read(ctx context.Context, c chat.Config, emit Emit, report Report) error {
	if c.Room != g.room || c.ClientID != g.app {
		return errCiMismatch
	}
	if !g.reading.TryLock() {
		return fmt.Errorf("CiMe 会话已在使用：%w", chat.ErrAction)
	}
	defer g.reading.Unlock()
	if _, err := g.verify(ctx); err != nil {
		return err
	}
	if !time.Now().Before(g.session.until) {
		var info struct{ URL string }
		if err := g.call(ctx, "sessions/auth", nil, &info); err != nil {
			return err
		}
		key, err := ciSocketAddress(info.URL)
		if err != nil {
			return err
		}
		g.session = ciSession{address: info.URL, key: key, until: time.Now().Add(12 * time.Hour)}
	}
	return g.connect(ctx, emit, report)
}

func (g *CiMeGrant) closeSubscriptions() {
	// Best-effort bounded cleanup. Never hold up a disconnect or wait for
	// the full API timeout for each subscription.
	ctx, cancel := context.WithTimeout(context.Background(), 1500*time.Millisecond)
	defer cancel()
	for _, event := range g.session.subscribed {
		_ = g.call(ctx, "sessions/events/unsubscribe/"+event+"?sessionKey="+url.QueryEscape(g.session.key), map[string]string{}, nil)
	}
	g.session = ciSession{}
}

func (g *CiMeGrant) connect(ctx context.Context, emit Emit, report Report) (err error) {
	s := &g.session
	ws, err := dialWithClient(ctx, g.h, s.address, ciOrigin)
	if err != nil {
		if errors.Is(err, protocolError) {
			g.session = ciSession{}
		}
		return err
	}
	defer ws.CloseNow()
	defer func() {
		if ctx.Err() != nil || errors.Is(err, chat.ErrAction) {
			g.closeSubscriptions()
		}
	}()
	// Session state survives the two-hour API Gateway socket limit.
	// Never issue duplicate event subscriptions when only the socket changed.
	for _, spec := range []struct{ event, scope string }{{"chat", "LIVE_CHAT"}, {"donation", "DONATION"}, {"subscription", "SUBSCRIPTION"}} {
		if !g.has(spec.scope) || slices.Contains(s.subscribed, spec.event) {
			continue
		}
		err = g.call(ctx, "sessions/events/subscribe/"+spec.event+"?sessionKey="+url.QueryEscape(s.key), map[string]string{}, nil)
		if err != nil {
			if errors.Is(err, errCiScope) && spec.event != "chat" {
				continue
			}
			return err
		}
		s.subscribed = append(s.subscribed, spec.event)
	}
	detail := ""
	if len(s.subscribed) < 3 {
		detail = "CiMe 已连接，仅接收已授权的事件"
	}
	report("CONNECTED", detail)
	return ciReceive(ctx, ws, true, time.Minute, func(raw []byte) error {
		if !json.Valid(raw) {
			return protocolError
		}
		if e, ok := ciOfficialEvent(g.room, g.channel, raw); ok {
			if e.Kind == "gift" && !slices.Contains(s.subscribed, "donation") || e.Kind == "subscription" && !slices.Contains(s.subscribed, "subscription") {
				return nil
			}
			emit(e)
		}
		return nil
	})
}

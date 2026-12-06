// Package bilibili receives an operator's authorized Live Open Platform events.
package bilibili

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/coder/websocket"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/chat"
)

type session struct {
	api
	gameBeat, wsBeat, deadAfter time.Duration
}

func Run(ctx context.Context, c chat.Config, emit func(chat.Event), state func(string, string)) error {
	id, err := strconv.ParseInt(c.AppID, 10, 64)
	if err != nil || id <= 0 {
		return fmt.Errorf("%w：请填写哔哩哔哩开放平台应用 ID", chat.ErrAction)
	}
	cred := credentials{id, c.Secret("accessKey"), c.Secret("accessSecret"), c.Secret("identityCode")}
	if cred.accessKey == "" || cred.secret == "" || cred.identity == "" {
		return fmt.Errorf("%w：请填写个人获批应用的 Access Key、Access Secret 和主播身份码", chat.ErrAction)
	}
	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	s := session{api{apiBase, client, cred}, 20 * time.Second, 30 * time.Second, 75 * time.Second}
	return s.run(ctx, c.Room, emit, state)
}

func (s session) run(ctx context.Context, room string, emit func(chat.Event), state func(string, string)) (result error) {
	var p project
	if err := s.post(ctx, "start", map[string]any{"app_id": s.cred.appID, "code": s.cred.identity}, &p); err != nil {
		return err
	}
	if p.Game.ID == "" {
		return errors.New("哔哩哔哩未返回项目场次")
	}
	defer func() {
		clean, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		if err := s.post(clean, "end", map[string]any{"app_id": s.cred.appID, "game_id": p.Game.ID}, nil); err != nil {
			slog.Warn("哔哩哔哩项目结束请求未确认")
			result = errors.Join(result, errors.New("哔哩哔哩项目结束请求未确认，请在开放平台检查场次状态"))
		}
	}()
	actualRoom := strconv.FormatInt(p.Anchor.Room, 10)
	if p.Anchor.Room <= 0 || p.WebSocket.Auth == "" || len(p.WebSocket.Links) == 0 {
		return errors.New("哔哩哔哩未返回完整的房间连接信息")
	}
	if room != "" && room != actualRoom {
		return fmt.Errorf("%w：主播身份码与配置的房间号不匹配", chat.ErrAction)
	}
	active, cancel := context.WithCancelCause(ctx)
	var workers sync.WaitGroup
	defer func() { cancel(nil); workers.Wait() }()
	workers.Add(1)
	go func() {
		defer workers.Done()
		t := time.NewTicker(s.gameBeat)
		defer t.Stop()
		for {
			select {
			case <-active.Done():
				return
			case <-t.C:
				if err := s.post(active, "heartbeat", map[string]string{"game_id": p.Game.ID}, nil); err != nil {
					cancel(err)
					return
				}
			}
		}
	}()
	ws, err := s.dial(active, p.WebSocket.Links)
	if err != nil {
		if cause := context.Cause(active); cause != nil {
			return cause
		}
		return err
	}
	defer ws.CloseNow()
	ws.SetReadLimit(maxWire)
	if err = writePacket(active, ws, opAuth, []byte(p.WebSocket.Auth)); err != nil {
		return err
	}
	authenticated := false
	authDeadline := time.Now().Add(10 * time.Second)
	lastBeat := &atomic.Int64{}
	for {
		var readCtx context.Context
		var stop context.CancelFunc
		if authenticated {
			readCtx, stop = context.WithTimeout(active, s.deadAfter)
		} else {
			readCtx, stop = context.WithDeadline(active, authDeadline)
		}
		kind, frame, err := ws.Read(readCtx)
		stop()
		if err != nil {
			if cause := context.Cause(active); cause != nil {
				return cause
			}
			return errors.New("哔哩哔哩弹幕连接中断")
		}
		if kind != websocket.MessageBinary {
			return errFrame
		}
		err = decodeFrame(frame, func(op uint32, body []byte) error {
			switch op {
			case opAuthReply:
				var a struct {
					Code *int `json:"code"`
				}
				if authenticated || json.Unmarshal(body, &a) != nil || a.Code == nil {
					return errFrame
				}
				if *a.Code != 0 {
					return fmt.Errorf("%w：哔哩哔哩弹幕鉴权失败，请检查主播授权", chat.ErrAction)
				}
				if err := writePacket(active, ws, opHeartbeat, []byte("{}")); err != nil {
					return err
				}
				authenticated = true
				lastBeat.Store(time.Now().UnixNano())
				state("CONNECTED", "")
				workers.Add(1)
				go func() { defer workers.Done(); s.keepSocket(active, cancel, ws, lastBeat) }()
			case opHeartbeatReply:
				if authenticated {
					lastBeat.Store(time.Now().UnixNano())
				}
			case opEvent:
				if !authenticated {
					return errFrame
				}
				return handleEvent(body, p.Game.ID, actualRoom, emit)
			}
			return nil
		})
		if err != nil {
			return err
		}
	}
}

func (s session) keepSocket(ctx context.Context, cancel context.CancelCauseFunc, ws *websocket.Conn, last *atomic.Int64) {
	t := time.NewTicker(s.wsBeat)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			if time.Since(time.Unix(0, last.Load())) > s.deadAfter {
				cancel(errors.New("哔哩哔哩弹幕心跳超时"))
				return
			}
			if err := writePacket(ctx, ws, opHeartbeat, []byte("{}")); err != nil {
				cancel(err)
				return
			}
		}
	}
}

func writePacket(ctx context.Context, ws *websocket.Conn, op uint32, body []byte) error {
	deadline, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	if ws.Write(deadline, websocket.MessageBinary, packet(op, body)) != nil {
		return errors.New("哔哩哔哩弹幕连接写入失败")
	}
	return nil
}

func allowedSocket(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "wss" || u.User != nil || u.Fragment != "" {
		return false
	}
	host := strings.ToLower(u.Hostname())
	for _, domain := range []string{"bilibili.com", "biliapi.net", "biliapi.com", "bilivideo.com"} {
		if host == domain || strings.HasSuffix(host, "."+domain) {
			return true
		}
	}
	return false
}

func (s session) dial(ctx context.Context, links []string) (*websocket.Conn, error) {
	for _, link := range links[:min(4, len(links))] {
		if !allowedSocket(link) {
			continue
		}
		deadline, cancel := context.WithTimeout(ctx, 6*time.Second)
		ws, _, err := websocket.Dial(deadline, link, &websocket.DialOptions{HTTPClient: s.client})
		cancel()
		if err == nil {
			return ws, nil
		}
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
	}
	return nil, errors.New("无法连接哔哩哔哩返回的安全弹幕地址")
}

func handleEvent(body []byte, gameID, room string, emit func(chat.Event)) error {
	var msg struct {
		Cmd  string `json:"cmd"`
		Data struct {
			GameID string `json:"game_id"`
			Room   int64  `json:"room_id"`
			User   string `json:"uname"`
			OpenID string `json:"open_id"`
			Text   string `json:"msg"`
			ID     string `json:"msg_id"`
			Time   int64  `json:"timestamp"`
		} `json:"data"`
	}
	if json.Unmarshal(body, &msg) != nil {
		return errFrame
	}
	d := msg.Data
	if d.Room != 0 && strconv.FormatInt(d.Room, 10) != room {
		return nil
	}
	switch msg.Cmd {
	case "LIVE_OPEN_PLATFORM_INTERACTION_END":
		if d.GameID == gameID {
			return fmt.Errorf("%w：哔哩哔哩已结束本次互动场次", chat.ErrEnded)
		}
	case "LIVE_OPEN_PLATFORM_LIVE_END":
		return fmt.Errorf("%w：哔哩哔哩直播已结束", chat.ErrEnded)
	case "LIVE_OPEN_PLATFORM_DM":
		if d.Text == "" {
			return nil
		}
		e := chat.Event{Platform: "bilibili", Kind: "message", RoomID: room, EventID: d.ID, AuthorID: d.OpenID, AuthorName: d.User, Text: d.Text, ReceivedAt: time.Now().UTC()}
		if d.Time > 0 && d.Time <= 253402300799 {
			e.PublishedAt = time.Unix(d.Time, 0).UTC()
		}
		emit(e)
	}
	return nil
}

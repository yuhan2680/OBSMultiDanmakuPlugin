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
	return s.runProject(ctx, c.Room, emit, state, c.Project)
}

func (s session) run(ctx context.Context, room string, emit func(chat.Event), state func(string, string)) (result error) {
	return s.runProject(ctx, room, emit, state, nil)
}

func (s session) runProject(ctx context.Context, room string, emit func(chat.Event), state func(string, string), projectStep func(chat.ProjectStep)) (result error) {
	if projectStep == nil {
		projectStep = func(chat.ProjectStep) {}
	}
	var p project
	var data json.RawMessage
	if err := s.post(ctx, "start", map[string]any{"app_id": s.cred.appID, "code": s.cred.identity}, &data); err != nil {
		if errors.Is(err, errStartUnknown) {
			projectStep(chat.ProjectStartUnconfirmed)
		}
		return err
	}
	// Read the project ID independently so bad chat metadata cannot
	// prevent cleanup after a successful start.
	var header struct {
		Game struct {
			ID string `json:"game_id"`
		} `json:"game_info"`
	}
	if json.Unmarshal(data, &header) != nil || strings.TrimSpace(header.Game.ID) == "" {
		projectStep(chat.ProjectStartUnconfirmed)
		return fmt.Errorf("哔哩哔哩未返回有效场次编号，请在开放平台检查场次状态：%w", chat.ErrAction)
	}
	projectStep(chat.ProjectStarted)
	defer func() {
		clean, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		if err := s.post(clean, "end", map[string]any{"app_id": s.cred.appID, "game_id": header.Game.ID}, nil); err != nil {
			projectStep(chat.ProjectUnconfirmed)
			slog.Warn("哔哩哔哩项目结束请求未确认")
			// A previous transport or end-of-live error must not cause
			// an automatic start while the old project's state is unknown.
			result = fmt.Errorf("哔哩哔哩项目结束请求未确认，请在开放平台检查场次状态：%w", chat.ErrAction)
		} else {
			projectStep(chat.ProjectEnded)
		}
	}()
	if json.Unmarshal(data, &p) != nil || p.Game.ID != header.Game.ID {
		return fmt.Errorf("哔哩哔哩项目响应无效：%w", chat.ErrAction)
	}
	actualRoom := strconv.FormatInt(p.Anchor.Room, 10)
	if p.Anchor.Room <= 0 || p.WebSocket.Auth == "" || len(p.WebSocket.Links) == 0 {
		return errors.New("哔哩哔哩未返回完整的房间连接信息")
	}
	if room != "" && room != actualRoom {
		return fmt.Errorf("%w：主播身份码返回的真实房间号与设置不一致。请填写实际长房间号，或留空以使用身份码授权的房间", chat.ErrAction)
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
				projectStep(chat.ProjectHeartbeat)
			}
		}
	}()
	return s.receive(active, p.WebSocket.Links, []byte(p.WebSocket.Auth), func(body []byte) error { return handleEvent(body, p.Game.ID, actualRoom, emit) }, state)
}

func (s session) receive(ctx context.Context, links []string, auth []byte, event func([]byte) error, state func(string, string)) error {
	active, cancel := context.WithCancelCause(ctx)
	var workers sync.WaitGroup
	defer func() { cancel(nil); workers.Wait() }()
	ws, err := s.dial(active, links)
	if err != nil {
		if cause := context.Cause(active); cause != nil {
			return cause
		}
		return err
	}
	defer ws.CloseNow()
	ws.SetReadLimit(maxWire)
	if err = writePacket(active, ws, opAuth, auth); err != nil {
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
				return event(body)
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
		ws, response, err := websocket.Dial(deadline, link, &websocket.DialOptions{HTTPClient: s.client})
		cancel()
		if err == nil {
			return ws, nil
		}
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if response != nil && response.StatusCode >= 300 && response.StatusCode < 500 {
			return nil, fmt.Errorf("弹幕节点拒绝了连接（HTTP %d），请检查凭据与平台授权：%w", response.StatusCode, chat.ErrAction)
		}
	}
	return nil, errors.New("无法连接哔哩哔哩返回的安全弹幕地址")
}

func handleEvent(body []byte, gameID, room string, emit func(chat.Event)) error {
	var envelope struct {
		Cmd  string
		Data json.RawMessage
	}
	if json.Unmarshal(body, &envelope) != nil {
		return errFrame
	}
	switch envelope.Cmd {
	case "LIVE_OPEN_PLATFORM_DM", "LIVE_OPEN_PLATFORM_SEND_GIFT", "LIVE_OPEN_PLATFORM_SUPER_CHAT", "LIVE_OPEN_PLATFORM_SUPER_CHAT_DEL",
		"LIVE_OPEN_PLATFORM_GUARD", "LIVE_OPEN_PLATFORM_LIKE", "LIVE_OPEN_PLATFORM_LIVE_ROOM_ENTER", "LIVE_OPEN_PLATFORM_LIVE_START", "LIVE_OPEN_PLATFORM_LIVE_END", "LIVE_OPEN_PLATFORM_INTERACTION_END":
	default:
		return nil
	}
	var d struct {
		GameID string `json:"game_id"`
		Room   int64  `json:"room_id"`
		User   string `json:"uname"`
		OpenID string `json:"open_id"`
		Text   string `json:"msg"`
		ID     string `json:"msg_id"`
		Time   int64  `json:"timestamp"`
		openGift
		Reply      string `json:"reply_uname"`
		Glory      int    `json:"glory_level"`
		Message    string
		MessageID  int64   `json:"message_id"`
		MessageIDs []int64 `json:"message_ids"`
		RMB        int64
		Guard      int             `json:"guard_level"`
		Count      int64           `json:"guard_num"`
		Unit       string          `json:"guard_unit"`
		LikeText   string          `json:"like_text"`
		Likes      int64           `json:"like_count"`
		MedalName  string          `json:"fans_medal_name"`
		MedalLevel int             `json:"fans_medal_level"`
		WearsMedal bool            `json:"fans_medal_wearing_status"`
		DMType     int             `json:"dm_type"`
		EmojiImage json.RawMessage `json:"emoji_img_url"`
		Admin      int             `json:"is_admin"`
		UserInfo   struct {
			Name   string `json:"uname"`
			OpenID string `json:"open_id"`
		} `json:"user_info"`
	}
	if json.Unmarshal(envelope.Data, &d) != nil {
		return errFrame
	}
	if (d.Room != 0 && strconv.FormatInt(d.Room, 10) != room) || (d.GameID != "" && d.GameID != gameID) {
		return nil
	}
	e := chat.Event{Platform: "bilibili", RoomID: room, EventID: d.ID, AuthorID: d.OpenID, AuthorName: d.User, ReceivedAt: time.Now().UTC()}
	if d.WearsMedal {
		e.Badges = medal(d.MedalName, d.MedalLevel)
	}
	addGuard(&e, d.Guard)
	if d.Admin == 1 {
		e.Badges = joinBadges(e.Badges, "房管")
	}
	e.PublishedAt = webStamp(d.Time)
	switch envelope.Cmd {
	case "LIVE_OPEN_PLATFORM_INTERACTION_END":
		if d.GameID == gameID {
			return fmt.Errorf("%w：哔哩哔哩已结束本次互动场次", chat.ErrEnded)
		}
		return nil
	case "LIVE_OPEN_PLATFORM_LIVE_END":
		return fmt.Errorf("%w：哔哩哔哩直播已结束", chat.ErrEnded)
	case "LIVE_OPEN_PLATFORM_LIVE_START":
		e.Kind = "stream_start"
		e.Text = "直播已开始"
	case "LIVE_OPEN_PLATFORM_DM":
		e.Kind = "text"
		e.Text = withReply(d.Text, d.Reply)
		if d.Glory > 0 {
			e.Badges = joinBadges(e.Badges, "荣耀 "+strconv.Itoa(d.Glory)+"级")
		}
		if d.DMType == 1 {
			e.Emotes = d.Text
			noteIcon(&e, d.Text, d.EmojiImage)
		}
	case "LIVE_OPEN_PLATFORM_LIKE":
		e.Kind = "like"
		e.Text = d.LikeText
		if e.Text == "" {
			e.Text = "点赞"
		}
		if d.Likes > 0 {
			e.SourceUnits = strconv.FormatInt(d.Likes, 10) + " 次"
		}
	case "LIVE_OPEN_PLATFORM_LIVE_ROOM_ENTER":
		e.Kind = "join"
		e.Text = "进入直播间"
	case "LIVE_OPEN_PLATFORM_SEND_GIFT":
		if !d.openGift.fill(&e) {
			return nil
		}
	case "LIVE_OPEN_PLATFORM_SUPER_CHAT":
		e.Kind = "super_chat"
		e.Text = d.Message
		if d.MessageID > 0 {
			e.EventID = "sc:" + strconv.FormatInt(d.MessageID, 10)
		}
		if d.RMB > 0 {
			e.Amount = &chat.Money{Decimal: strconv.FormatInt(d.RMB, 10), Currency: "CNY"}
		}
	case "LIVE_OPEN_PLATFORM_GUARD":
		e.Kind = "membership"
		e.Text = guardName(d.Guard)
		e.AuthorID, e.AuthorName = d.UserInfo.OpenID, d.UserInfo.Name
		e.SourceUnits = guardUnits(d.Count, d.Unit, d.Price)
	case "LIVE_OPEN_PLATFORM_SUPER_CHAT_DEL":
		for _, id := range d.MessageIDs[:min(256, len(d.MessageIDs))] {
			if id <= 0 {
				continue
			}
			e.Kind = "deletion"
			e.Text = "醒目留言已撤回"
			e.RelatedID = "sc:" + strconv.FormatInt(id, 10)
			if d.ID != "" {
				e.EventID = d.ID + ":" + strconv.FormatInt(id, 10)
			}
			emit(e)
		}
		return nil
	}
	if e.Text != "" {
		emit(e)
	}
	return nil
}

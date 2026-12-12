package extra

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/coder/websocket"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/chat"
)

var (
	err17Web          = fmt.Errorf("请核对 17LIVE 公开房间和本场书面许可：%w", chat.ErrAction)
	err17Disconnected = fmt.Errorf("17LIVE 访客连接中断，请重新核对本场直播：%w", chat.ErrAction)
	token17           = regexp.MustCompile(`^[a-zA-Z0-9._~+/=-]+$`)
)

const api17Base = "https://api-dsa.17app.co/api/v1/"

type session17 struct {
	room, owner string
	begin       int64
}

// The room number identifies the broadcaster, not the broadcast.
// Never use a playback URL or attach to a paid, army-only or gated room.
func check17(ctx context.Context, room string) (session17, error) {
	var live struct {
		LiveStreamID                                                  json.RawMessage
		UserID                                                        string
		BeginTime                                                     int64
		Status                                                        *int
		Private, IsPrivate, IsLocked, IsAdult, IsRestricted, IsHidden json.RawMessage
		PremiumType                                                   json.RawMessage
		PremiumContent                                                *struct {
			PremiumType json.RawMessage
			IsLocked    json.RawMessage
		}
		UserInfo struct {
			RoomID json.RawMessage
			UserID string
		}
	}
	if !obs17Number(room, 12) {
		return session17{}, err17Web
	}
	if err := request17(ctx, "lives/"+room, nil, &live); err != nil {
		return session17{}, err
	}
	if live.Status == nil || stringOrUint(live.LiveStreamID) != room || stringOrUint(live.UserInfo.RoomID) != room || strings.TrimSpace(live.UserID) == "" || live.UserID != live.UserInfo.UserID || len(live.UserID) > 128 {
		return session17{}, err17Web
	}
	if *live.Status == 0 {
		return session17{}, chat.ErrEnded
	}
	if *live.Status != 2 || live.BeginTime < 946684800 || live.BeginTime > time.Now().Add(2*time.Minute).Unix() ||
		viewerFlag(live.IsPrivate) || viewerFlag(live.Private) || viewerFlag(live.IsLocked) || viewerFlag(live.IsAdult) || viewerFlag(live.IsRestricted) || viewerFlag(live.IsHidden) || viewerFlag(live.PremiumType) {
		return session17{}, err17Web
	}
	if p := live.PremiumContent; p != nil && (string(p.PremiumType) != "0" || viewerFlag(p.IsLocked)) {
		return session17{}, err17Web
	}
	return session17{room, live.UserID, live.BeginTime}, nil
}

func request17(ctx context.Context, path string, body []byte, dst any) error {
	err := requestWithDecoder(ctx, api17Base+path, body, func(raw []byte) error {
		if !viewerDocument(raw) {
			return protocolError
		}
		return json.Unmarshal(raw, dst)
	})
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if err != nil {
		return err17Web
	}
	return nil
}

// Ask only for a guest session. No credentials, cookies, identity fields,
// search results or account APIs participate in this connection.
func guest17(ctx context.Context) (string, error) {
	var grant struct {
		Provider int
		Token    string
	}
	if err := request17(ctx, "messenger/auth", []byte("{}"), &grant); err != nil {
		return "", err
	}
	if grant.Provider != 1 || len(grant.Token) > 4096 || !token17.MatchString(grant.Token) {
		return "", err17Web
	}
	return grant.Token, nil
}

func Live17Web(ctx context.Context, c chat.Config, emit Emit, report Report) error {
	return run17(ctx, c, emit, report, 20*time.Second)
}

func run17(ctx context.Context, c chat.Config, emit Emit, report Report, period time.Duration) error {
	if !c.DirectReadApproved || c.Mode != "web" || c.ClientID != "" || c.Secret != nil || c.OptionalSecret != nil || c.Dock != (chat.DockPorts{}) {
		return err17Web
	}
	s, err := check17(ctx, c.Room)
	if err != nil {
		return err
	}
	token, err := guest17(ctx)
	if err != nil {
		return err
	}
	endpoint := "wss://17media.realtime.ably.net/?format=json&heartbeats=true&v=3&access_token=" + url.QueryEscape(token)
	opening, cancel := context.WithTimeout(ctx, 10*time.Second)
	ws, resp, err := websocket.Dial(opening, endpoint, &websocket.DialOptions{HTTPClient: client, HTTPHeader: http.Header{"Origin": {"https://17.live"}}})
	cancel()
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if resp != nil && resp.StatusCode >= 300 && resp.StatusCode < 500 {
			return err17Web
		}
		return err17Disconnected
	}
	defer ws.CloseNow()
	ws.SetReadLimit(1 << 20)
	return s.run(ctx, ws, emit, report, period)
}

func (s session17) run(ctx context.Context, ws *websocket.Conn, emit Emit, report Report, period time.Duration) error {
	// Ably CONNECTED / ATTACH / ATTACHED precedes any messages. Bound
	// the entire join phase, including irrelevant frames and heartbeats.
	join, stop := context.WithTimeout(ctx, 12*time.Second)
	defer stop()
	connected, attached := false, false
	var renewed time.Time
	next := time.Now().Add(period)
	for {
		parent := ctx
		if !attached {
			parent = join
		}
		wait, finish := context.WithTimeout(parent, 35*time.Second)
		kind, data, err := ws.Read(wait)
		finish()
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if err != nil {
			return err17Disconnected
		}
		if kind != websocket.MessageText || !viewerDocument(data) {
			return protocolError
		}
		var f frame17
		if json.Unmarshal(data, &f) != nil || f.Action == nil || viewerFlag(f.Error) {
			return err17Web
		}
		if !time.Now().Before(next) {
			current, err := check17(ctx, s.room)
			if err != nil {
				return err
			}
			if current != s {
				return chat.ErrEnded
			}
			next = time.Now().Add(period)
		}
		if f.Channel != "" && f.Channel != s.room {
			continue
		}
		switch *f.Action {
		case 0: // server heartbeat
		case 4: // connected, including a token refresh acknowledgement
			if connected {
				continue
			}
			if f.Channel != "" {
				return protocolError
			}
			b, _ := json.Marshal(map[string]any{"action": 10, "channel": s.room})
			if write(join, ws, websocket.MessageText, b) != nil {
				return err17Disconnected
			}
			connected = true
		case 11:
			if !connected || f.Channel != s.room || attached {
				return err17Web
			}
			attached = true
			stop()
			report("CONNECTED", "")
		case 5, 6, 7, 8, 9, 12, 13:
			return err17Disconnected
		case 15:
			if !attached || f.Channel != s.room {
				return err17Web
			}
			if err := s.deliver(f, emit); err != nil {
				return err
			}
		case 17: // one renewal per server request, no loop on refusal
			if !attached || f.Channel != "" || time.Since(renewed) < time.Minute {
				return err17Web
			}
			token, err := guest17(ctx)
			if err != nil {
				return err
			}
			b, _ := json.Marshal(map[string]any{"action": 17, "auth": map[string]string{"accessToken": token}})
			if write(ctx, ws, websocket.MessageText, b) != nil {
				return err17Disconnected
			}
			renewed = time.Now()
		}
	}
}

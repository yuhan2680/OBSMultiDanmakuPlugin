package twitch

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/chat"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/platform/oauth"
)

type api struct {
	clientID           string
	source             *oauth.Source
	helix, validateURL string
}

func (a *api) request(ctx context.Context, method, path string, body []byte, out any) error {
	t, err := a.source.Token()
	if err != nil {
		return err
	}
	for attempt := 0; attempt < 2; attempt++ {
		req, err := http.NewRequestWithContext(ctx, method, path, bytes.NewReader(body))
		if err != nil {
			return errors.New("无法创建 Twitch 请求")
		}
		req.Header.Set("Client-Id", a.clientID)
		req.Header.Set("Authorization", "Bearer "+t.AccessToken)
		if body != nil {
			req.Header.Set("Content-Type", "application/json")
		}
		res, err := oauth.HTTP.Do(req)
		if err != nil {
			return errors.New("暂时无法连接 Twitch API")
		}
		if res.StatusCode >= 200 && res.StatusCode < 300 {
			if out != nil {
				err = json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(out)
			}
			res.Body.Close()
			if err != nil {
				return errors.New("Twitch API 响应无效")
			}
			return nil
		}
		res.Body.Close()
		switch res.StatusCode {
		case 401:
			if attempt == 0 {
				t, err = a.source.Refresh(t.AccessToken)
				if err != nil {
					return err
				}
				continue
			}
			return fmt.Errorf("Twitch 授权已失效，请重新授权：%w", chat.ErrAction)
		case 400, 403, 404:
			return fmt.Errorf("Twitch 拒绝请求，请检查应用类型、频道和聊天权限：%w", chat.ErrAction)
		case 429:
			reset, _ := strconv.ParseInt(res.Header.Get("Ratelimit-Reset"), 10, 64)
			delay := max(time.Second, time.Until(time.Unix(reset, 0)))
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(delay):
			}
			return fmt.Errorf("Twitch 请求受限，正在重试：%w", chat.ErrLimited)
		default:
			return errors.New("Twitch API 暂时不可用")
		}
	}
	return errors.New("Twitch API 暂时不可用")
}

type user struct{ ID, Login string }

func (a *api) owner(ctx context.Context, room string) (user, error) {
	var v struct {
		ClientID string `json:"client_id"`
		UserID   string `json:"user_id"`
		Scopes   []string
	}
	if err := a.request(ctx, http.MethodGet, a.validateURL, nil, &v); err != nil {
		return user{}, err
	}
	if v.ClientID != a.clientID || v.UserID == "" || !slices.Contains(v.Scopes, chatScope) {
		return user{}, fmt.Errorf("请用已配置的 Public 应用授权读取 Twitch 聊天：%w", chat.ErrAction)
	}
	var users struct{ Data []user }
	if err := a.request(ctx, http.MethodGet, a.helix+"/users", nil, &users); err != nil {
		return user{}, err
	}
	if len(users.Data) != 1 || users.Data[0].ID != v.UserID {
		return user{}, fmt.Errorf("无法确认 Twitch 频道所有者：%w", chat.ErrAction)
	}
	u := users.Data[0]
	room = strings.TrimSpace(room)
	if room != "" && room != u.ID && !strings.EqualFold(room, u.Login) {
		return user{}, fmt.Errorf("频道与授权账户不一致，请填写自己的 Twitch 登录名或用户 ID：%w", chat.ErrAction)
	}
	return u, nil
}

type subscription struct {
	Type      string `json:"type"`
	Version   string `json:"version"`
	Condition struct {
		Broadcaster string `json:"broadcaster_user_id"`
		User        string `json:"user_id"`
	} `json:"condition"`
	Transport struct {
		Method    string `json:"method"`
		SessionID string `json:"session_id"`
	} `json:"transport"`
}

func (a *api) subscribe(ctx context.Context, userID, session string) error {
	s := subscription{Type: "channel.chat.message", Version: "1"}
	s.Condition.Broadcaster = userID
	s.Condition.User = userID
	s.Transport.Method = "websocket"
	s.Transport.SessionID = session
	b, err := json.Marshal(s)
	if err != nil {
		return errors.New("无法创建聊天订阅")
	}
	return a.request(ctx, http.MethodPost, a.helix+"/eventsub/subscriptions", b, nil)
}

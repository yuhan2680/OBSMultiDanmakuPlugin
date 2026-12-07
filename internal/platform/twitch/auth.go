package twitch

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/chat"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/platform/oauth"
	"golang.org/x/oauth2"
)

const idAPI = "https://id.twitch.tv/oauth2"
const chatScope = "user:read:chat"

func scopeFor(c chat.Config) string {
	if c.Mode == "irc" {
		return "chat:read"
	}
	return chatScope
}

func scopes(c chat.Config) []string {
	v := []string{scopeFor(c)}
	if c.SendEnabled {
		v = append(v, "user:write:chat")
	}
	if c.IngestAccess {
		v = append(v, "channel:read:stream_key")
	}
	return v
}
func config(c chat.Config) oauth2.Config {
	return oauth2.Config{ClientID: c.ClientID, Scopes: scopes(c), Endpoint: oauth2.Endpoint{AuthURL: idAPI + "/authorize", TokenURL: idAPI + "/token", AuthStyle: oauth2.AuthStyleInParams}}
}

func Authorize(ctx context.Context, c chat.Config, redirect string, launch func(string) error, callbacks <-chan chat.Callback) error {
	conf := config(c)
	conf.RedirectURL = redirect
	return oauth.Authorize(ctx, c, conf, launch, callbacks)
}

func Revoke(ctx context.Context, c chat.Config) error {
	// Twitch revokes access tokens. Renew an expired access token first.
	if c.Secret("token") != "" {
		source := oauth.Source{Ctx: ctx, Settings: c, Config: config(c)}
		if _, err := source.Token(); err != nil {
			return err
		}
	}
	return oauth.Revoke(ctx, c, idAPI+"/revoke", false)
}

type deviceResponse struct {
	DeviceCode string `json:"device_code"`
	UserCode   string `json:"user_code"`
	Interval   int    `json:"interval"`
	ExpiresIn  int    `json:"expires_in"`
	Verify     string `json:"verification_uri"`
	Access     string `json:"access_token"`
	Refresh    string `json:"refresh_token"`
	Message    string `json:"message"`
}

func devicePost(ctx context.Context, path string, form url.Values) (deviceResponse, int, error) {
	var v deviceResponse
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, idAPI+path, strings.NewReader(form.Encode()))
	if err != nil {
		return v, 0, errors.New("无法创建 Twitch 授权请求")
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := oauth.HTTP.Do(req)
	if err != nil {
		return v, 0, errors.New("暂时无法连接 Twitch 授权服务")
	}
	defer resp.Body.Close()
	err = json.NewDecoder(io.LimitReader(resp.Body, 32768)).Decode(&v)
	if err != nil {
		return v, resp.StatusCode, errors.New("Twitch 授权服务响应无效")
	}
	return v, resp.StatusCode, nil
}

func AuthorizeDevice(ctx context.Context, c chat.Config, _ string, launch func(string) error, _ <-chan chat.Callback) error {
	if c.ClientID == "" {
		return fmt.Errorf("请先填写 Twitch Public Client ID：%w", chat.ErrAction)
	}
	form := url.Values{"client_id": {c.ClientID}, "scopes": {strings.Join(scopes(c), " ")}}
	d, status, err := devicePost(ctx, "/device", form)
	if err != nil {
		return err
	}
	link, err := url.Parse(d.Verify)
	if status != 200 || err != nil || link.Scheme != "https" || link.Host != "www.twitch.tv" || link.User != nil || link.Path != "/activate" || d.DeviceCode == "" || d.ExpiresIn <= 0 {
		return fmt.Errorf("Twitch 拒绝设备授权，请检查 Public Client ID：%w", chat.ErrAction)
	}
	// Twitch documents the activation link with the user-facing code in its
	// query. Some responses supply this code only in the separate field.
	if q := link.Query(); q.Get("device-code") == "" && d.UserCode != "" {
		q.Set("device-code", d.UserCode)
		link.RawQuery = q.Encode()
	}
	if err = launch(link.String()); err != nil {
		return errors.New("无法打开 Twitch 设备授权页面")
	}
	ctx, cancel := context.WithTimeout(ctx, time.Duration(min(d.ExpiresIn, 1800))*time.Second)
	defer cancel()
	form.Set("grant_type", "urn:ietf:params:oauth:grant-type:device_code")
	form.Set("device_code", d.DeviceCode)
	interval := time.Duration(max(5, min(1800, d.Interval))) * time.Second
	for {
		select {
		case <-ctx.Done():
			return errors.New("设备授权已取消或超时")
		case <-time.After(interval):
		}
		v, code, err := devicePost(ctx, "/token", form)
		if err != nil {
			return err
		}
		if code == 200 && v.Access != "" && v.Refresh != "" {
			return oauth.StoreGrant(c, &oauth2.Token{AccessToken: v.Access, TokenType: "Bearer", RefreshToken: v.Refresh, Expiry: time.Now().Add(time.Duration(v.ExpiresIn) * time.Second)})
		}
		if code == 429 || v.Message == "slow_down" {
			interval += 5 * time.Second
			continue
		}
		if code != 400 || v.Message != "authorization_pending" {
			return fmt.Errorf("设备授权已失效，请重新授权：%w", chat.ErrAction)
		}
	}
}

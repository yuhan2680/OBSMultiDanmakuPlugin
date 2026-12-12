package extra

import (
	"bytes"
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
	"unicode"

	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/chat"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/config"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/media"
)

const czAPI = "https://openapi.chzzk.naver.com"

type ChzzkGrant struct {
	app, room, token string
	expires          time.Time
	client           *http.Client
}

func (g *ChzzkGrant) ExpiresAt() time.Time { return g.expires }

var errCzGrant = fmt.Errorf("CHZZK 未授权所需权限，请核对应用和主播账号：%w", chat.ErrAction)
var errCzScope = fmt.Errorf("CHZZK 未授予该项权限，请核对应用范围：%w", chat.ErrAction)
var errCzMismatch = fmt.Errorf("CHZZK 授权频道与当前直播间不一致：%w", chat.ErrAction)

func AuthorizeChzzk(ctx context.Context, app, secret, room, redirect string, open func(string) error, replies <-chan chat.Callback) (*ChzzkGrant, error) {
	return authorizeCZ(ctx, client, app, secret, room, redirect, open, replies)
}

func authorizeCZ(ctx context.Context, h *http.Client, app, secret, room, redirect string, open func(string) error, replies <-chan chat.Callback) (*ChzzkGrant, error) {
	if !chzzkChannel.MatchString(room) || app == "" || secret == "" || open == nil {
		return nil, errCzGrant
	}
	state := config.Random()
	params := url.Values{"clientId": {app}, "redirectUri": {redirect}, "state": {state}}
	if err := open(chzzkOrigin + "/account-interlock?" + params.Encode()); err != nil {
		return nil, fmt.Errorf("无法在系统浏览器中打开授权页：%w", chat.ErrAction)
	}
	var cb chat.Callback
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case cb = <-replies:
	}
	if cb.Code == "" || subtle.ConstantTimeCompare([]byte(cb.State), []byte(state)) != 1 {
		return nil, errCzGrant
	}
	g := &ChzzkGrant{app: app, room: room, client: h}
	payload := map[string]string{
		"grantType": "authorization_code", "clientId": app, "clientSecret": secret, "code": cb.Code, "state": state,
	}
	var grant struct {
		AccessToken, TokenType string
		ExpiresIn              json.Number
	}
	if err := g.call(ctx, "/auth/v1/token", payload, &grant); err != nil {
		return nil, err
	}
	seconds, err := grant.ExpiresIn.Int64()
	if err != nil || seconds <= 0 || seconds > 1<<31-1 || !strings.EqualFold(grant.TokenType, "Bearer") || grant.AccessToken == "" || len(grant.AccessToken) > 8192 ||
		strings.IndexFunc(grant.AccessToken, func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) }) >= 0 {
		return nil, errCzGrant
	}
	g.token = grant.AccessToken
	g.expires = time.Now().Add(time.Duration(seconds) * time.Second)
	if err := g.verify(ctx); err != nil {
		return nil, err
	}
	return g, nil
}

// Only fixed HTTPS endpoints receive the bearer token. In particular the
// session socket receives only its own short-lived auth parameter.
func (g *ChzzkGrant) call(ctx context.Context, path string, post map[string]string, out any) error {
	var body io.Reader
	method := http.MethodGet
	if post != nil {
		method = http.MethodPost
		if len(post) > 0 {
			raw, err := json.Marshal(post)
			if err != nil {
				return protocolError
			}
			body = bytes.NewReader(raw)
		}
	}
	req, err := http.NewRequestWithContext(ctx, method, czAPI+path, body)
	if err != nil {
		return protocolError
	}
	req.Header.Set("Accept", "application/json")
	if post != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if path != "/auth/v1/token" {
		if g.token == "" || !g.expires.After(time.Now()) {
			return chat.ErrCreatorInvalid
		}
		req.Header.Set("Authorization", "Bearer "+g.token)
	}
	res, err := g.client.Do(req)
	if err != nil {
		return errors.New("暂时无法连接 CHZZK 官方接口")
	}
	defer res.Body.Close()
	const limit = 512 << 10
	raw, err := io.ReadAll(io.LimitReader(res.Body, limit+1))
	if err != nil || len(raw) > limit {
		return protocolError
	}
	code := res.StatusCode
	var envelope struct {
		Code    int
		Content json.RawMessage
	}
	if code >= 200 && code < 300 {
		if len(bytes.TrimSpace(raw)) == 0 && out == nil {
			return nil
		}
		if json.Unmarshal(raw, &envelope) != nil {
			return protocolError
		}
		code = envelope.Code
	}
	switch code {
	case http.StatusOK, http.StatusNoContent:
		if out == nil {
			return nil
		}
		if len(envelope.Content) == 0 || bytes.Equal(envelope.Content, []byte("null")) || json.Unmarshal(envelope.Content, out) != nil {
			return protocolError
		}
		return nil
	case http.StatusForbidden:
		return errCzScope
	case http.StatusUnauthorized:
		if g.token != "" {
			return chat.ErrCreatorInvalid
		}
		return errCzGrant
	case http.StatusBadRequest:
		return errCzGrant
	case http.StatusTooManyRequests:
		return fmt.Errorf("CHZZK 请求过于频繁，请稍后重试：%w", chat.ErrAction)
	}
	if code >= 500 {
		return errors.New("CHZZK 官方接口暂时不可用")
	}
	return protocolError
}

func (g *ChzzkGrant) verify(ctx context.Context) error {
	var user struct{ ChannelID string }
	if err := g.call(ctx, "/open/v1/users/me", nil, &user); err != nil {
		return err
	}
	if user.ChannelID != g.room || !chzzkChannel.MatchString(user.ChannelID) {
		return errCzMismatch
	}
	return nil
}
func (g *ChzzkGrant) Ingest(ctx context.Context) (string, string, error) {
	if err := g.verify(ctx); err != nil {
		return "", "", err
	}
	var result struct{ StreamKey string }
	if err := g.call(ctx, "/open/v1/streams/key", nil, &result); err != nil {
		return "", "", err
	}
	if result.StreamKey == "" || len(result.StreamKey) > 4096 || strings.ContainsAny(result.StreamKey, "#?\\/") ||
		strings.IndexFunc(result.StreamKey, func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) }) >= 0 {
		return "", "", protocolError
	}
	return media.ChzzkServer, result.StreamKey, nil
}

var czServer = regexp.MustCompile(`^ssio[0-9]{1,4}\.nchat\.naver\.com$`)

func czSocketAddress(raw string) (string, error) {
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "https" && u.Scheme != "wss") || u.User != nil || !czServer.MatchString(u.Hostname()) ||
		(u.Port() != "" && u.Port() != "443") || u.Fragment != "" || (u.Path != "" && u.Path != "/") || u.RawPath != "" {
		return "", protocolError
	}
	q, err := url.ParseQuery(u.RawQuery)
	if err != nil || len(q) != 1 || len(q["auth"]) != 1 || q.Get("auth") == "" || len(q.Get("auth")) > 4096 {
		return "", protocolError
	}
	u.Scheme, u.Path = "wss", "/socket.io/"
	q.Set("EIO", "3")
	q.Set("transport", "websocket")
	u.RawQuery = q.Encode()
	return u.String(), nil
}

func (g *ChzzkGrant) Read(ctx context.Context, c chat.Config, emit Emit, report Report) error {
	if c.Room != g.room || c.ClientID != g.app {
		return errCzMismatch
	}
	if err := g.verify(ctx); err != nil {
		return err
	}
	var session struct{ URL string }
	if err := g.call(ctx, "/open/v1/sessions/auth", nil, &session); err != nil {
		return err
	}
	address, err := czSocketAddress(session.URL)
	if err != nil {
		return err
	}
	return g.chat(ctx, address, emit, report)
}

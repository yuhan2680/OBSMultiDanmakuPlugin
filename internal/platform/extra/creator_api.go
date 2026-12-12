package extra

import (
	"bytes"
	"context"
	"crypto/subtle"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
	"unicode"

	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/chat"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/config"
)

// CiMe and CHZZK have distinct grants and socket protocols but use the
// same authorization-code request fields and JSON response envelope.
// These endpoints come only from the compiled-in provider declarations.
type creatorProvider struct {
	name, authorization, base string
	sendState                 bool
	grantError, scopeError    error
}
type creatorToken struct {
	AccessToken, TokenType, Scope string
	ExpiresIn                     json.Number
	expires                       time.Time
}

func (api creatorProvider) authorize(ctx context.Context, h *http.Client, app, secret, redirect string, open func(string) error, replies <-chan chat.Callback) (*creatorToken, error) {
	if app == "" || secret == "" || open == nil {
		return nil, api.grantError
	}
	state := config.Random()
	params := url.Values{"clientId": {app}, "redirectUri": {redirect}, "state": {state}}
	if err := open(api.authorization + "?" + params.Encode()); err != nil {
		return nil, fmt.Errorf("无法在系统浏览器中打开授权页：%w", chat.ErrAction)
	}
	var cb chat.Callback
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case cb = <-replies:
	}
	if cb.Code == "" || len(cb.Code) > 4096 || subtle.ConstantTimeCompare([]byte(cb.State), []byte(state)) != 1 {
		return nil, api.grantError
	}
	payload := map[string]string{
		"grantType": "authorization_code", "clientId": app, "clientSecret": secret, "code": cb.Code,
	}
	if api.sendState {
		payload["state"] = state
	}
	var grant creatorToken
	if err := api.request(ctx, h, "", time.Time{}, "/auth/v1/token", payload, &grant); err != nil {
		return nil, err
	}
	seconds, err := grant.ExpiresIn.Int64()
	if err != nil || seconds <= 0 || seconds > 1<<31-1 || !strings.EqualFold(grant.TokenType, "Bearer") || grant.AccessToken == "" || len(grant.AccessToken) > 8192 ||
		strings.IndexFunc(grant.AccessToken, func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) }) >= 0 {
		return nil, api.grantError
	}

	grant.expires = time.Now().Add(time.Duration(seconds) * time.Second)
	return &grant, nil
}

// Only the fixed HTTPS API receives the bearer token. A returned socket
// URL never inherits the API request headers. Never propagate raw responses.
func (api creatorProvider) request(ctx context.Context, h *http.Client, token string, expires time.Time, path string, post map[string]string, out any) error {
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
	req, err := http.NewRequestWithContext(ctx, method, api.base+path, body)
	if err != nil {
		return protocolError
	}
	req.Header.Set("Accept", "application/json")
	if post != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if !strings.HasPrefix(path, "/auth/") {
		if token == "" || !expires.After(time.Now()) {
			return chat.ErrCreatorInvalid
		}
		req.Header.Set("Authorization", "Bearer "+token)
	}
	res, err := h.Do(req)
	if err != nil {
		return fmt.Errorf("暂时无法连接 %s 官方接口", api.name)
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
		return api.scopeError
	case http.StatusUnauthorized:
		if api.name == "CiMe" && insufficientCiScope(raw) {
			return api.scopeError
		}
		if token != "" {
			return chat.ErrCreatorInvalid
		}
		return api.grantError
	case http.StatusBadRequest:
		return api.grantError
	case http.StatusTooManyRequests:
		return fmt.Errorf("%s 请求过于频繁，请稍后重试：%w", api.name, chat.ErrAction)
	}
	if code >= 500 {
		return fmt.Errorf("%s 官方接口暂时不可用", api.name)
	}
	return protocolError
}

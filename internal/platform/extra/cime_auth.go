package extra

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/chat"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/rooms"
)

const ciOrigin = "https://ci.me"

var (
	errCiGrant    = fmt.Errorf("CiMe 授权未完成，请核对应用和回调地址：%w", chat.ErrAction)
	errCiScope    = fmt.Errorf("CiMe 权限不足，请核对应用的读取权限并重新授权：%w", chat.ErrAction)
	errCiMismatch = fmt.Errorf("CiMe 主播账号与当前直播间不一致：%w", chat.ErrAction)
	ciProvider    = creatorProvider{name: "CiMe", authorization: ciOrigin + "/auth/openapi/account-interlock", base: ciOrigin + "/api/openapi", grantError: errCiGrant, scopeError: errCiScope}
)

func insufficientCiScope(raw []byte) bool {
	var detail struct{ Message string }
	return json.Unmarshal(raw, &detail) == nil && strings.HasPrefix(detail.Message, "Insufficient scope:")
}

// Access is limited to this process and the verified channel. The refresh
// token and the client secret are never retained here.
type CiMeGrant struct {
	h                  *http.Client
	app, room, channel string
	token              creatorToken
	reading            sync.Mutex
	session            ciSession
}

func (g *CiMeGrant) ExpiresAt() time.Time { return g.token.expires }

func (g *CiMeGrant) has(scope string) bool {
	return slices.Contains(strings.Fields(g.token.Scope), "READ:"+scope)
}
func (g *CiMeGrant) call(ctx context.Context, path string, post map[string]string, out any) error {
	return ciProvider.request(ctx, g.h, g.token.AccessToken, g.ExpiresAt(), "/open/v1/"+path, post, out)
}

func AuthorizeCiMe(ctx context.Context, app, secret, room, redirect string, open func(string) error, replies <-chan chat.Callback) (*CiMeGrant, error) {
	return authorizeCiMe(ctx, client, app, secret, room, redirect, open, replies)
}

func authorizeCiMe(ctx context.Context, h *http.Client, app, secret, room, redirect string, open func(string) error, replies <-chan chat.Callback) (*CiMeGrant, error) {
	if _, err := rooms.Extra("cime", room); err != nil {
		return nil, errCiGrant
	}
	token, err := ciProvider.authorize(ctx, h, app, secret, redirect, open, replies)
	if err != nil {
		return nil, err
	}
	g := &CiMeGrant{h: h, app: app, room: room, token: *token}
	if !g.has("USER") || !g.has("LIVE_CHAT") {
		return nil, errCiScope
	}
	g.channel, err = g.verify(ctx)
	if err != nil {
		return nil, err
	}
	return g, nil
}

// Channel handles are public names and can change. Recheck both the name
// and the stable ID on reconnect and immediately before reading a key.
func (g *CiMeGrant) verify(ctx context.Context) (string, error) {
	var me struct{ ChannelID, ChannelHandle string }
	if err := g.call(ctx, "users/me", nil, &me); err != nil {
		return "", err
	}
	if me.ChannelID == "" || len(me.ChannelID) > 128 || (g.channel != "" && me.ChannelID != g.channel) || me.ChannelHandle != g.room {
		if g.channel != "" {
			return "", chat.ErrCreatorInvalid
		}
		return "", errCiMismatch
	}
	return me.ChannelID, nil
}

// CiMe returns only the key. The application must also check the separate
// server address supplied by the creator before adding an output.
func (g *CiMeGrant) Ingest(ctx context.Context) (string, string, error) {
	if !g.has("LIVE_STREAM_KEY") {
		return "", "", errCiScope
	}
	if _, err := g.verify(ctx); err != nil {
		return "", "", err
	}
	var result struct{ StreamKey string }
	if err := g.call(ctx, "streams/key", nil, &result); err != nil {
		return "", "", err
	}
	if result.StreamKey == "" || len(result.StreamKey) > 4096 || strings.ContainsAny(result.StreamKey, "#?\\/") || strings.IndexFunc(result.StreamKey, func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) }) >= 0 {
		return "", "", protocolError
	}
	return "", result.StreamKey, nil
}

// Only invoked in response to a separate, explicit user action.
func (g *CiMeGrant) Revoke(ctx context.Context, secret string) error {
	if secret == "" {
		return errCiGrant
	}
	return ciProvider.request(ctx, g.h, "", time.Time{}, "/auth/v1/token/revoke", map[string]string{
		"clientId": g.app, "clientSecret": secret, "token": g.token.AccessToken, "tokenTypeHint": "access_token",
	}, nil)
}

// The API may return a CiMe endpoint or its regional AWS API Gateway.
// No headers, cookies or tokens from the HTTP request are forwarded.
var ciSocketHost = regexp.MustCompile(`^(?:[a-z0-9-]+(?:\.[a-z0-9-]+)*\.ci\.me|[a-z0-9]{8,32}\.execute-api\.ap-northeast-2\.amazonaws\.com)$`)
var ciSocketPath = regexp.MustCompile(`^/?(?:[a-zA-Z0-9_-]{1,64}/?)?$`)

func ciSocketAddress(raw string) (string, error) {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "wss" || u.User != nil || len(raw) > 8192 || !ciSocketHost.MatchString(u.Hostname()) ||
		(u.Host != u.Hostname() && u.Host != u.Hostname()+":443") || strings.Contains(raw, "#") || u.RawPath != "" || !ciSocketPath.MatchString(u.Path) {
		return "", protocolError
	}
	q, err := url.ParseQuery(u.RawQuery)
	key := q.Get("sessionKey")
	if err != nil || len(q) != 2 || len(q["type"]) != 1 || q.Get("type") != "OPENAPI_SESSION" || len(q["sessionKey"]) != 1 || key == "" || len(key) > 4096 || strings.IndexFunc(key, func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) }) >= 0 {
		return "", protocolError
	}
	return key, nil
}

package extra

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/chat"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/rooms"
)

// The DevAPI is separate from both VK social videos and the guest website.
const vkAPI = "https://apidev.live.vkvideo.ru/v1/"
const vkAuthorize = "https://auth.live.vkvideo.ru/app/oauth2/authorize"

var (
	vkAppID    = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,128}$`)
	vkRedirect = regexp.MustCompile(`^http://127\.0\.0\.1:[1-9][0-9]{0,4}/oauth/vklive$`)
	errVKGrant = fmt.Errorf("VK Video Live 授权未完成，请核对 Client ID 与回调地址：%w", chat.ErrAction)
	errVKScope = fmt.Errorf("VK Video Live 未开放此权限，请核对频道与授权范围：%w", chat.ErrAction)
	errVKOwner = fmt.Errorf("请使用当前 VK Video Live 频道的主播账号授权：%w", chat.ErrAction)
)

func VKClientID(id string) bool { return vkAppID.MatchString(id) }

type VKGrant struct {
	h                *http.Client
	app, room, token string
	expires          time.Time
	channel, owner   int64
	withKey          bool
	reading          sync.Mutex
	window           vkWindow
}

func (g *VKGrant) ExpiresAt() time.Time { return g.expires }
func (g *VKGrant) CanReadKey() bool     { return g.withKey }

func AuthorizeVK(ctx context.Context, app, room, redirect string, key bool, open func(string) error, replies <-chan chat.Callback) (*VKGrant, error) {
	return authorizeVK(ctx, client, app, room, redirect, key, open, replies)
}

func authorizeVK(ctx context.Context, h *http.Client, app, room, redirect string, key bool, open func(string) error, replies <-chan chat.Callback) (*VKGrant, error) {
	if _, err := rooms.Extra("vklive", room); err != nil || !VKClientID(app) || !vkRedirect.MatchString(redirect) || open == nil {
		return nil, errVKGrant
	}
	state := rand.Text() + rand.Text()
	q := url.Values{"response_type": {"token"}, "client_id": {app}, "redirect_uri": {redirect}, "state": {state}}
	if key {
		q.Set("scope", "channel:credentials")
	}
	if err := open(vkAuthorize + "?" + q.Encode()); err != nil {
		return nil, errVKGrant
	}
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case cb := <-replies:
		if cb.State != state || cb.Code != "" || cb.AccessToken == "" || cb.ExpiresAt <= time.Now().Unix() {
			return nil, errVKGrant
		}
		g := &VKGrant{h: h, app: app, room: room, token: cb.AccessToken, expires: time.Unix(cb.ExpiresAt, 0), withKey: key}
		if err := g.verify(ctx); err != nil {
			return nil, err
		}
		return g, nil
	}
}

// Redirects are disabled by the shared client. Do not include the returned
// response, token, or server-selected endpoint in an operator error.
func (g *VKGrant) get(ctx context.Context, method string, out any) error {
	if g.token == "" || !g.expires.After(time.Now()) {
		return chat.ErrCreatorInvalid
	}
	q := url.Values{}
	switch method {
	case "channel", "chat/messages", "channel/credentials":
		q.Set("channel_url", g.room)
		if method == "chat/messages" {
			q.Set("limit", "200")
		}
		if method == "channel/credentials" && !g.withKey {
			return errVKScope
		}
	case "current_user":
		if !g.withKey {
			return errVKScope
		}
	default:
		return protocolError
	}
	address := vkAPI + method
	if len(q) > 0 {
		address += "?" + q.Encode()
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return protocolError
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Authorization", "Bearer "+g.token)
	res, err := g.h.Do(req)
	if err != nil {
		return errors.New("暂时无法连接 VK Video Live 官方接口")
	}
	defer res.Body.Close()
	switch res.StatusCode {
	case http.StatusOK:
	case http.StatusUnauthorized:
		return chat.ErrCreatorInvalid
	case http.StatusForbidden:
		return errVKScope
	case http.StatusTooManyRequests:
		return fmt.Errorf("VK Video Live 请求过于频繁，请稍后重试：%w", chat.ErrAction)
	default:
		if res.StatusCode >= 500 {
			return errors.New("暂时无法连接 VK Video Live 官方接口")
		}
		return protocolError
	}
	const limit = 2 << 20
	raw, err := io.ReadAll(io.LimitReader(res.Body, limit+1))
	var envelope struct {
		Data  json.RawMessage
		Error string
	}
	if err != nil || len(raw) > limit || json.Unmarshal(raw, &envelope) != nil || envelope.Error != "" || len(envelope.Data) == 0 || envelope.Data[0] != '{' || json.Unmarshal(envelope.Data, out) != nil {
		return protocolError
	}
	if !g.expires.After(time.Now()) {
		return chat.ErrCreatorInvalid
	}
	return ctx.Err()
}

type vkChannel struct {
	Channel struct {
		ID  int64
		URL string
	}
	Owner struct{ ID int64 }
}

// Bind both the public slug and its numeric channel/owner IDs. Only
// authorization requested for key retrieval reads the signed-in user.
func (g *VKGrant) verify(ctx context.Context) (err error) {
	defer func() {
		if g.channel > 0 && errors.Is(err, errVKOwner) {
			err = chat.ErrCreatorInvalid
		}
	}()
	var r vkChannel
	if err := g.get(ctx, "channel", &r); err != nil {
		return err
	}
	if !strings.EqualFold(r.Channel.URL, g.room) || r.Channel.ID <= 0 || r.Owner.ID <= 0 {
		return errVKOwner
	}
	if g.channel != 0 && (g.channel != r.Channel.ID || g.owner != r.Owner.ID) {
		return errVKOwner
	}
	if g.withKey {
		var me struct{ User struct{ ID int64 } }
		if err := g.get(ctx, "current_user", &me); err != nil {
			return err
		}
		if me.User.ID != r.Owner.ID {
			return errVKOwner
		}
	}
	if g.channel == 0 {
		g.channel, g.owner = r.Channel.ID, r.Owner.ID
	}
	return nil
}

func (g *VKGrant) Ingest(ctx context.Context) (string, string, error) {
	if !g.withKey {
		return "", "", errVKScope
	}
	if err := g.verify(ctx); err != nil {
		return "", "", err
	}
	var out struct{ URL, Token string }
	if err := g.get(ctx, "channel/credentials", &out); err != nil {
		return "", "", err
	}
	if out.URL == "" || out.Token == "" {
		return "", "", protocolError
	}
	return out.URL, out.Token, nil
}

func (g *VKGrant) Read(ctx context.Context, c chat.Config, emit Emit, report Report) error {
	if c.Mode != "official" || c.Room != g.room || c.ClientID != g.app || g.channel <= 0 {
		return errVKGrant
	}
	g.reading.Lock()
	defer g.reading.Unlock()
	// Include reconnects in the previous watermark, but verify that the
	// channel URL has not been transferred while disconnected.
	if g.window.ready {
		if err := g.verify(ctx); err != nil {
			return err
		}
	}
	for {
		var page struct {
			Messages *[]vkMessage `json:"chat_messages"`
		}
		if err := g.get(ctx, "chat/messages", &page); err != nil {
			return err
		}
		if page.Messages == nil || len(*page.Messages) > 200 {
			return protocolError
		}
		if g.window.accept(g.room, *page.Messages, emit) {
			return fmt.Errorf("VK Video Live 聊天超过最近 200 条的读取范围，可能漏收，请重新连接：%w", chat.ErrAction)
		}
		report("CONNECTED", "")
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(5 * time.Second):
		}
	}
}

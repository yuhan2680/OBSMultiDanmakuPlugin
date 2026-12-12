// Package kickauth performs a one-time creator-side Kick ingest lookup.
package kickauth

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"
	"unicode"

	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/chat"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/media"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/platform/oauth"
	"golang.org/x/oauth2"
)

// ReadIngest exchanges a single-use code from the creator's browser. This
// flow is independent of the app access token used by the webhook service.
// Only the two RTMPS fields leave this function.
func ReadIngest(ctx context.Context, room, clientID, clientSecret, redirect string, open func(string) error, replies <-chan chat.Callback) (string, string, error) {
	if room == "" || clientID == "" || clientSecret == "" || open == nil {
		return "", "", fmt.Errorf("请先填写 Kick 应用凭据：%w", chat.ErrAction)
	}
	conf := oauth2.Config{
		ClientID: clientID, ClientSecret: clientSecret, RedirectURL: redirect,
		Endpoint: oauth2.Endpoint{AuthURL: "https://id.kick.com/oauth/authorize", TokenURL: "https://id.kick.com/oauth/token", AuthStyle: oauth2.AuthStyleInParams},
		Scopes:   []string{"channel:read", "streamkey:read"},
	}
	token, err := oauth.TemporaryToken(ctx, conf, open, replies)
	if err != nil {
		return "", "", err
	}
	if !token.Valid() || token.Type() != "Bearer" || strings.IndexFunc(token.AccessToken, func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) }) >= 0 {
		return "", "", fmt.Errorf("Kick 授权无效或已到期，请重新授权：%w", chat.ErrAction)
	}
	if scope, ok := token.Extra("scope").(string); ok && scope != "" {
		for _, required := range conf.Scopes {
			if !slices.Contains(strings.Fields(scope), required) {
				return "", "", fmt.Errorf("Kick 未授予频道和推流码读取权限：%w", chat.ErrAction)
			}
		}
	}
	// No slug parameter: the provider resolves the user token to its own
	// channel. A public lookup by a typed slug is not proof of ownership.
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://api.kick.com/public/v1/channels", nil)
	if err != nil {
		return "", "", err
	}
	req.Header.Set("Accept", "application/json")
	token.SetAuthHeader(req)
	res, err := oauth.HTTP.Do(req)
	if err != nil {
		return "", "", fmt.Errorf("暂时无法连接 Kick 频道服务：%w", chat.ErrAction)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return "", "", fmt.Errorf("Kick 未返回频道信息，请检查授权范围和直播资格：%w", chat.ErrAction)
	}
	const limit = 512 << 10
	raw, err := io.ReadAll(io.LimitReader(res.Body, limit+1))
	var result struct {
		Data []struct {
			UserID int64 `json:"broadcaster_user_id"`
			Slug   string
			Stream struct{ URL, Key string }
		}
	}
	if err != nil || len(raw) > limit || json.Unmarshal(raw, &result) != nil || len(result.Data) != 1 || result.Data[0].UserID < 1 || !strings.EqualFold(result.Data[0].Slug, room) {
		return "", "", fmt.Errorf("Kick 授权频道与当前直播间不一致，请核对账号：%w", chat.ErrAction)
	}
	stream := result.Data[0].Stream
	if stream.Key == "" || media.ValidateTarget("kick", stream.URL, stream.Key) != nil {
		return "", "", fmt.Errorf("Kick 未返回可用的安全推流地址与密钥，请检查权限或手动设置：%w", chat.ErrAction)
	}
	return stream.URL, stream.Key, nil
}

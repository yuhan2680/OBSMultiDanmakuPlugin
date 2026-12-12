package extra

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
	"unicode"

	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/chat"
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

var czProvider = creatorProvider{name: "CHZZK", authorization: chzzkOrigin + "/account-interlock", base: czAPI, sendState: true, grantError: errCzGrant, scopeError: errCzScope}

func authorizeCZ(ctx context.Context, h *http.Client, app, secret, room, redirect string, open func(string) error, replies <-chan chat.Callback) (*ChzzkGrant, error) {
	if !chzzkChannel.MatchString(room) {
		return nil, errCzGrant
	}
	t, err := czProvider.authorize(ctx, h, app, secret, redirect, open, replies)
	if err != nil {
		return nil, err
	}
	g := &ChzzkGrant{app: app, room: room, client: h, token: t.AccessToken, expires: t.expires}
	if err := g.verify(ctx); err != nil {
		return nil, err
	}
	return g, nil
}

func (g *ChzzkGrant) call(ctx context.Context, path string, post map[string]string, out any) error {
	return czProvider.request(ctx, g.client, g.token, g.expires, path, post, out)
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

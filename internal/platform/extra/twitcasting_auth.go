package extra

import (
	"context"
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

// https://apiv2-doc.twitcasting.tv/ — Authorization Code Grant, Verify
// Credentials, Get Gifts and Get RTMP Url. TwitCasting pre-registers the
// callback. Do not put the secret, code, or bearer token in a URL.
type TwitGrant struct {
	client                          *http.Client
	app, room, owner, screen, token string
	expires                         time.Time
}

func (g *TwitGrant) ExpiresAt() time.Time { return g.expires }

func AuthorizeTwitCasting(ctx context.Context, app, secret, room, callback string, open func(string) error, replies <-chan chat.Callback) (*TwitGrant, error) {
	return authorizeTC(ctx, client, app, secret, room, callback, open, replies)
}

func authorizeTC(ctx context.Context, h *http.Client, app, secret, room, callback string, open func(string) error, replies <-chan chat.Callback) (*TwitGrant, error) {
	if app == "" || secret == "" || room == "" || open == nil {
		return nil, fmt.Errorf("请先保存 TwitCasting 应用凭据和频道：%w", chat.ErrAction)
	}
	state := config.Random()
	query := url.Values{"client_id": {app}, "response_type": {"code"}, "state": {state}}
	if err := open(tcBase + "/oauth2/authorize?" + query.Encode()); err != nil {
		return nil, fmt.Errorf("无法在系统浏览器中打开授权页：%w", chat.ErrAction)
	}
	var reply chat.Callback
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case reply = <-replies:
	}
	if reply.State != state || reply.Code == "" || len(reply.Code) > 4096 {
		return nil, fmt.Errorf("TwitCasting 未完成授权，请重新发起：%w", chat.ErrAction)
	}
	form := url.Values{"code": {reply.Code}, "grant_type": {"authorization_code"}, "client_id": {app}, "client_secret": {secret}, "redirect_uri": {callback}}
	req, err := http.NewRequestWithContext(ctx, "POST", tcBase+"/oauth2/access_token", strings.NewReader(form.Encode()))
	if err != nil {
		return nil, protocolError
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")
	r, err := h.Do(req)
	if err != nil {
		return nil, fmt.Errorf("TwitCasting 授权服务暂不可用：%w", chat.ErrAction)
	}
	defer r.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(r.Body, 16385))
	var token struct {
		Value   string `json:"access_token"`
		Type    string `json:"token_type"`
		Seconds int64  `json:"expires_in"`
	}
	if err != nil || r.StatusCode != 200 || len(raw) > 16384 || json.Unmarshal(raw, &token) != nil || !strings.EqualFold(token.Type, "Bearer") || token.Value == "" || strings.IndexFunc(token.Value, func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) }) >= 0 || token.Seconds <= 0 || token.Seconds > 1<<31-1 {
		return nil, fmt.Errorf("TwitCasting 换取令牌失败，请核对应用密钥和回调地址：%w", chat.ErrAction)
	}
	g := &TwitGrant{client: h, app: app, room: room, token: token.Value, expires: time.Now().Add(time.Duration(token.Seconds) * time.Second)}
	identity, err := g.verify(ctx)
	if err != nil {
		return nil, err
	}
	g.owner = identity.ID
	g.screen = identity.Screen
	return g, nil
}

func (g *TwitGrant) reader() *tcReader {
	return &tcReader{http: g.client, room: g.room, id: g.app, grant: g}
}

type tcIdentity struct {
	ID     string
	Screen string `json:"screen_id"`
}

func (g *TwitGrant) verify(ctx context.Context) (tcIdentity, error) {
	var v struct {
		App struct {
			ID string `json:"client_id"`
		}
		User tcIdentity
	}
	if err := g.reader().get(ctx, "/verify_credentials", &v); err != nil {
		return tcIdentity{}, err
	}
	if v.App.ID != g.app || v.User.ID == "" || v.User.Screen == "" || (g.owner != "" && (v.User.ID != g.owner || !strings.EqualFold(v.User.Screen, g.screen))) || !(strings.EqualFold(v.User.Screen, g.room) || v.User.ID == g.room) {
		return tcIdentity{}, fmt.Errorf("TwitCasting 授权账号或应用与当前频道不一致，请核对后重试：%w", chat.ErrAction)
	}
	return v.User, nil
}

func (g *TwitGrant) Read(ctx context.Context, c chat.Config, emit Emit, report Report) error {
	if c.Room != g.room || c.ClientID != g.app || g.owner == "" {
		return protocolError
	}
	if _, err := g.verify(ctx); err != nil {
		return err
	}
	return g.reader().poll(ctx, emit, report)
}

func (g *TwitGrant) Ingest(ctx context.Context) (string, string, error) {
	if _, err := g.verify(ctx); err != nil {
		return "", "", err
	}
	var result struct {
		Enabled bool
		URL     string
		Key     string `json:"stream_key"`
	}
	if err := g.reader().get(ctx, "/rtmp_url", &result); err != nil {
		return "", "", fmt.Errorf("TwitCasting 无法获取推流信息，请检查 Broadcast 权限和直播资格：%w", chat.ErrAction)
	}
	u, err := url.Parse(result.URL)
	if err != nil || !result.Enabled || result.Key == "" || u == nil || u.User != nil || u.Fragment != "" ||
		(u.Scheme != "rtmp" && u.Scheme != "rtmps") || !strings.HasSuffix(strings.ToLower(u.Hostname()), ".twitcasting.tv") || len(u.Path) < 2 {
		return "", "", fmt.Errorf("TwitCasting 没有返回可用的推流地址和密钥：%w", chat.ErrAction)
	}
	query, err := url.ParseQuery(u.RawQuery)
	users, hasUser := query["user"]
	if err != nil || (hasUser && (len(users) != 1 || (!strings.EqualFold(users[0], g.screen) && users[0] != g.owner))) {
		return "", "", fmt.Errorf("TwitCasting 推流频道与当前授权不一致：%w", chat.ErrAction)
	}
	// The API supplies an RTMP application URL with a signed query and a
	// separate stream name. Never reconstruct, trim or reorder that query.
	return result.URL, result.Key, nil
}

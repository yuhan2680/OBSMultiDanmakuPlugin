// Package oauth implements the installed-app PKCE flow shared by the chat clients.
package oauth

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/chat"
	"golang.org/x/oauth2"
)

// The targets are fixed HTTPS provider endpoints. In particular, never replay
// a token or authorization code at a location selected by a redirect response.
var HTTP = &http.Client{
	Timeout:       12 * time.Second,
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

func clientContext(ctx context.Context) context.Context {
	return context.WithValue(ctx, oauth2.HTTPClient, HTTP)
}

func Authorize(ctx context.Context, settings chat.Config, conf oauth2.Config, launch func(string) error, callbacks <-chan chat.Callback, opts ...oauth2.AuthCodeOption) error {
	token, err := TemporaryToken(ctx, conf, launch, callbacks, opts...)
	if err != nil {
		return err
	}
	return StoreGrant(settings, token)
}

// TemporaryToken obtains a grant without writing a browser authorization or
// a refresh token to the credential store. The caller limits its lifetime.
func TemporaryToken(ctx context.Context, conf oauth2.Config, launch func(string) error, callbacks <-chan chat.Callback, opts ...oauth2.AuthCodeOption) (*oauth2.Token, error) {
	if conf.ClientID == "" {
		return nil, fmt.Errorf("请先填写 OAuth Client ID：%w", chat.ErrAction)
	}
	ctx, cancel := context.WithTimeout(clientContext(ctx), 5*time.Minute)
	defer cancel()
	state, verifier := oauth2.GenerateVerifier(), oauth2.GenerateVerifier()
	opts = append(opts, oauth2.S256ChallengeOption(verifier))
	if err := launch(conf.AuthCodeURL(state, opts...)); err != nil {
		return nil, fmt.Errorf("无法打开系统浏览器，请检查默认浏览器：%w", chat.ErrAction)
	}
	for {
		select {
		case <-ctx.Done():
			return nil, fmt.Errorf("授权已取消或超时，请重新授权：%w", chat.ErrAction)
		case cb, ok := <-callbacks:
			if !ok {
				return nil, errors.New("授权窗口已关闭")
			}
			if subtle.ConstantTimeCompare([]byte(state), []byte(cb.State)) != 1 {
				continue
			}
			if cb.Code == "" {
				return nil, fmt.Errorf("授权未获同意，请重新授权：%w", chat.ErrAction)
			}
			token, err := conf.Exchange(ctx, cb.Code, oauth2.VerifierOption(verifier))
			if err != nil {
				return nil, tokenError(err)
			}
			return token, nil
		}
	}
}

// Serialize a newly authorized grant with refreshes of the previous account.
func StoreGrant(c chat.Config, t *oauth2.Token) error {
	if c.TokenMutex != nil {
		c.TokenMutex.Lock()
		defer c.TokenMutex.Unlock()
	}
	return Store(c, t)
}

func Store(c chat.Config, t *oauth2.Token) error {
	b, err := json.Marshal(t)
	if err != nil || c.Save("token", string(b)) != nil {
		return fmt.Errorf("无法保存 OAuth 凭据，请检查凭据库或选择仅本次使用：%w", chat.ErrAction)
	}
	return nil
}

func load(c chat.Config) (*oauth2.Token, error) {
	var t oauth2.Token
	if json.Unmarshal([]byte(c.Secret("token")), &t) != nil || t.AccessToken == "" {
		return nil, fmt.Errorf("请在设置中先完成平台授权：%w", chat.ErrAction)
	}
	return &t, nil
}

func tokenError(err error) error {
	var re *oauth2.RetrieveError
	if errors.As(err, &re) && re.Response != nil && (re.Response.StatusCode == 400 || re.Response.StatusCode == 401 || re.Response.StatusCode == 403) {
		return fmt.Errorf("授权已失效，请核对 OAuth 应用并重新授权：%w", chat.ErrAction)
	}
	return errors.New("暂时无法连接平台授权服务")
}

// Source serializes refresh requests and persists rotated refresh tokens before
// returning an access token. Supplying a rejected token forces a single retry.
type Source struct {
	mu       sync.Mutex
	Ctx      context.Context
	Settings chat.Config
	Config   oauth2.Config
}

func (s *Source) Token() (*oauth2.Token, error) { return s.Refresh("") }

func (s *Source) Refresh(rejected string) (result *oauth2.Token, err error) {
	var previous string
	// Observe once, outside the token lock, only when this call actually
	// had to contact the provider. A cache hit is not a renewal.
	defer func() {
		if previous != "" && s.Settings.OAuthRenewal != nil && (err == nil || s.Ctx.Err() == nil) {
			ok := err == nil && result != nil
			s.Settings.OAuthRenewal(ok, ok && result.RefreshToken != previous)
		}
	}()
	guard := s.Settings.TokenMutex
	if guard == nil {
		guard = &s.mu
	}
	guard.Lock()
	defer guard.Unlock()
	t, err := load(s.Settings)
	if err != nil {
		return nil, err
	}
	if t.Valid() && (rejected == "" || rejected != t.AccessToken) {
		return t, nil
	}
	if t.RefreshToken == "" {
		return nil, fmt.Errorf("令牌已到期，请重新授权：%w", chat.ErrAction)
	}
	previous = t.RefreshToken
	t.Expiry = time.Unix(1, 0)
	next, err := s.Config.TokenSource(clientContext(s.Ctx), t).Token()
	if err != nil {
		return nil, tokenError(err)
	}
	if next.RefreshToken == "" {
		next.RefreshToken = t.RefreshToken
	}
	if err := Store(s.Settings, next); err != nil {
		return nil, err
	}
	return next, nil
}

func Revoke(ctx context.Context, c chat.Config, endpoint string, refresh bool) error {
	if c.TokenMutex != nil {
		c.TokenMutex.Lock()
		defer c.TokenMutex.Unlock()
	}
	t, err := load(c)
	if err != nil {
		// An unreadable vault, expired temporary reference or broken record
		// gives us nothing to send to the provider. Keep the reference so
		// the user can unlock the vault and retry.
		return fmt.Errorf("无法读取授权令牌，未向平台申请撤销。请检查凭据库或前往平台账号设置：%w", chat.ErrAction)
	}
	value := t.AccessToken
	form := url.Values{}
	if refresh && t.RefreshToken != "" {
		value = t.RefreshToken
	}
	if !refresh {
		form.Set("client_id", c.ClientID)
	}
	form.Set("token", value)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, strings.NewReader(form.Encode()))
	if err != nil {
		return errors.New("无法创建撤销请求")
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := HTTP.Do(req)
	if err != nil {
		return fmt.Errorf("未收到平台的撤销确认，请检查网络后重试：%w", chat.ErrAction)
	}
	defer resp.Body.Close()
	// Never display a provider's response text. An invalid token does not
	// establish whether the user's entire grant has already been revoked.
	invalid := false
	if resp.StatusCode == http.StatusBadRequest {
		var status struct {
			Error   string `json:"error"`
			Message string `json:"message"`
		}
		if json.NewDecoder(io.LimitReader(resp.Body, 4096)).Decode(&status) == nil {
			invalid = refresh && status.Error == "invalid_token" || !refresh && status.Message == "Invalid token"
		}
	}
	if resp.StatusCode != http.StatusOK && !invalid {
		return fmt.Errorf("平台未确认撤销，请在平台账户的应用权限中检查：%w", chat.ErrAction)
	}
	if c.Save("token", "") != nil {
		return fmt.Errorf("平台已回复，但本机令牌清理失败。请检查凭据库并手动清除：%w", chat.ErrAction)
	}
	if invalid {
		return fmt.Errorf("平台提示令牌已失效，本机令牌已清除。请在平台账号中核对授权：%w", chat.ErrAction)
	}
	return nil
}

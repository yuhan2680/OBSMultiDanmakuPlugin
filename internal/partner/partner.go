// Package partner transports requests to a privately operated callback server.
// The public desktop build does not contain an operator key or a default host.
package partner

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

func Key() string {
	var data [32]byte
	rand.Read(data[:])
	return base64.RawURLEncoding.EncodeToString(data[:])
}

func ValidKey(key string) bool {
	b, err := base64.RawURLEncoding.Strict().DecodeString(key)
	return err == nil && len(key) == 43 && len(b) == 32
}

func Origin(raw string) (string, error) {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.Opaque != "" || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.ForceQuery || strings.Contains(raw, "#") || u.EscapedPath() != "" && u.EscapedPath() != "/" || strings.HasSuffix(u.Host, ":") || len(raw) > 300 {
		return "", errors.New("请填写合作服务器的 HTTPS 域名，不要包含路径、参数或账号")
	}
	if p := u.Port(); p != "" {
		if n, err := strconv.ParseUint(p, 10, 16); err != nil || n == 0 {
			return "", errors.New("合作服务器端口无效")
		}
	}
	return "https://" + u.Host, nil
}

func Authorized(r *http.Request, key string) bool {
	return key != "" && len(r.Header.Values("Authorization")) == 1 && subtle.ConstantTimeCompare([]byte(r.Header.Get("Authorization")), []byte("Bearer "+key)) == 1
}

// HTTP forbids redirects even on the same host. OAuth codes, API headers and
// session capabilities are valid only at the endpoint they were sent to.
func HTTP(rt http.RoundTripper, timeout time.Duration) *http.Client {
	return &http.Client{Transport: rt, Timeout: timeout, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
}

func JSON(w http.ResponseWriter, status int, data any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(data)
}

func Private(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Content-Security-Policy", "default-src 'none'; frame-ancestors 'none'; base-uri 'none'")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "no-referrer")
		h.ServeHTTP(w, r)
	})
}

var (
	ErrUnavailable = errors.New("合作服务暂不可用，请检查服务器地址和网络连接")
	ErrExpired     = errors.New("合作会话已失效，请核对平台状态后重新授权")
	ErrRejected    = errors.New("合作服务未接受操作，请核对配对密钥、审批与会话状态")
)

func Post(ctx context.Context, c *http.Client, endpoint, key string, data, result any) error {
	b, err := json.Marshal(data)
	if err != nil {
		return ErrRejected
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(b))
	if err != nil || req.URL.Scheme != "https" || !ValidKey(key) {
		return ErrRejected
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+key)
	res, err := c.Do(req)
	if err != nil {
		return ErrUnavailable
	}
	defer res.Body.Close()
	switch res.StatusCode {
	case http.StatusGone:
		return ErrExpired
	case http.StatusOK:
		if Decode(res.Body, result) != nil {
			return ErrUnavailable
		}
		return nil
	default:
		if res.StatusCode >= 400 && res.StatusCode < 500 {
			return ErrRejected
		}
		return ErrUnavailable
	}
}

func Decode(r io.Reader, v any) error {
	const limit = 128 << 10
	b, err := io.ReadAll(io.LimitReader(r, limit+1))
	if err != nil || len(b) > limit || json.Unmarshal(b, v) != nil {
		return ErrUnavailable
	}
	return nil
}

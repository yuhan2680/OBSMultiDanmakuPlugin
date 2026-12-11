// Package bililive implements the Bilibili one-click live workflow for
// approved operators. See docs/bilibili-partner.md for the API references.
package bililive

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/partner"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/platform/bilisign"
)

const (
	oauthBase    = "https://api.bilibili.com/x/account-oauth2/v1/"
	userURL      = "https://member.bilibili.com/arcopen/fn/user/account/info"
	liveBase     = "https://member.bilibili.com/liveopen/fn/live/thirdPartyLive/"
	browserURL   = "https://account.bilibili.com/pc/account-pc/auth/oauth"
	callbackPath = "/bili/oauth"
)

type api struct {
	Config
	client *http.Client
	now    func() time.Time
}

type tokens struct {
	Access  string   `json:"access_token"`
	Refresh string   `json:"refresh_token"`
	Expires int64    `json:"expires_in"`
	Scopes  []string `json:"scopes"`
}

type identity struct {
	OpenID string `json:"openid"`
	Name   string `json:"name"`
}

type live struct {
	PushURL string `json:"push_url"`
	LiveKey string `json:"live_key"`
}

var errDenied = errors.New("平台未批准请求")

func (a api) request(ctx context.Context, endpoint, access string, body any, result any) error {
	method := http.MethodGet
	var data []byte
	if body != nil {
		method = http.MethodPost
		data, _ = json.Marshal(body)
	}
	// The account API specifies URL parameters on a form POST. It uses a
	// different host from signed calls. Never return a URL or transport error.
	if access == "" {
		method = http.MethodPost
	}
	req, err := http.NewRequestWithContext(ctx, method, endpoint, bytes.NewReader(data))
	if err != nil {
		return partner.ErrUnavailable
	}
	if access != "" {
		var nonce [16]byte
		rand.Read(nonce[:])
		bilisign.Sign(req, data, a.ClientID, a.Secret, "2.0", a.now(), hex.EncodeToString(nonce[:]))
		req.Header.Set("Access-Token", access)
	} else {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.Header.Set("Accept", "application/json")
	}
	res, err := a.client.Do(req)
	if err != nil {
		return partner.ErrUnavailable
	}
	defer res.Body.Close()
	var reply struct {
		Code *int            `json:"code"`
		Data json.RawMessage `json:"data"`
	}
	if res.StatusCode != 200 || partner.Decode(res.Body, &reply) != nil || reply.Code == nil {
		return partner.ErrUnavailable
	}
	if *reply.Code != 0 {
		return errDenied
	}
	if json.Unmarshal(reply.Data, result) != nil {
		return partner.ErrUnavailable
	}
	return nil
}

func (a api) exchange(ctx context.Context, code, refresh string) (tokens, error) {
	q := url.Values{"client_id": {a.ClientID}, "client_secret": {a.Secret}}
	path := "token"
	if refresh != "" {
		path = "refresh_token"
		q.Set("grant_type", "refresh_token")
		q.Set("refresh_token", refresh)
	} else {
		q.Set("grant_type", "authorization_code")
		q.Set("code", code)
	}
	var t tokens
	err := a.request(ctx, oauthBase+path+"?"+q.Encode(), "", nil, &t)
	if err != nil {
		return tokens{}, err
	}
	// expires_in is an absolute UTC timestamp in this API.
	if t.Access == "" || t.Refresh == "" || t.Expires <= a.now().Unix() || refresh == "" && (!slices.Contains(t.Scopes, "USER_INFO") || !slices.Contains(t.Scopes, "LIVE_ROOM_DATA")) {
		return tokens{}, errDenied
	}
	return t, nil
}

func (a api) grant(ctx context.Context, code, uuid string) (tokens, identity, string, error) {
	t, err := a.exchange(ctx, code, "")
	if err != nil {
		return tokens{}, identity{}, "", err
	}
	var u identity
	if err = a.request(ctx, userURL, t.Access, nil, &u); err != nil || u.OpenID == "" || strings.TrimSpace(u.Name) == "" || len(u.Name) > 256 {
		return tokens{}, identity{}, "", errDenied
	}
	q := url.Values{"biz_code": {a.Business}, "open_id": {u.OpenID}, "live_area_id": {strconv.Itoa(a.Area)}, "third_live_uuid": {uuid}}
	var reply struct {
		GrantURL string `json:"grant_url"`
	}
	if err = a.request(ctx, liveBase+"grantUrl?"+q.Encode(), t.Access, nil, &reply); err != nil || !validGrantURL(reply.GrantURL) {
		return tokens{}, identity{}, "", errDenied
	}
	return t, u, reply.GrantURL, nil
}

func validGrantURL(raw string) bool {
	u, err := url.Parse(raw)
	if len(raw) > 2048 || err != nil || u.Scheme != "https" || u.User != nil || u.Port() != "" || u.Opaque != "" {
		return false
	}
	h := strings.ToLower(u.Hostname())
	return h == "bilibili.com" || strings.HasSuffix(h, ".bilibili.com") || h == "b23.tv"
}

func (a api) start(ctx context.Context, access, id, token string) (live, error) {
	var info live
	err := a.request(ctx, liveBase+"startLive", access, map[string]string{"biz_code": a.Business, "open_id": id, "live_token": token}, &info)
	if err == nil && info.LiveKey == "" {
		err = partner.ErrUnavailable
	}
	return info, err
}

func (a api) end(ctx context.Context, access, id, uuid, liveKey string) error {
	var reply struct {
		OpenID string `json:"open_id"`
	}
	if err := a.request(ctx, liveBase+"endLive", access, map[string]string{"biz_code": a.Business, "open_id": id, "third_live_uuid": uuid, "live_key": liveKey}, &reply); err != nil {
		return err
	}
	if reply.OpenID != id {
		return partner.ErrUnavailable
	}
	return nil
}

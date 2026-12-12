// Package owncast restricts guest and emoji requests to the same public
// site settings. Webhook reception never needs this network client.
package owncast

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/jsoncheck"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/publicnet"
)

func Transport() *http.Transport {
	return &http.Transport{
		DialContext:            publicnet.DialContext,
		TLSHandshakeTimeout:    8 * time.Second,
		MaxResponseHeaderBytes: 32 << 10,
		IdleConnTimeout:        45 * time.Second,
	}
}

func Client(tr http.RoundTripper) *http.Client {
	return &http.Client{Transport: tr, Timeout: 10 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
}

func readJSON(ctx context.Context, client *http.Client, endpoint string, register bool, dst any) bool {
	method := http.MethodGet
	var body io.Reader
	if register {
		method = http.MethodPost
		body = strings.NewReader("{}")
	}
	req, err := http.NewRequestWithContext(ctx, method, endpoint, body)
	if err != nil {
		return false
	}
	if register {
		req.Header.Set("Content-Type", "application/json")
	}
	req.Header.Set("Accept", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		return false
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return false
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20+1))
	return err == nil && len(data) <= 1<<20 && jsoncheck.Valid(data) && json.Unmarshal(data, dst) == nil
}

func Public(ctx context.Context, client *http.Client, base string) bool {
	var info struct {
		Version, SocketHostOverride                   string
		ChatDisabled, ChatRequireAuthentication, NSFW *bool
	}
	return readJSON(ctx, client, base+"/api/config", false, &info) && info.Version != "" &&
		info.SocketHostOverride == "" && info.ChatDisabled != nil && !*info.ChatDisabled &&
		info.ChatRequireAuthentication != nil && !*info.ChatRequireAuthentication && info.NSFW != nil && !*info.NSFW
}

type Guest struct{ ID, AccessToken string }

func Register(ctx context.Context, client *http.Client, base string, guest *Guest) bool {
	return readJSON(ctx, client, base+"/api/chat/register", true, guest)
}

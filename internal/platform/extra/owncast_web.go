package extra

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/coder/websocket"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/chat"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/publicnet"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/rooms"
)

var (
	errOwncastGuest  = fmt.Errorf("请确认 Owncast 域名和创建匿名访客的权限：%w", chat.ErrAction)
	errOwncastPublic = fmt.Errorf("请使用允许匿名访客、无需登录的公开 Owncast 聊天室：%w", chat.ErrAction)
	errOwncastClosed = fmt.Errorf("Owncast 访客已断开，重新核对后可再连接：%w", chat.ErrAction)
)

// The server host is user-supplied. Use only fixed HTTPS routes, without
// ambient proxies, cookies, server-supplied overrides or redirects.
func OwncastWeb(ctx context.Context, c chat.Config, emit Emit, report Report) error {
	tr := &http.Transport{
		DialContext:            publicnet.DialContext,
		TLSHandshakeTimeout:    8 * time.Second,
		MaxResponseHeaderBytes: 32 << 10,
		IdleConnTimeout:        45 * time.Second,
	}
	defer tr.CloseIdleConnections()
	return owncastWeb(ctx, c, emit, report, tr, 30*time.Second)
}

func owncastJSON(ctx context.Context, client *http.Client, endpoint string, register bool, dst any) bool {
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
	return err == nil && len(data) <= 1<<20 && viewerDocument(data) && json.Unmarshal(data, dst) == nil
}

func owncastPublic(ctx context.Context, client *http.Client, base string) bool {
	var info struct {
		Version, SocketHostOverride                   string
		ChatDisabled, ChatRequireAuthentication, NSFW *bool
	}
	return owncastJSON(ctx, client, base+"/api/config", false, &info) && info.Version != "" &&
		info.SocketHostOverride == "" && info.ChatDisabled != nil && !*info.ChatDisabled &&
		info.ChatRequireAuthentication != nil && !*info.ChatRequireAuthentication && info.NSFW != nil && !*info.NSFW
}

func owncastWeb(ctx context.Context, c chat.Config, emit Emit, report Report, tr http.RoundTripper, period time.Duration) error {
	if _, err := rooms.Extra("owncast", c.Room); err != nil || !c.DirectReadApproved || c.Mode != "web" {
		return errOwncastGuest
	}
	client := &http.Client{Transport: tr, Timeout: 10 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	base := "https://" + c.Room
	if !owncastPublic(ctx, client, base) {
		return errOwncastPublic
	}
	// The user approves one new guest. Do not set a name, look up history,
	// reuse an existing identity or retry registration on failure.
	var guest struct{ ID, AccessToken string }
	if !owncastJSON(ctx, client, base+"/api/chat/register", true, &guest) || !owncastID.MatchString(guest.ID) || guest.AccessToken == "" || len(guest.AccessToken) > 512 {
		return errOwncastGuest
	}
	ws, _, err := websocket.Dial(ctx, "wss://"+c.Room+"/ws?accessToken="+url.QueryEscape(guest.AccessToken), &websocket.DialOptions{HTTPClient: client, HTTPHeader: http.Header{"Origin": {base}}})
	if err != nil {
		return errOwncastClosed
	}
	defer ws.CloseNow()
	ws.SetReadLimit(1 << 20)

	session, stop := context.WithTimeout(ctx, 12*time.Hour)
	defer stop()
	live, end := context.WithCancelCause(session)
	done := make(chan struct{})
	go func() {
		defer close(done)
		tick := time.NewTicker(period)
		defer tick.Stop()
		for {
			select {
			case <-live.Done():
				return
			case <-tick.C:
				if !owncastPublic(live, client, base) {
					end(errOwncastPublic)
					return
				}
				wait, cancel := context.WithTimeout(live, 8*time.Second)
				err := ws.Ping(wait)
				cancel()
				if err != nil {
					end(errOwncastClosed)
					return
				}
			}
		}
	}()
	defer func() { end(nil); <-done }()
	join, cancel := context.WithTimeout(live, 12*time.Second)
	defer cancel()
	connected := false
	for {
		read := live
		if !connected {
			read = join
		}
		kind, data, err := ws.Read(read)
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if context.Cause(live) == errOwncastPublic {
			return errOwncastPublic
		}
		if err != nil || live.Err() != nil || kind != websocket.MessageText || bytes.Count(data, []byte{'\n'}) >= 512 {
			return errOwncastClosed
		}
		// Owncast batches newline-separated JSON in the same WebSocket frame.
		for line := range bytes.SplitSeq(data, []byte{'\n'}) {
			if live.Err() != nil {
				return errOwncastClosed
			}
			if len(bytes.TrimSpace(line)) == 0 {
				continue
			}
			var m owncastMessage
			if !viewerDocument(line) || json.Unmarshal(line, &m) != nil || m.Type == "" {
				return errOwncastClosed
			}
			switch {
			case m.Type == "CONNECTED_USER_INFO":
				if connected || m.User.ID != guest.ID || viewerFlag(m.User.DisabledAt) {
					return errOwncastGuest
				}
				connected = true
				cancel()
				report("CONNECTED", "")
			case m.Type == "CHAT_DISABLED" || strings.HasPrefix(m.Type, "ERROR_"):
				return errOwncastPublic
			case connected:
				for _, e := range m.events(c.Room, m.Type) {
					emit(e)
				}
			}
		}
	}
}

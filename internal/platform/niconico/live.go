// Package niconico reads public, live Nico programs through their watch and NDGR endpoints.
package niconico

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/coder/websocket"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/chat"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/rooms"
	"golang.org/x/net/html"
)

var (
	errAccess  = fmt.Errorf("Niconico 未开放该节目的匿名访问，请检查节目权限：%w", chat.ErrAction)
	errFormat  = fmt.Errorf("Niconico 返回的直播协议格式无效：%w", chat.ErrAction)
	errEnded   = fmt.Errorf("Niconico 节目已结束：%w", chat.ErrEnded)
	errNetwork = errors.New("Niconico 连接中断，请稍后重试")
)

func Run(ctx context.Context, c chat.Config, emit func(chat.Event), state func(string, string)) error {
	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	return run(ctx, client, c.Room, emit, state)
}

func run(ctx context.Context, client *http.Client, room string, emit func(chat.Event), state func(string, string)) error {
	location, err := rooms.Extra("niconico", room)
	if err != nil {
		return fmt.Errorf("请输入以 lv 开头的 Niconico 节目 ID：%w", chat.ErrAction)
	}
	state("CONNECTING", "正在读取 NicoNico 公开节目页")
	endpoint, err := discover(ctx, client, location.URL, room)
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, errNetwork) {
			return chat.ErrRoomPage
		}
		return err
	}
	state("CONNECTING", "正在连接 NicoNico 节目服务")
	handshake, stop := context.WithTimeout(ctx, 15*time.Second)
	ws, resp, err := websocket.Dial(handshake, endpoint, &websocket.DialOptions{HTTPClient: client, HTTPHeader: http.Header{"Origin": {"https://live.nicovideo.jp"}}})
	stop()
	if err != nil {
		if resp != nil {
			return statusError(resp)
		}
		return errNetwork
	}
	defer ws.CloseNow()
	ws.SetReadLimit(64 << 10)
	// Omitting a media request on the watch socket requests session metadata only.
	if err = write(ctx, ws, `{"type":"startWatching","data":{"reconnect":false}}`); err != nil {
		return err
	}
	ctx, cancel := context.WithCancelCause(ctx)
	view := make(chan string, 1)
	var workers sync.WaitGroup
	workers.Go(func() { cancel(watch(ctx, ws, view)) })
	defer func() { cancel(context.Canceled); ws.CloseNow(); workers.Wait() }()
	select {
	case <-ctx.Done():
		return context.Cause(ctx)
	case <-time.After(18 * time.Second):
		return errNetwork
	case endpoint := <-view:
		state("CONNECTING", "正在等待 NicoNico 评论流")
		err = follow(ctx, client, room, endpoint, emit, state)
		if ctx.Err() != nil {
			return context.Cause(ctx)
		}
		return err
	}
}

func validEndpoint(raw, scheme, prefix string) bool {
	if len(raw) > 8192 {
		return false
	}
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != scheme || u.User != nil || u.Fragment != "" || u.Port() != "" || !strings.HasPrefix(u.Path, prefix) {
		return false
	}
	host := strings.ToLower(u.Hostname())
	return strings.HasSuffix(host, ".live.nicovideo.jp") || strings.HasSuffix(host, ".live2.nicovideo.jp")
}

func statusError(resp *http.Response) error {
	code := resp.StatusCode
	if wait := chat.ResponseWait(code, resp.Header.Get("Retry-After")); wait != nil {
		return wait
	}
	switch {
	case code == 429:
		return fmt.Errorf("Niconico 暂时限制请求频率：%w", chat.ErrLimited)
	case code == 404 || code == 410:
		return fmt.Errorf("未找到该节目或评论场次已过期：%w", chat.ErrAction)
	case code >= 300 && code < 500:
		return errAccess
	default:
		return errNetwork
	}
}

func get(ctx context.Context, client *http.Client, raw string) (io.ReadCloser, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, raw, nil)
	if err != nil {
		return nil, errFormat
	}
	resp, err := client.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, errNetwork
	}
	if resp.StatusCode != 200 {
		resp.Body.Close()
		return nil, statusError(resp)
	}
	return resp.Body, nil
}

func discover(ctx context.Context, client *http.Client, pageURL, room string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	reader, err := get(ctx, client, pageURL)
	if err != nil {
		return "", err
	}
	defer reader.Close()
	b, err := io.ReadAll(io.LimitReader(reader, (4<<20)+1))
	if err != nil {
		return "", errNetwork
	}
	if len(b) > 4<<20 {
		return "", errFormat
	}
	z := html.NewTokenizer(bytes.NewReader(b))
	for {
		switch z.Next() {
		case html.ErrorToken:
			return "", errAccess
		case html.StartTagToken:
			tag, _ := z.TagName()
			if string(tag) != "script" {
				continue
			}
			var id, props string
			for {
				k, v, more := z.TagAttr()
				switch string(k) {
				case "id":
					id = string(v)
				case "data-props":
					props = string(v)
				}
				if !more {
					break
				}
			}
			if id != "embedded-data" {
				continue
			}
			var info struct {
				Program struct {
					NicoliveProgramID, Status         string
					IsMemberOnly, IsPayProgram        bool
					IsPrivate, IsTest, IsFollowerOnly bool
				}
				UserProgramWatch struct{ IsCountryRestrictionTarget bool }
				Site             struct{ Relive struct{ WebSocketURL string } }
			}
			if json.Unmarshal([]byte(props), &info) != nil || info.Program.NicoliveProgramID != room {
				return "", errFormat
			}
			switch info.Program.Status {
			case "ENDED":
				return "", errEnded
			case "BEFORE_OPEN", "BEFORE_START", "RESERVED", "RELEASED":
				return "", fmt.Errorf("Niconico 节目尚未开播：%w", chat.ErrWaiting)
			case "ON_AIR":
			default:
				return "", errFormat
			}
			// A public show can be hosted by a paid channel and can limit
			// posting to followers. Check viewing restrictions on the show.
			p := info.Program
			if p.IsMemberOnly || p.IsPayProgram || p.IsPrivate || p.IsTest || p.IsFollowerOnly ||
				info.UserProgramWatch.IsCountryRestrictionTarget || info.Site.Relive.WebSocketURL == "" {
				return "", errAccess
			}
			// User-hosted programs and official broadcasts use distinct watch paths.
			endpoint := info.Site.Relive.WebSocketURL
			if !validEndpoint(endpoint, "wss", "/wsapi/") && !validEndpoint(endpoint, "wss", "/unama/wsapi/") {
				return "", errFormat
			}
			return info.Site.Relive.WebSocketURL, nil
		}
	}
}

func write(ctx context.Context, ws *websocket.Conn, text string) error {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	if err := ws.Write(ctx, websocket.MessageText, []byte(text)); err != nil {
		return errNetwork
	}
	return nil
}

type notice struct {
	Type string
	Data struct {
		ViewURI, Code, Reason string
		KeepIntervalSec       int
	}
}

func watch(ctx context.Context, ws *websocket.Conn, view chan<- string) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	messages := make(chan notice, 1)
	var reader sync.WaitGroup
	reader.Go(func() {
		defer close(messages)
		for {
			deadline, stop := context.WithTimeout(ctx, 100*time.Second)
			typ, b, err := ws.Read(deadline)
			stop()
			if err != nil {
				return
			}
			var n notice
			if typ != websocket.MessageText || json.Unmarshal(b, &n) != nil {
				return
			}
			select {
			case <-ctx.Done():
				return
			case messages <- n:
			}
		}
	})
	defer func() { cancel(); reader.Wait() }()
	var ticker *time.Ticker
	defer func() {
		if ticker != nil {
			ticker.Stop()
		}
	}()
	var keep <-chan time.Time
	var current string
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-keep:
			if err := write(ctx, ws, `{"type":"keepSeat"}`); err != nil {
				return err
			}
		case m, ok := <-messages:
			if !ok {
				return errNetwork
			}
			switch m.Type {
			case "ping":
				if err := write(ctx, ws, `{"type":"pong"}`); err != nil {
					return err
				}
			case "seat":
				if m.Data.KeepIntervalSec < 1 || m.Data.KeepIntervalSec > 300 {
					return errFormat
				}
				if ticker != nil {
					ticker.Stop()
				}
				ticker = time.NewTicker(time.Duration(m.Data.KeepIntervalSec) * time.Second)
				keep = ticker.C
			case "messageServer":
				if !validEndpoint(m.Data.ViewURI, "https", "/api/view/") {
					return errFormat
				}
				if current == "" {
					current = m.Data.ViewURI
					view <- current
				} else if current != m.Data.ViewURI {
					return errNetwork
				}
			case "reconnect":
				return errNetwork
			case "error", "disconnect":
				reason := m.Data.Reason
				if reason == "" {
					reason = m.Data.Code
				}
				switch reason {
				case "END_PROGRAM":
					return errEnded
				case "TEMPORARILY_UNAVAILABLE", "SERVICE_TEMPORARILY_UNAVAILABLE":
					return errNetwork
				default:
					return errAccess
				}
			}
		}
	}
}

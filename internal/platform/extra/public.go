// Package extra contains read-only public-room clients. The only network
// destinations originate in the adapters, never in a pasted URL.
package extra

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/coder/websocket"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/chat"
)

type Emit = func(chat.Event)
type Report = func(string, string)

var client = &http.Client{Timeout: 12 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
var protocolError = fmt.Errorf("平台未返回有效的公开聊天数据，请检查房间或使用平台网页：%w", chat.ErrAction)

func request(ctx context.Context, address string, data []byte, out any) error {
	return requestWithDecoder(ctx, address, data, func(raw []byte) error { return json.Unmarshal(raw, out) })
}

func requestWithDecoder(ctx context.Context, address string, data []byte, decode func([]byte) error) error {
	method := http.MethodGet
	if data != nil {
		method = http.MethodPost
	}
	req, err := http.NewRequestWithContext(ctx, method, address, bytes.NewReader(data))
	if err != nil {
		return protocolError
	}
	req.Header.Set("Accept", "application/json")
	if data != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	switch req.URL.Host {
	case "api.chzzk.naver.com", "comm-api.game.naver.com":
		// Identify the guest reader on channel lookup and chat setup.
		// This is a fixed project identity, never a user or device ID.
		req.Header.Set("User-Agent", "OBSMultiDanmakuPlugin (+https://github.com/yuhan2680/OBSMultiDanmakuPlugin)")
	case "web.kick.com":
		req.Header.Set("Origin", "https://kick.com")
		req.Header.Set("Referer", "https://kick.com/")
	}
	resp, err := client.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return chat.ErrDataTransfer
	}
	defer resp.Body.Close()
	if wait := chat.ResponseWait(resp.StatusCode, resp.Header.Get("Retry-After")); wait != nil {
		return wait
	}
	if resp.StatusCode >= 500 {
		return chat.ErrServiceBusy
	}
	if resp.StatusCode != 200 {
		return fmt.Errorf("平台无法提供该房间的公开聊天（HTTP %d），请在网页核对：%w", resp.StatusCode, chat.ErrAction)
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, (2<<20)+1))
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return chat.ErrDataTransfer
	}
	if len(raw) > 2<<20 || decode(raw) != nil {
		return protocolError
	}
	return nil
}

func dial(ctx context.Context, endpoint, origin string) (*websocket.Conn, error) {
	return dialWithClient(ctx, client, endpoint, origin)
}

func dialWithClient(ctx context.Context, httpClient *http.Client, endpoint, origin string) (*websocket.Conn, error) {
	connect, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()
	ws, resp, err := websocket.Dial(connect, endpoint, &websocket.DialOptions{HTTPClient: httpClient, HTTPHeader: http.Header{"Origin": []string{origin}}})
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if resp != nil {
			if wait := chat.ResponseWait(resp.StatusCode, resp.Header.Get("Retry-After")); wait != nil {
				return nil, wait
			}
			if resp.StatusCode >= 300 && resp.StatusCode < 500 {
				return nil, protocolError
			}
		}
		return nil, chat.ErrChatHandshake
	}
	ws.SetReadLimit(2 << 20)
	return ws, nil
}

func write(ctx context.Context, ws *websocket.Conn, kind websocket.MessageType, msg []byte) error {
	deadline, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	return ws.Write(deadline, kind, msg)
}
func read(ctx context.Context, ws *websocket.Conn, timeout time.Duration) ([]byte, error) {
	deadline, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	_, data, err := ws.Read(deadline)
	return data, err
}

// Package obs connects to a local OBS Studio instance using obs-websocket v5.
package obs

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/coder/websocket"
)

type StreamState string

const (
	Starting     StreamState = "OBS_WEBSOCKET_OUTPUT_STARTING"
	Started      StreamState = "OBS_WEBSOCKET_OUTPUT_STARTED"
	Stopping     StreamState = "OBS_WEBSOCKET_OUTPUT_STOPPING"
	Stopped      StreamState = "OBS_WEBSOCKET_OUTPUT_STOPPED"
	Reconnecting StreamState = "OBS_WEBSOCKET_OUTPUT_RECONNECTING"
	Reconnected  StreamState = "OBS_WEBSOCKET_OUTPUT_RECONNECTED"
)

const ioTimeout = 5 * time.Second

var errProtocol = errors.New("OBS 返回了不兼容的 WebSocket v5 数据")
var errDisconnected = errors.New("OBS WebSocket 已断开，请重新连接")
var errTimeout = errors.New("OBS 响应超时，请检查本机 OBS 的状态")
var ErrNotReady = errors.New("OBS 正在初始化，请稍后重试")

type frame struct {
	Op   int             `json:"op"`
	Data json.RawMessage `json:"d"`
}
type response struct {
	Type   string `json:"requestType"`
	ID     string `json:"requestId"`
	Status struct {
		Success bool `json:"result"`
		Code    int  `json:"code"`
	} `json:"requestStatus"`
	Data json.RawMessage `json:"responseData"`
}
type Client struct {
	ws      *websocket.Conn
	cancel  context.CancelFunc
	done    chan struct{}
	events  chan StreamState
	serial  atomic.Uint64
	mu      sync.Mutex
	pending map[string]chan response
}

// ParsePairing accepts the text inside the official OBS connection-info QR.
// LAN addresses shown by OBS must belong to a local interface. The socket
// itself always uses IPv4 loopback, independent of the hostname in the QR.
func ParsePairing(raw string) (int, string, error) {
	invalid := errors.New("请使用本机 OBS 显示的连接二维码或手动输入端口与密码")
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Scheme != "obsws" || u.User != nil || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" || len(raw) > 8192 {
		return 0, "", invalid
	}
	port, err := strconv.Atoi(u.Port())
	if err != nil || port < 1 || port > 65535 {
		return 0, "", invalid
	}
	host := u.Hostname()
	ip := net.ParseIP(host)
	local := strings.EqualFold(host, "localhost") || (ip != nil && ip.IsLoopback())
	if !local && ip != nil {
		addresses, err := net.InterfaceAddrs()
		if err != nil {
			return 0, "", invalid
		}
		for _, a := range addresses {
			if n, ok := a.(*net.IPNet); ok && n.IP.Equal(ip) {
				local = true
				break
			}
		}
	}
	if !local {
		return 0, "", invalid
	}
	path := strings.TrimPrefix(u.EscapedPath(), "/")
	if strings.Contains(path, "/") {
		return 0, "", invalid
	}
	password, err := url.PathUnescape(path)
	if err != nil || len(password) > 4096 {
		return 0, "", invalid
	}
	return port, password, nil
}

func challengeResponse(password, salt, challenge string) string {
	hash := func(s string) string {
		b := sha256.Sum256([]byte(s))
		return base64.StdEncoding.EncodeToString(b[:])
	}
	return hash(hash(password+salt) + challenge)
}

// Dial uses ctx for connection and identification. The returned client remains
// connected until Close or disconnection. No proxy or redirect is permitted.
func Dial(ctx context.Context, port int, password string) (*Client, error) {
	if port < 1 || port > 65535 || len(password) > 4096 {
		return nil, errors.New("OBS WebSocket 端口或密码长度无效")
	}
	ctx, cancel := context.WithTimeout(ctx, ioTimeout)
	defer cancel()
	httpClient := &http.Client{Transport: &http.Transport{}, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	ws, _, err := websocket.Dial(ctx, fmt.Sprintf("ws://127.0.0.1:%d/", port), &websocket.DialOptions{HTTPClient: httpClient, Subprotocols: []string{"obswebsocket.json"}})
	if err != nil {
		return nil, errors.New("无法连接本机 OBS，请启用 WebSocket 服务器并核对端口")
	}
	ws.SetReadLimit(256 << 10)
	if err = identify(ctx, ws, password); err != nil {
		ws.CloseNow()
		return nil, err
	}
	root, stop := context.WithCancel(context.Background())
	c := &Client{ws: ws, cancel: stop, events: make(chan StreamState, 16), done: make(chan struct{}), pending: map[string]chan response{}}
	go c.read(root)
	return c, nil
}

func receive(ctx context.Context, ws *websocket.Conn) (frame, error) {
	var f frame
	typ, data, err := ws.Read(ctx)
	if err != nil {
		return f, err
	}
	if typ != websocket.MessageText || json.Unmarshal(data, &f) != nil || len(f.Data) == 0 {
		return f, errProtocol
	}
	return f, nil
}
func send(ctx context.Context, ws *websocket.Conn, op int, data any) error {
	b, err := json.Marshal(struct {
		Op   int `json:"op"`
		Data any `json:"d"`
	}{op, data})
	if err != nil {
		return errProtocol
	}
	return ws.Write(ctx, websocket.MessageText, b)
}
func identify(ctx context.Context, ws *websocket.Conn, password string) error {
	f, err := receive(ctx, ws)
	var hello struct {
		RPC  int                               `json:"rpcVersion"`
		Auth *struct{ Challenge, Salt string } `json:"authentication"`
	}
	if err != nil || f.Op != 0 || json.Unmarshal(f.Data, &hello) != nil || hello.RPC < 1 {
		return errProtocol
	}
	id := map[string]any{"rpcVersion": 1, "eventSubscriptions": 64} // Outputs only
	if hello.Auth != nil {
		if hello.Auth.Salt == "" || hello.Auth.Challenge == "" {
			return errProtocol
		}
		if password == "" {
			return errors.New("OBS 已启用身份验证，请输入密码")
		}
		id["authentication"] = challengeResponse(password, hello.Auth.Salt, hello.Auth.Challenge)
	}
	if err = send(ctx, ws, 1, id); err != nil {
		return errDisconnected
	}
	f, err = receive(ctx, ws)
	if websocket.CloseStatus(err) == 4009 {
		return errors.New("OBS 认证失败，请核对 WebSocket 密码")
	}
	var ready struct {
		RPC int `json:"negotiatedRpcVersion"`
	}
	if err != nil || f.Op != 2 || json.Unmarshal(f.Data, &ready) != nil || ready.RPC != 1 {
		return errProtocol
	}
	return nil
}

func (c *Client) Done() <-chan struct{}      { return c.done }
func (c *Client) Events() <-chan StreamState { return c.events }
func (c *Client) Close()                     { c.cancel(); c.ws.CloseNow(); <-c.done }

func (c *Client) read(ctx context.Context) {
	defer close(c.done)
	defer close(c.events)
	defer c.ws.CloseNow()
	defer c.cancel()
	for {
		f, err := receive(ctx, c.ws)
		if err != nil {
			return
		}
		switch f.Op {
		case 5:
			var e struct {
				Type string `json:"eventType"`
				Data struct {
					State StreamState `json:"outputState"`
				} `json:"eventData"`
			}
			if json.Unmarshal(f.Data, &e) != nil {
				return
			}
			if e.Type != "StreamStateChanged" {
				continue
			}
			switch e.Data.State {
			case Starting, Started, Stopping, Stopped, Reconnecting, Reconnected:
				// Keep the latest transition under an unusually slow consumer.
				select {
				case c.events <- e.Data.State:
				default:
					select {
					case <-c.events:
					default:
					}
					c.events <- e.Data.State
				}
			}
		case 7:
			var r response
			if json.Unmarshal(f.Data, &r) != nil {
				return
			}
			c.mu.Lock()
			reply := c.pending[r.ID]
			c.mu.Unlock()
			if reply != nil {
				select {
				case reply <- r:
				default:
				}
			}
		}
	}
}

// The raw request method is private: callers can only read the profile fields
// below or explicitly set the one known local RTMP destination.
func (c *Client) request(ctx context.Context, typ string, data, out any) error {
	ctx, cancel := context.WithTimeout(ctx, ioTimeout)
	defer cancel()
	id := strconv.FormatUint(c.serial.Add(1), 10)
	reply := make(chan response, 1)
	c.mu.Lock()
	c.pending[id] = reply
	c.mu.Unlock()
	defer func() { c.mu.Lock(); delete(c.pending, id); c.mu.Unlock() }()
	req := map[string]any{"requestType": typ, "requestId": id}
	if data != nil {
		req["requestData"] = data
	}
	if err := send(ctx, c.ws, 6, req); err != nil {
		return errDisconnected
	}
	select {
	case <-ctx.Done():
		return errTimeout
	case <-c.done:
		return errDisconnected
	case r := <-reply:
		if r.Type != typ {
			return errProtocol
		}
		if !r.Status.Success {
			if r.Status.Code == 207 {
				return ErrNotReady
			}
			return fmt.Errorf("OBS 拒绝 %s（状态码 %d）", typ, r.Status.Code)
		}
		if out != nil && json.Unmarshal(r.Data, out) != nil {
			return errProtocol
		}
		return nil
	}
}

func (c *Client) StreamActive(ctx context.Context) (bool, error) {
	var r struct {
		Active *bool `json:"outputActive"`
	}
	if err := c.request(ctx, "GetStreamStatus", nil, &r); err != nil {
		return false, err
	}
	if r.Active == nil {
		return false, errProtocol
	}
	return *r.Active, nil
}
func serviceSettings(port int, key string) (map[string]any, error) {
	if port < 1 || port > 65535 || key == "" || len(key) > 4096 || strings.ContainsAny(key, "\x00\r\n") {
		return nil, errors.New("本机转推端口或推流密钥无效，请在 OBS 接入设置中生成密钥")
	}
	return map[string]any{"server": fmt.Sprintf("rtmp://127.0.0.1:%d/live", port), "key": key, "use_auth": false}, nil
}
func (c *Client) Configure(ctx context.Context, port int, key string) error {
	settings, err := serviceSettings(port, key)
	if err != nil {
		return err
	}
	active, err := c.StreamActive(ctx)
	if err != nil {
		return err
	}
	if active {
		return errors.New("请先在 OBS 停止推流，再写入本机服务器设置")
	}
	return c.request(ctx, "SetStreamServiceSettings", map[string]any{"streamServiceType": "rtmp_custom", "streamServiceSettings": settings}, nil)
}

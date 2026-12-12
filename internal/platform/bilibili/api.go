package bilibili

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptrace"
	"sync/atomic"
	"time"

	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/chat"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/jsoncheck"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/platform/bilisign"
)

const apiBase = "https://live-open.biliapi.com/v2/app/"

// A written start can succeed even if the response never reaches us.
// Do not silently repeat a non-idempotent start in this case.
var errStartUnknown = fmt.Errorf("未确认哔哩哔哩互动项目是否已启动，请在开放平台检查场次状态：%w", chat.ErrAction)

type credentials struct {
	appID                       int64
	accessKey, secret, identity string
}

type project struct {
	Game struct {
		ID string `json:"game_id"`
	} `json:"game_info"`
	WebSocket struct {
		Auth  string   `json:"auth_body"`
		Links []string `json:"wss_link"`
	} `json:"websocket_info"`
	Anchor struct {
		Room int64 `json:"room_id"`
	} `json:"anchor_info"`
}

func sign(req *http.Request, body []byte, cred credentials, now time.Time, nonce string) {
	bilisign.Sign(req, body, cred.accessKey, cred.secret, "1.0", now, nonce)
}

type api struct {
	base   string
	client *http.Client
	cred   credentials
}

func (a api) post(ctx context.Context, op string, body any, result *json.RawMessage) error {
	payload, err := json.Marshal(body)
	if err != nil {
		return errors.New("无法构造哔哩哔哩请求")
	}
	deadline, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(deadline, http.MethodPost, a.base+op, bytes.NewReader(payload))
	if err != nil {
		return errors.New("无法构造哔哩哔哩请求")
	}
	var nonce [16]byte
	rand.Read(nonce[:])
	sign(req, payload, a.cred, time.Now(), hex.EncodeToString(nonce[:]))
	var sent atomic.Bool
	if op == "start" {
		trace := &httptrace.ClientTrace{WroteRequest: func(info httptrace.WroteRequestInfo) {
			if info.Err == nil {
				sent.Store(true)
			}
		}}
		req = req.WithContext(httptrace.WithClientTrace(req.Context(), trace))
	}
	res, err := a.client.Do(req)
	if err != nil {
		if sent.Load() {
			return errStartUnknown
		}
		return errors.New("哔哩哔哩开放平台连接失败，请检查网络")
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		if op == "start" && res.StatusCode >= 500 {
			return errStartUnknown
		}
		if res.StatusCode == 429 || res.StatusCode >= 500 {
			return fmt.Errorf("哔哩哔哩服务暂不可用（HTTP %d）", res.StatusCode)
		}
		return fmt.Errorf("%w：开放平台拒绝请求（HTTP %d），请检查已批准的应用凭据", chat.ErrAction, res.StatusCode)
	}
	raw, err := io.ReadAll(io.LimitReader(res.Body, maxWire+1))
	var reply struct {
		Code *int            `json:"code"`
		Data json.RawMessage `json:"data"`
	}
	if err != nil || len(raw) > maxWire || !jsoncheck.Valid(raw) || json.Unmarshal(raw, &reply) != nil || reply.Code == nil {
		if op == "start" {
			return errStartUnknown
		}
		return errors.New("哔哩哔哩开放平台响应无效")
	}
	code := *reply.Code
	switch code {
	case 0:
	case 5000, 5001, 7003, 7000, 7001, 4009:
		return fmt.Errorf("哔哩哔哩服务暂不可用或项目已过期（%d）", code)
	default:
		return fmt.Errorf("%w：哔哩哔哩请求被拒绝（%d），请核对应用权限、身份码和系统时间", chat.ErrAction, code)
	}
	if result != nil {
		*result = reply.Data
	}
	return nil
}

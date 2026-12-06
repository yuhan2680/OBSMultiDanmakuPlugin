package bilibili

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/md5"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/chat"
)

const apiBase = "https://live-open.biliapi.com/v2/app/"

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
	hash := md5.Sum(body) // Bilibili's required content checksum. Authentication uses HMAC-SHA256.
	fields := [][2]string{
		{"x-bili-accesskeyid", cred.accessKey},
		{"x-bili-content-md5", hex.EncodeToString(hash[:])},
		{"x-bili-signature-method", "HMAC-SHA256"},
		{"x-bili-signature-nonce", nonce},
		{"x-bili-signature-version", "1.0"},
		{"x-bili-timestamp", strconv.FormatInt(now.Unix(), 10)},
	}
	lines := make([]string, 0, len(fields))
	for _, f := range fields {
		req.Header.Set(f[0], f[1])
		lines = append(lines, f[0]+":"+f[1])
	}
	mac := hmac.New(sha256.New, []byte(cred.secret))
	mac.Write([]byte(strings.Join(lines, "\n")))
	req.Header.Set("Authorization", hex.EncodeToString(mac.Sum(nil)))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
}

type api struct {
	base   string
	client *http.Client
	cred   credentials
}

func (a api) post(ctx context.Context, op string, body any, result any) error {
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
	res, err := a.client.Do(req)
	if err != nil {
		return errors.New("哔哩哔哩开放平台连接失败，请检查网络")
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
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
	if err != nil || len(raw) > maxWire || json.Unmarshal(raw, &reply) != nil || reply.Code == nil {
		return errors.New("哔哩哔哩开放平台响应无效")
	}
	code := *reply.Code
	if op == "end" && (code == 7000 || code == 7003) {
		return nil
	}
	switch code {
	case 0:
	case 5000, 5001, 7003, 7000, 7001, 4009:
		return fmt.Errorf("哔哩哔哩服务暂不可用或项目已过期（%d）", code)
	default:
		return fmt.Errorf("%w：哔哩哔哩请求被拒绝（%d），请核对应用权限、身份码和系统时间", chat.ErrAction, code)
	}
	if result != nil && json.Unmarshal(reply.Data, result) != nil {
		return errors.New("哔哩哔哩项目响应无效")
	}
	return nil
}

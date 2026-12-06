package media

import (
	"context"
	"crypto/tls"
	"errors"
	"net"
	"time"

	"github.com/bluenviron/gortmplib/pkg/handshake"
)

var probes = make(chan struct{}, 3)

type ProbeResult struct {
	TLS       bool  `json:"tls"`
	ElapsedMS int64 `json:"elapsedMs"`
}

// Probe performs only C0/C1/C2 and S0/S1/S2. Never sends connect, publish,
// app path, signed query, key or audio/video, even for a running destination.
func (e *Engine) Probe(ctx context.Context, id, base string) (ProbeResult, error) {
	u, err := targetURL(id, base, "probe")
	if err != nil {
		return ProbeResult{}, err
	}
	select {
	case probes <- struct{}{}:
		defer func() { <-probes }()
	default:
		return ProbeResult{}, errors.New("已有接入点正在检查，请稍后重试")
	}
	ctx, cancel := context.WithTimeout(ctx, 6*time.Second)
	defer cancel()
	started := time.Now()
	secure := u.Scheme == "rtmps"
	port := u.Port()
	if port == "" {
		port = "1935"
		if secure {
			port = "443"
		}
	}
	conn, err := e.dial(ctx, "tcp", net.JoinHostPort(u.Hostname(), port))
	if err != nil {
		if errors.Is(err, errPrivate) {
			return ProbeResult{}, errPrivate
		}
		return ProbeResult{}, errors.New("无法连接推流节点，请检查地址、端口与网络")
	}
	defer conn.Close()
	stop := context.AfterFunc(ctx, func() { conn.Close() })
	defer stop()
	deadline, _ := ctx.Deadline()
	conn.SetDeadline(deadline)
	var transport net.Conn = conn
	if secure {
		cfg := &tls.Config{MinVersion: tls.VersionTLS12}
		if e.tlsConfig != nil {
			cfg = e.tlsConfig.Clone()
		}
		cfg.ServerName = u.Hostname()
		sock := tls.Client(conn, cfg)
		if err = sock.HandshakeContext(ctx); err != nil {
			return ProbeResult{}, errors.New("RTMPS 证书或 TLS 握手未通过，请检查平台地址")
		}
		transport = sock
	}
	if _, _, err = handshake.DoClient(transport, false, false); err != nil {
		return ProbeResult{}, errors.New("RTMP 握手未完成，请检查推流节点及端口")
	}
	return ProbeResult{secure, time.Since(started).Milliseconds()}, nil
}

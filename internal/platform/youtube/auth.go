package youtube

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"time"

	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/chat"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/platform/oauth"
	"golang.org/x/oauth2"
	"golang.org/x/oauth2/google"
	yt "google.golang.org/api/youtube/v3"
)

func config(c chat.Config) oauth2.Config {
	scope := yt.YoutubeReadonlyScope
	if c.SendEnabled {
		scope = yt.YoutubeForceSslScope
	}
	return oauth2.Config{ClientID: c.ClientID, ClientSecret: c.Secret("clientSecret"), Endpoint: google.Endpoint, Scopes: []string{scope}}
}

// Google Desktop OAuth accepts a bare loopback origin on an ephemeral port.
func Authorize(ctx context.Context, c chat.Config, _ string, launch func(string) error, _ <-chan chat.Callback) error {
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return errors.New("无法打开 Google 本机授权回调端口")
	}
	defer ln.Close()
	host := ln.Addr().String()
	callbacks := make(chan chat.Callback, 8)
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Host != host || r.URL.Path != "/" || r.Method != http.MethodGet {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("Content-Security-Policy", "default-src 'none'; frame-ancestors 'none'")
		q := r.URL.Query()
		if q.Get("state") == "" {
			http.Error(w, "Missing state", 400)
			return
		}
		select {
		case callbacks <- chat.Callback{State: q.Get("state"), Code: q.Get("code")}:
		default:
			http.Error(w, "Busy", 429)
			return
		}
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		io.WriteString(w, "已收到授权回调，请返回本机控制台查看结果。")
	})
	server := http.Server{Handler: handler, ReadHeaderTimeout: 5 * time.Second, WriteTimeout: 5 * time.Second, MaxHeaderBytes: 8192}
	go server.Serve(ln)
	defer server.Close()
	cfg := config(c)
	cfg.RedirectURL = "http://" + host
	return oauth.Authorize(ctx, c, cfg, launch, callbacks, oauth2.AccessTypeOffline, oauth2.SetAuthURLParam("prompt", "consent"))
}

func Revoke(ctx context.Context, c chat.Config) error {
	return oauth.Revoke(ctx, c, "https://oauth2.googleapis.com/revoke", true)
}

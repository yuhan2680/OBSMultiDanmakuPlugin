// Command partner runs an optional single-operator callback service behind a
// trusted HTTPS reverse proxy. It is not started by the desktop application.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/partner"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/partner/bililive"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/partner/interactive"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/partner/kick"
)

type callback interface {
	Register(*http.ServeMux)
	Cleanup(shutdown bool) error
}

type services struct {
	bili  *bililive.Server
	feeds []callback
}

func configure(mux *http.ServeMux, env func(string) string) (*services, error) {
	var svc services
	origin, err := partner.Origin(env("PARTNER_ORIGIN"))
	if err != nil {
		return nil, err
	}
	key := env("PARTNER_KEY")
	keys := map[string]bool{}
	duplicate := errors.New("请为每个平台单独生成配对密钥")
	if env("BILI_CLIENT_ID") != "" || env("BILI_CLIENT_SECRET") != "" {
		area, _ := strconv.Atoi(env("BILI_AREA_ID"))
		svc.bili, err = bililive.NewServer(bililive.Config{Origin: origin, PairKey: key, ClientID: env("BILI_CLIENT_ID"), Secret: env("BILI_CLIENT_SECRET"), Business: env("BILI_BIZ_CODE"), Area: area, Approved: env("BILI_APPROVED") == "true"}, nil)
		if err != nil {
			return nil, err
		}
		keys[key] = true
		svc.bili.Register(mux)
	}
	if env("KICK_CHANNEL") != "" || env("KICK_CLIENT_ID") != "" || env("KICK_CLIENT_SECRET") != "" {
		pair := env("KICK_PAIR_KEY")
		if keys[pair] {
			return nil, duplicate
		}
		keys[pair] = true
		rewards := env("KICK_REWARDS")
		if rewards != "" && rewards != "true" && rewards != "false" {
			return nil, errors.New("KICK_REWARDS 只接受 true 或 false")
		}
		server, err := kick.NewServer(kick.Config{
			Room: env("KICK_CHANNEL"), PairKey: pair, ClientID: env("KICK_CLIENT_ID"),
			Secret: env("KICK_CLIENT_SECRET"), Rewards: rewards == "true",
		}, nil)
		if err != nil {
			return nil, errors.New("Kick 频道、配对密钥或应用设置无效")
		}
		svc.feeds = append(svc.feeds, server)
	}
	for _, cfg := range []interactive.Config{
		{Platform: "huya", WebRoom: env("HUYA_WEB_ROOM"), RoomID: env("HUYA_ROOM_ID"), HostID: env("HUYA_PROFILE_ID"), AppID: env("HUYA_APP_ID"), ExtUUID: env("HUYA_EXT_UUID"), Secret: env("HUYA_APP_SECRET"), PairKey: env("HUYA_PAIR_KEY"), Approved: env("HUYA_APPROVED") == "true"},
		{Platform: "douyin", WebRoom: env("DOUYIN_WEB_ROOM"), RoomID: env("DOUYIN_ROOM_ID"), Secret: env("DOUYIN_PUSH_SECRET"), PairKey: env("DOUYIN_PAIR_KEY"), Approved: env("DOUYIN_APPROVED") == "true"},
		{Platform: "kuaishou", WebRoom: env("KUAISHOU_WEB_ROOM"), RoomID: env("KUAISHOU_ROOM_CODE"), HostID: env("KUAISHOU_AUTHOR_OPEN_ID"), AppID: env("KUAISHOU_APP_ID"), Secret: env("KUAISHOU_APP_SECRET"), PairKey: env("KUAISHOU_PAIR_KEY"), Approved: env("KUAISHOU_APPROVED") == "true"},
	} {
		if cfg == (interactive.Config{Platform: cfg.Platform}) {
			continue
		}
		if keys[cfg.PairKey] {
			return nil, duplicate
		}
		keys[cfg.PairKey] = true
		s, err := interactive.NewServer(cfg)
		if err != nil {
			return nil, err
		}
		svc.feeds = append(svc.feeds, s)
	}
	if svc.bili == nil && len(svc.feeds) == 0 {
		return nil, errors.New("请先配置至少一个合作应用")
	}
	for _, f := range svc.feeds {
		f.Register(mux)
	}
	return &svc, nil
}

func (s *services) cleanup(shutdown bool) {
	if s.bili != nil {
		s.bili.Cleanup()
	}
	for _, f := range s.feeds {
		if f.Cleanup(shutdown) != nil {
			log.Print("官方事件清理失败，请核对应用订阅状态")
		}
	}
}

func main() {
	generate := flag.Bool("generate-key", false, "generate a private pairing key and exit")
	port := flag.Int("port", 17871, "loopback port behind the HTTPS reverse proxy")
	flag.Parse()
	if *generate {
		fmt.Println(partner.Key())
		return
	}
	if *port < 1 || *port > 65535 {
		log.Fatal("端口无效")
	}
	mux := http.NewServeMux()
	svc, err := configure(mux, os.Getenv)
	if err != nil {
		log.Fatal(err)
	}
	addr := net.JoinHostPort("127.0.0.1", strconv.Itoa(*port))
	listener, err := net.Listen("tcp4", addr)
	if err != nil {
		log.Fatal("无法监听本机回调端口")
	}
	app := http.Server{Handler: partner.Private(mux), ReadHeaderTimeout: 4 * time.Second, ReadTimeout: 8 * time.Second, WriteTimeout: 22 * time.Second, IdleTimeout: 30 * time.Second, MaxHeaderBytes: 16 << 10, ErrorLog: log.New(io.Discard, "", 0)}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	done := make(chan error, 1)
	go func() { done <- app.Serve(listener) }()
	log.Println("合作服务已启动，请通过已登记的 HTTPS 反向代理访问。")
	tick := time.NewTicker(30 * time.Second)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			shutdown, cancel := context.WithTimeout(context.Background(), 16*time.Second)
			defer cancel()
			shutdownErr := app.Shutdown(shutdown)
			svc.cleanup(true)
			if shutdownErr != nil {
				log.Fatal("回调服务关闭超时，请检查平台状态")
			}
			return
		case <-tick.C:
			svc.cleanup(false)
		case <-done:
			svc.cleanup(true)
			log.Fatal("回调服务已停止，请检查本机端口")
		}
	}
}

// Command partner runs an optional single-operator callback service behind a
// trusted HTTPS reverse proxy. It is not started by the desktop application.
package main

import (
	"context"
	"flag"
	"fmt"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/partner"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/partner/bililive"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"
)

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
	origin, key := os.Getenv("PARTNER_ORIGIN"), os.Getenv("PARTNER_KEY")
	area, _ := strconv.Atoi(os.Getenv("BILI_AREA_ID"))
	mux := http.NewServeMux()
	bili, err := bililive.NewServer(bililive.Config{Origin: origin, PairKey: key, ClientID: os.Getenv("BILI_CLIENT_ID"), Secret: os.Getenv("BILI_CLIENT_SECRET"), Business: os.Getenv("BILI_BIZ_CODE"), Area: area, Approved: os.Getenv("BILI_APPROVED") == "true"}, nil)
	if err != nil {
		log.Fatal(err)
	}
	bili.Register(mux)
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
			if app.Shutdown(shutdown) != nil {
				log.Fatal("回调服务关闭超时，请检查平台状态")
			}
			return
		case <-tick.C:
			bili.Cleanup()
		case <-done:
			log.Fatal("回调服务已停止，请检查本机端口")
		}
	}
}

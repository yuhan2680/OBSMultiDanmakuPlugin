package main

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"time"

	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/app"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/config"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/localui"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
func run() error {
	noBrowser := flag.Bool("no-browser", false, "在终端显示一次性控制台链接")
	recoverSettings := flag.Bool("recover-settings", false, "备份现有设置文件，使用安全默认值")
	flag.Parse()
	addr := fmt.Sprintf("127.0.0.1:%d", config.UIPort)
	listener, err := net.Listen("tcp4", addr)
	if err != nil {
		return fmt.Errorf("无法启动控制台，端口 %d 已占用。如果程序已运行，请在原程序窗口按回车重新打开控制台", config.UIPort)
	}
	defer listener.Close()
	dir, err := os.UserConfigDir()
	if err != nil {
		return errors.New("无法确定当前用户的配置目录")
	}
	store, err := config.Open(filepath.Join(dir, config.Service), *recoverSettings)
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	controller := app.New(store, openBrowser)
	ui := localui.New(controller, addr, stop)
	server := &http.Server{Handler: ui, ReadTimeout: 10 * time.Second, ReadHeaderTimeout: 4 * time.Second, IdleTimeout: 60 * time.Second, MaxHeaderBytes: 16 << 10,
		BaseContext: func(net.Listener) context.Context { return ctx }, ErrorLog: log.New(os.Stderr, "HTTP: ", 0)}
	result := make(chan error, 1)
	go func() { result <- server.Serve(listener) }()
	browse := func() {
		u := ui.BrowserURL()
		if *noBrowser || openBrowser(u) != nil {
			fmt.Println("请在本机浏览器打开此一次性链接（两分钟内有效）：")
			fmt.Println(u)
		}
	}
	fmt.Println("多平台直播控制台 · 关闭浏览器后程序继续运行。按回车重新打开控制台，按 Ctrl+C 退出。")
	browse()
	go func() {
		sc := bufio.NewScanner(os.Stdin)
		for sc.Scan() && ctx.Err() == nil {
			browse()
		}
	}()
	select {
	case <-ctx.Done():
	case err = <-result:
		stop()
	}
	done := make(chan struct{})
	go func() {
		controller.Close()
		shutdown, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		server.Shutdown(shutdown)
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(9 * time.Second):
		server.Close()
		return errors.New("关闭超时，已结束本机连接，请在平台检查直播状态")
	}
	if err != nil && !errors.Is(err, http.ErrServerClosed) {
		return errors.New("本机控制台已停止监听")
	}
	return nil
}

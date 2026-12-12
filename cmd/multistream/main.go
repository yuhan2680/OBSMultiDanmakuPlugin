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
	"strconv"
	"sync/atomic"
	"time"

	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/app"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/config"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/desktop"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/localui"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/platform/extra"
)

func main() {
	if len(os.Args) == 3 && os.Args[1] == "-acfun-chat" {
		os.Exit(extra.AcFunWorker(os.Args[2]))
	}
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
func run() (resultErr error) {
	child := len(os.Args) > 1 && os.Args[1] == "-live-check-child"
	if child {
		os.Args = append(os.Args[:1], os.Args[2:]...)
	}
	check := flag.Bool("live-check", false, "独立实播联调，凭据只保存在内存，退出后写入脱敏报告")
	review := flag.Bool("review", false, "离线复核实播联调和播放器比对的两份 JSON 报告")
	syncCheck := flag.Bool("sync-check", false, "离线测量同步测试片录屏的音画偏差，后接本机录像文件")
	players := flag.Bool("players", false, "与 -sync-check 配合，依次比较本机、YouTube、哔哩哔哩和 Twitch 的录屏")
	ffmpeg := flag.Bool("ffmpeg", false, "与 -sync-check 配合，使用已安装的 FFmpeg 解码")
	jsonResult := flag.Bool("json", false, "与 -sync-check 或 -review 配合，在终端输出不含文件名的 JSON")
	uiPort := flag.Int("ui-port", config.UIPort, "本机控制台端口，其他端口使用独立的实例目录，0 由系统分配")
	noBrowser := flag.Bool("no-browser", false, "在终端显示一次性控制台链接")
	minimized := flag.Bool("minimized", false, "仅在 Windows 系统托盘启动")
	noTray := flag.Bool("no-tray", false, "在 Windows 使用终端，不添加托盘图标")
	autostart := flag.String("autostart", "", "Windows 登录时启动：on / off / status")
	recoverSettings := flag.Bool("recover-settings", false, "备份现有设置文件，使用安全默认值")
	flag.Parse()
	if *review {
		if child || *check || *autostart != "" || *recoverSettings || *syncCheck || *ffmpeg || *players {
			return errors.New("联调复核需单独运行")
		}
		return reviewCommand(os.Stdout, flag.Args(), *jsonResult, chooseReport)
	}
	if *syncCheck {
		if child || *check || *autostart != "" || *recoverSettings {
			return errors.New("音画检查需单独运行")
		}
		if *players {
			return playersCommand(flag.Args(), *ffmpeg, *jsonResult)
		}
		return syncCommand(flag.Args(), *ffmpeg, *jsonResult)
	}
	if *ffmpeg || *jsonResult || *players {
		return errors.New("请配合 -sync-check 使用")
	}
	if child && !*check {
		return errors.New("缺少联调参数")
	}
	if *check {
		if *autostart != "" || *recoverSettings {
			return errors.New("联调不可修改登录启动或恢复常用设置")
		}
		if *uiPort == config.UIPort {
			*uiPort = 17864
		}
	}
	if *uiPort < 0 || *uiPort > 65535 {
		return errors.New("控制台端口范围为 0 至 65535")
	}
	if *autostart != "" {
		if *uiPort != config.UIPort {
			return errors.New("登录启动选项仅适用于默认控制台实例")
		}
		return startupCommand(*autostart)
	}
	if *check && !child {
		return superviseCheck()
	}
	var dir string
	if !*check {
		user, err := os.UserConfigDir()
		if err != nil {
			return errors.New("无法确定当前用户的配置目录")
		}
		dir = filepath.Join(user, config.Service)
	}
	addr := fmt.Sprintf("127.0.0.1:%d", *uiPort)
	listener, err := net.Listen("tcp4", addr)
	if !*check && *uiPort != config.UIPort {
		port := *uiPort
		if err == nil {
			port = listener.Addr().(*net.TCPAddr).Port
		}
		dir = filepath.Join(dir, "instances", strconv.Itoa(port))
	}
	if err != nil {
		if *check {
			return fmt.Errorf("联调端口 %d 已使用，请换一个 -ui-port 并核对 Twitch 应用回调地址", *uiPort)
		}
		if !*recoverSettings {
			// A second double-click may overlap the first process's initialization.
			for range 6 {
				if desktop.Activate(dir) {
					fmt.Println("已通知正在运行的直播台打开控制台。")
					return nil
				}
				time.Sleep(80 * time.Millisecond)
			}
		}
		return fmt.Errorf("无法启动控制台，端口 %d 已占用。请检查占用程序，恢复设置前请先退出当前实例", *uiPort)
	}
	defer listener.Close()
	var store *config.Store
	if *check {
		store, err = checkStore()
		if err == nil {
			dir = store.Directory()
			fmt.Println("独立实播联调 · 临时方案 · 不会自动开播。请在平台核对可见范围，使用专用 OBS 场景。")
			fmt.Printf("Twitch 回调 http://localhost:%d/oauth/twitch\n", listener.Addr().(*net.TCPAddr).Port)
		}
	} else {
		store, err = config.Open(dir, *recoverSettings)
	}
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	addr = listener.Addr().String()
	controller := app.NewAtPort(store, openBrowser, listener.Addr().(*net.TCPAddr).Port)
	exit := stop
	closed := false
	if *check {
		var requested atomic.Int64
		exit = func() { requested.CompareAndSwap(0, time.Now().UnixNano()); stop() }
		defer func() {
			h := handoff{Report: controller.Check.Snapshot(), UIPort: listener.Addr().(*net.TCPAddr).Port, MediaPorts: controller.Check.Ports(), CallbackPorts: controller.Check.CallbackPorts(), ExitRequestedNS: requested.Load(), Closed: closed}
			if err := h.write(); err != nil {
				resultErr = errors.New("本机联调记录写入失败")
			}
		}()
	}
	if store.Settings().Automation.ArmOnLaunch {
		if err := controller.Session(true); err != nil {
			fmt.Fprintln(os.Stderr, "自动待命未启动：", err)
		}
	}
	ui := localui.New(controller, addr, exit)
	server := &http.Server{Handler: ui, ReadTimeout: 10 * time.Second, ReadHeaderTimeout: 4 * time.Second, IdleTimeout: 60 * time.Second, MaxHeaderBytes: 16 << 10,
		BaseContext: func(net.Listener) context.Context { return ctx }, ErrorLog: log.New(os.Stderr, "HTTP: ", 0)}
	result := make(chan error, 1)
	go func() { result <- server.Serve(listener) }()
	browse := func(interactive bool) {
		u := ui.BrowserURL()
		if (!interactive && *noBrowser) || openBrowser(u) != nil {
			fmt.Println("请在本机浏览器打开此一次性链接（两分钟内有效）：")
			fmt.Println(u)
		}
	}
	activate, closeActivation, activationErr := desktop.ListenActivation(dir)
	if activationErr == nil {
		defer closeActivation()
	} else {
		fmt.Fprintln(os.Stderr, "单实例唤起不可用：", activationErr)
	}
	var tray *desktop.Tray
	var trayCommands <-chan desktop.Command
	if !*noTray && !*noBrowser {
		t, e := desktop.StartTray()
		if e == nil {
			tray = t
			trayCommands = tray.Commands
			defer tray.Close()
		} else if !errors.Is(e, desktop.ErrUnavailable) {
			fmt.Fprintln(os.Stderr, "系统托盘不可用：", e)
		}
	}
	fmt.Println("多平台直播控制台 · 关闭浏览器后程序继续运行。按回车重新打开控制台，按 Ctrl+C 退出。")
	if *minimized && tray != nil {
		desktop.HideOwnConsole()
	} else {
		browse(false)
	}
	go func() {
		sc := bufio.NewScanner(os.Stdin)
		for sc.Scan() && ctx.Err() == nil {
			browse(false)
		}
	}()
	actions := desktopActions{app: controller, browse: func() { browse(true) }, exit: exit}
	var raised time.Time
running:
	for {
		select {
		case <-ctx.Done():
			break running
		case err = <-result:
			stop()
			break running
		case _, ok := <-activate:
			if !ok {
				activate = nil
				continue
			}
			if time.Since(raised) > time.Second {
				browse(false)
				raised = time.Now()
			}
		case command, ok := <-trayCommands:
			if !ok {
				trayCommands = nil
				continue
			}
			if failure := actions.handle(command); failure != nil {
				fmt.Fprintln(os.Stderr, failure)
				tray.NotifyError(failure.Error())
			}
		}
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
		closed = true
	case <-time.After(9 * time.Second):
		server.Close()
		return errors.New("关闭超时，已结束本机连接，请在平台检查直播状态")
	}
	if err != nil && !errors.Is(err, http.ErrServerClosed) {
		return errors.New("本机控制台已停止监听")
	}
	return nil
}

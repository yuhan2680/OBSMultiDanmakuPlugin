package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/config"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/livecheck"
)

// The supervisor does not handle console requests, OAuth or media. It waits
// for the real process to exit before testing that its listeners are gone.
// Only this short-lived handoff in the fresh workspace carries port numbers.
type handoff struct {
	Report          livecheck.Report
	UIPort          int
	MediaPorts      []int
	CallbackPorts   []int
	ExitRequestedNS int64
	Closed          bool
}

func (h handoff) write() error {
	f, err := os.OpenFile("check-result.json", os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	err = json.NewEncoder(f).Encode(h)
	return errors.Join(err, f.Close())
}

func checkPort(port int) bool {
	if port <= 0 || port > 65535 {
		return false
	}
	l, err := net.Listen("tcp4", "127.0.0.1:"+strconv.Itoa(port))
	if err != nil {
		return false
	}
	return l.Close() == nil
}

func (h handoff) finish(exited time.Time, clean, removed bool) livecheck.Report {
	r := h.Report
	x := &livecheck.Exit{
		Requested: h.ExitRequestedNS > 0, ControllerClosed: h.Closed, CleanExit: clean,
		UIReleased: checkPort(h.UIPort), MediaPorts: len(h.MediaPorts), RemovedProfile: removed,
	}
	processTime := exited.Sub(time.Unix(0, h.ExitRequestedNS))
	if x.Requested {
		x.ProcessMS = processTime.Milliseconds()
	}
	for _, port := range h.MediaPorts {
		if checkPort(port) {
			x.MediaReleased++
		}
	}
	x.CallbackPorts = len(h.CallbackPorts)
	for _, port := range h.CallbackPorts {
		if checkPort(port) {
			x.CallbackReleased++
		}
	}
	callbacksOK := x.CallbackPorts == x.CallbackReleased && (x.CallbackPorts > 0 || r.Channels["youtube"].Grants == 0)
	x.WithinBudget = x.Requested && x.ControllerClosed && x.CleanExit && processTime >= 0 && processTime <= 10*time.Second && x.UIReleased && x.MediaPorts > 0 && x.MediaPorts == x.MediaReleased && callbacksOK && removed
	r.Exit = x
	return r
}

func superviseCheck() error {
	self, err := os.Executable()
	if err != nil {
		return err
	}
	work, err := os.MkdirTemp("", "multistream-live-check-*")
	if err != nil {
		return errors.New("无法新建联调专用临时目录")
	}
	child := exec.Command(self, append([]string{"-live-check-child"}, os.Args[1:]...)...)
	child.Dir = work
	child.Stdin, child.Stdout, child.Stderr = os.Stdin, os.Stdout, os.Stderr
	interrupt := make(chan os.Signal, 1)
	signal.Notify(interrupt, os.Interrupt)
	defer signal.Stop(interrupt)
	if err = child.Start(); err != nil {
		_ = os.RemoveAll(work)
		return errors.New("启动独立联调程序失败")
	}
	done := make(chan error, 1)
	go func() { done <- child.Wait() }()
	select {
	case err = <-done:
	case <-interrupt:
		// Windows sends Ctrl+C to both processes in the console group.
		if runtime.GOOS != "windows" {
			_ = child.Process.Signal(os.Interrupt)
		}
		err = <-done
	}
	exited := time.Now()
	raw, readErr := os.ReadFile(filepath.Join(work, "check-result.json"))
	removed := os.RemoveAll(work) == nil
	if !removed {
		fmt.Fprintln(os.Stderr, "无法清理联调目录，请手动检查", work)
	}
	var h handoff
	if readErr != nil || json.Unmarshal(raw, &h) != nil || h.Report.Schema != livecheck.Schema {
		return errors.New("本次联调未完成，未生成有效记录")
	}
	report := h.finish(exited, err == nil, removed)
	path, saveErr := saveReportData("multistream-check-*.json", report)
	if saveErr != nil {
		return saveErr
	}
	fmt.Println("联调数据已保存到", path)
	if page, err := saveCheckPage(path, report); err == nil {
		fmt.Println("用浏览器打开试播记录", page)
	} else {
		fmt.Fprintln(os.Stderr, "无法写入离线试播记录，已保留 JSON 数据。")
	}
	if !report.Exit.WithinBudget {
		fmt.Println("未完成本机退出验收，请检查是否启动过转推并在控制台显式退出。")
	}
	if err != nil {
		return errors.New("联调程序异常结束，请核对平台状态")
	}
	return nil
}

type offlineReport interface{ WriteHTML(io.Writer) error }

func saveReportData(pattern string, report offlineReport) (string, error) {
	out, err := os.CreateTemp(".", pattern)
	if err != nil {
		if home, e := os.UserHomeDir(); e == nil {
			out, err = os.CreateTemp(home, pattern)
		}
	}
	if err != nil {
		return "", errors.New("报告无法保存，请在可写的文件夹启动")
	}
	enc := json.NewEncoder(out)
	enc.SetIndent("", "  ")
	if errors.Join(enc.Encode(report), out.Close()) != nil {
		_ = os.Remove(out.Name())
		return "", errors.New("报告写入失败")
	}
	path, err := filepath.Abs(out.Name())
	if err != nil {
		return out.Name(), nil
	}
	return path, nil
}

// Keep the portable JSON available even if there is no space for the
// companion report. Never replace an existing file beside the JSON.
func saveCheckPage(path string, report offlineReport) (string, error) {
	if !strings.HasSuffix(path, ".json") {
		return "", errors.New("无效的报告路径")
	}
	page := strings.TrimSuffix(path, ".json") + ".html"
	out, err := os.OpenFile(page, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return "", err
	}
	if err = errors.Join(report.WriteHTML(out), out.Close()); err != nil {
		_ = os.Remove(page)
		return "", err
	}
	return page, nil
}

func checkStore() (*config.Store, error) {
	// The OS chooses an unused port distinct from an existing regular OBS
	// relay. The relay only starts if the operator explicitly arms it.
	probe, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return nil, errors.New("无法分配本机推流测试端口")
	}
	port := probe.Addr().(*net.TCPAddr).Port
	defer probe.Close()
	work, err := os.Getwd()
	if err != nil {
		return nil, err
	}
	return config.OpenLiveCheck(work, port)
}

package livecheck

import (
	"bytes"
	"errors"
	"strings"
	"testing"
	"time"
)

func TestOfflineCheckPage(t *testing.T) {
	c := New(time.Date(2026, 12, 12, 10, 23, 11, 0, time.UTC))
	c.Mark("visibility", true)
	r := c.Snapshot()
	r.OS = "private-platform"
	r.Arch = "private-arch"
	r.Revision = strings.Repeat("x", 40)
	r.Manual["private-operator"] = true
	r.Channels["private-channel"] = Channel{}
	var out bytes.Buffer
	render := func() {
		t.Helper()
		out.Reset()
		if err := r.WriteHTML(&out); err != nil {
			t.Fatal(err)
		}
		for _, forbidden := range []string{"private-", "<script", "<img", "<iframe", "<link", "javascript:", "http://", "https://", "file://", "@import", "url(", "xxxx", "operatorChecks", "uiPortReleased", "127.0.0.1"} {
			if strings.Contains(out.String(), forbidden) {
				t.Fatal("unexpected report content", forbidden)
			}
		}
	}
	expect := func(parts ...string) {
		t.Helper()
		for _, part := range parts {
			if !strings.Contains(out.String(), part) {
				t.Fatal("missing", part)
			}
		}
	}
	render()
	expect("尚未记录到完整的三路连接", "尚无进程退出记录", "未记录到开放平台项目启动", "人工确认 1 / 17", "default-src 'none'", "本机离线记录")
	r.Exit = &Exit{WithinBudget: true, ControllerClosed: true, CleanExit: true, Requested: true, ProcessMS: 328, MediaPorts: 2, MediaReleased: 2, UIReleased: true, RemovedProfile: true}
	r.Revision = strings.Repeat("a", 40)
	r.Project = Project{Starts: 1, Heartbeats: 55, EndConfirmed: 1}
	r.Media = Span{TotalMS: 14410000, LongestMS: 14401001}
	r.Chat = Span{TotalMS: 62122, LongestMS: 62122}
	r.Gaps = 1
	render()
	expect("尚未同时在线", "4 小时 00 分 01 秒", "1 分 02 秒", "328 毫秒", "已在 10 秒内退出", "版本 aaaaaaaaaa", "2 / 2", "间隔超过 2.5 秒", "已记录项目结束确认")
	r.Combined = Span{TotalMS: 49900, LongestMS: 15500}
	render()
	expect("音画双轨待核对", "未能同时确认视频帧与音频包")
	r.AV = r.Media
	r.AVChat = r.Combined
	r.Project.EndUnconfirmed = 1
	r.Project.StartUnconfirmed = 1
	r.Exit.WithinBudget = false
	for k := range r.Manual {
		r.Manual[k] = true
	}
	r.Channels["youtube"] = Channel{WrittenBytes: 2048, Resumptions: 1, VideoFrames: 100, AudioPackets: 150}
	render()
	expect("尚未记录到单路恢复", "100 / 150")
	y := r.Channels["youtube"]
	y.Recovery = Recovery{Automatic: 1, LastWindowMS: 3456}
	y.Renewals, y.Rotations, y.FailedRenewals = 9, 4, 1
	r.Channels["youtube"] = y
	render()
	expect("三路推流与授权聊天曾同时在线", "15.50 秒", "人工确认 17 / 17", "2.0 KiB", "未满足本机退出", "存在未确认结束的 B 站项目")
	expect("3.46 秒", "单路自动重连成功")
	expect("未确认的 B 站启动请求", "启动未确认")
	expect("9 / 4 / 1", "YouTube 出现过授权续期失败")
	if strings.Contains(out.String(), "仍有未确认的观察项") || strings.Contains(out.String(), "尚未记录到单路恢复") {
		t.Fatal("contradictory actions")
	}
}

type fullDisk struct{}

func (fullDisk) Write([]byte) (int, error) { return 0, errors.New("full") }
func TestCheckPageIOAndUnits(t *testing.T) {
	if err := (Report{}).WriteHTML(fullDisk{}); err == nil {
		t.Fatal("ignored write failure")
	}
	for n, want := range map[uint64]string{0: "0 B", 1023: "1023 B", 1 << 20: "1.0 MiB", 3 << 29: "1.50 GiB"} {
		if got := bytesWritten(n); got != want {
			t.Fatal(n, got)
		}
	}
	for n, want := range map[int64]string{0: "0 秒", 999: "999 毫秒", 1250: "1.25 秒", 60000: "1 分 00 秒", 3600000: "1 小时 00 分 00 秒"} {
		if got := duration(n); got != want {
			t.Fatal(n, got)
		}
	}
}

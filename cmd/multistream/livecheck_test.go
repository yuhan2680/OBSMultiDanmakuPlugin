package main

import (
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/livecheck"
)

func TestCheckPageDoesNotReplaceFiles(t *testing.T) {
	dir := t.TempDir()
	jsonPath := filepath.Join(dir, "multistream-check-123.json")
	if err := os.WriteFile(jsonPath, []byte("preserve-json"), 0600); err != nil {
		t.Fatal(err)
	}
	r := livecheck.New(time.Now()).Snapshot()
	page, err := saveCheckPage(jsonPath, r)
	if err != nil || page != filepath.Join(dir, "multistream-check-123.html") {
		t.Fatal(page, err)
	}
	if raw, err := os.ReadFile(page); err != nil || !strings.Contains(string(raw), "试播记录") {
		t.Fatal(err)
	}
	if err := os.WriteFile(page, []byte("preserve-html"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := saveCheckPage(jsonPath, r); err == nil {
		t.Fatal("overwrote existing report")
	}
	if _, err := saveCheckPage(page, r); err == nil {
		t.Fatal("accepted unexpected input path")
	}
	for file, want := range map[string]string{page: "preserve-html", jsonPath: "preserve-json"} {
		if raw, err := os.ReadFile(file); err != nil || string(raw) != want {
			t.Fatal(file, err)
		}
	}
}

func TestSupervisorRequiresExplicitExitReleasedPortsAndCleanup(t *testing.T) {
	listen := func() (net.Listener, int) {
		l, err := net.Listen("tcp4", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		return l, l.Addr().(*net.TCPAddr).Port
	}
	ui, uiPort := listen()
	defer ui.Close()
	media, mediaPort := listen()
	defer media.Close()
	start := time.Now()
	h := handoff{Report: livecheck.New(start).Snapshot(), ExitRequestedNS: start.UnixNano(), Closed: true, UIPort: uiPort, MediaPorts: []int{mediaPort}}
	check := func(clean, removed bool, d time.Duration) *livecheck.Exit {
		return h.finish(start.Add(d), clean, removed).Exit
	}
	if x := check(true, true, time.Second); x.UIReleased || x.MediaReleased != 0 || x.WithinBudget {
		t.Fatal(x)
	}
	_ = ui.Close()
	if x := check(true, true, time.Second); !x.UIReleased || x.MediaReleased != 0 || x.WithinBudget {
		t.Fatal(x)
	}
	_ = media.Close()
	pending, callback := listen()
	defer pending.Close()
	h.CallbackPorts = []int{callback}
	if x := check(true, true, time.Second); x.WithinBudget || x.CallbackPorts != 1 || x.CallbackReleased != 0 {
		t.Fatal("active callback marked released", x)
	}
	pending.Close()
	h.CallbackPorts = nil
	h.Report.Channels["youtube"] = livecheck.Channel{Grants: 1}
	if check(true, true, time.Second).WithinBudget {
		t.Fatal("missing callback evidence")
	}
	h.CallbackPorts = []int{callback}
	if x := check(true, true, time.Second); !x.UIReleased || x.MediaReleased != 1 || !x.WithinBudget || x.ProcessMS != 1000 || x.CallbackReleased != 1 || x.CallbackPorts != 1 {
		t.Fatal(x)
	}
	if check(true, true, 10001*time.Millisecond).WithinBudget || check(false, true, time.Second).WithinBudget || check(true, false, time.Second).WithinBudget || check(true, true, -time.Second).WithinBudget {
		t.Fatal("credited an incomplete shutdown")
	}
	if check(true, true, 10*time.Second+time.Nanosecond).WithinBudget {
		t.Fatal("a fractional millisecond exceeded the exit deadline")
	}
	h.ExitRequestedNS = 0
	if check(true, true, time.Second).WithinBudget {
		t.Fatal("implicit shutdown counted as an explicit exit")
	}
	h.ExitRequestedNS = start.UnixNano()
	h.MediaPorts = nil
	if check(true, true, time.Second).WithinBudget {
		t.Fatal("no listener was exercised")
	}
}

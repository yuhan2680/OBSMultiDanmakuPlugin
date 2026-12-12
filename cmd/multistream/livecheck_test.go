package main

import (
	"net"
	"testing"
	"time"

	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/livecheck"
)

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
	if x := check(true, true, time.Second); !x.UIReleased || x.MediaReleased != 1 || !x.WithinBudget || x.ProcessMS != 1000 {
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

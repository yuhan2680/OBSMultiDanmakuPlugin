package overlay

import (
	"errors"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/chat"
	"sync/atomic"
	"testing"
	"time"
	"unsafe"
)

func TestHiddenDesktopWindow(t *testing.T) {
	d := newWindows(chat.NewBuffer(), t.TempDir(), false)
	manager := &Manager{d}
	defer manager.Close()
	s := manager.Status()
	if s.Error != "" || len(s.Monitors) == 0 {
		t.Skip("Windows desktop unavailable")
	}
	options := Options{Open: true}
	err := manager.Set("twitch", options)
	if errors.Is(err, errProtection) {
		if len(manager.Status().Windows) != 0 {
			t.Fatal("unprotected window retained")
		}
		t.Log("this desktop cannot enforce capture exclusion; default open correctly failed closed")
		options.AllowCapture = true
		options.ConfirmCapture = true
		err = manager.Set("twitch", options)
	}
	if err != nil {
		t.Fatal(err)
	}
	inspect := func(styleExpected uintptr) {
		t.Helper()
		d.mu.Lock()
		defer d.mu.Unlock()
		if err := d.dispatchLocked(func(s *desktop) {
			p := s.windows["twitch"]
			if ok, _, _ := user.NewProc("IsWindowVisible").Call(p.hwnd); ok != 0 {
				t.Error("test window became visible")
			}
			style, _, _ := user.NewProc("GetWindowLongW").Call(p.hwnd, ^uintptr(19))
			if style&(wsExTopmost|wsExLayered|wsExTransparent) != (wsExTopmost | wsExLayered | styleExpected) {
				t.Errorf("unexpected style %x", style)
			}
			var affinity uint32
			if ok, _, _ := getAffinity.Call(p.hwnd, uintptr(unsafe.Pointer(&affinity))); ok == 0 || (affinity == 0x11) == options.AllowCapture {
				t.Errorf("capture affinity %x", affinity)
			}
		}); err != nil {
			t.Fatal(err)
		}
	}
	inspect(wsExTransparent)
	if state := manager.Status().Windows["twitch"]; state.HotkeyAvailable || state.RaiseAvailable {
		t.Fatal("hidden fixture unexpectedly registered a system hotkey")
	}
	options.Editable = true
	options.Monitor = s.Monitors[0].ID
	if err = manager.Set("twitch", options); err != nil {
		t.Fatal(err)
	}
	inspect(0)
	if err = manager.Set("bili-twitch", options); err != nil {
		t.Fatal(err)
	}
	if len(manager.Status().Windows) != 2 {
		t.Fatal("independent windows unavailable")
	}
	if err = manager.Set("twitch", Options{}); err != nil {
		t.Fatal(err)
	}
	if len(manager.Status().Windows) != 1 {
		t.Fatal("close affected other window")
	}
	manager.Close()
	manager.Close()
}

func TestHiddenTransparentOverlay(t *testing.T) {
	d := newWindows(chat.NewBuffer(), t.TempDir(), false)
	manager := &Manager{d}
	defer manager.Close()
	if s := manager.Status(); s.Error != "" || len(s.Monitors) == 0 {
		t.Skip("Windows desktop unavailable")
	}
	style := &Style{Font: "系统默认", Size: 16, Weight: 500, Line: 1.3, Gap: 4, Text: "#efefef", Author: "#82ea9c", Time: "#aaaaaa", Background: "#162318", Youtube: "#dd4120", Bilibili: "#c565aa", Twitch: "#8680ff", Opacity: 90, BackgroundAlpha: 0, Border: "dashed", Shadow: true, Radius: 8, Outline: true, ShowHeader: true, ShowTime: true, ShowRoom: true, Align: "left", Limit: 200, Mode: "list", Speed: 120, Rows: 3, Area: 90}
	opts := Options{Open: true, Style: style}
	if err := manager.Set("bili-twitch", opts); errors.Is(err, errProtection) {
		t.Skip("capture exclusion unavailable")
	} else if err != nil {
		t.Fatal(err)
	}
	verify := func(fly bool) {
		d.mu.Lock()
		defer d.mu.Unlock()
		if err := d.dispatchLocked(func(s *desktop) {
			p := s.windows["bili-twitch"]
			if p == nil {
				t.Error("missing protected overlay")
				return
			}
			now := time.Now()
			p.rows = []line{{seq: 1, platform: "bilibili", body: "弹幕 emoji 🍃", author: "甲", received: now}, {seq: 2, platform: "twitch", body: "hello", author: "乙", received: now}}
			if !p.richPaint() {
				t.Error("layered drawing failed")
				return
			}
			var affinity uint32
			if ok, _, _ := getAffinity.Call(p.hwnd, uintptr(unsafe.Pointer(&affinity))); ok == 0 || affinity != 0x11 {
				t.Errorf("private rich window affinity %#x", affinity)
			}
			if vis, _, _ := user.NewProc("IsWindowVisible").Call(p.hwnd); vis != 0 {
				t.Error("test window became visible")
			}
			clearPixels, ink := 0, 0
			for _, v := range p.surface.pixels {
				if v == 0 {
					clearPixels++
				}
				if v>>24 == 255 && v&0xffffff != 0 {
					ink++
				}
			}
			if clearPixels == 0 || ink == 0 {
				t.Errorf("transparent/text pixels %d/%d", clearPixels, ink)
			}
			if fly && (len(p.flights) != 2 || p.flights[0].row == p.flights[1].row) {
				t.Error("fly mode did not schedule independent lanes")
			}
		}); err != nil {
			t.Fatal(err)
		}
	}
	verify(false)
	style.Mode = "fly"
	if err := manager.Set("bili-twitch", opts); err != nil {
		t.Fatal(err)
	}
	verify(true)
	opts.Editable = true
	if err := manager.Set("bili-twitch", opts); err != nil {
		t.Fatal(err)
	}
	verify(true)
	opts.Style = nil
	if err := manager.Set("bili-twitch", opts); err != nil {
		t.Fatal(err)
	}
	if len(manager.Status().Windows) != 1 {
		t.Error("basic surface did not reopen")
	}
}

func TestHiddenGroupsAndCaptureConsent(t *testing.T) {
	dir := t.TempDir()
	d := newWindows(chat.NewBuffer(), dir, false)
	m := &Manager{d}
	defer m.Close()
	if len(m.Status().Monitors) == 0 {
		t.Skip("Windows desktop unavailable")
	}
	o := Options{Open: true, AllowCapture: true}
	if err := m.Set("youtube", o); err == nil {
		t.Fatal("opening without capture consent")
	}
	o.ConfirmCapture = true
	if err := m.Set("youtube", o); err != nil {
		t.Skipf("desktop unavailable: %v", err)
	}
	if m.Status().Windows["youtube"].ConfirmCapture {
		t.Fatal("consent should not survive a command")
	}
	if err := m.Group("split", nil); errors.Is(err, errProtection) {
		t.Skip("private windows unavailable")
	} else if err != nil {
		t.Fatal(err)
	}
	d.mu.Lock()
	var before map[string]geometry
	d.dispatchLocked(func(d *desktop) {
		before = map[string]geometry{}
		for idx, id := range []string{"twitch", "bilibili"} {
			p := d.windows[id]
			size := dpi(p.hwnd)
			setPos.Call(p.hwnd, 0, uintptr(scale(20+220*idx, 96, size)), uintptr(scale(60, 96, size)), uintptr(scale(220, 96, size)), uintptr(scale(154, 96, size)), 0x14)
			d.remember(p)
			before[id] = d.layout[id]
		}
	})
	d.mu.Unlock()
	if err := m.Group("merged", nil); err != nil {
		t.Fatal(err)
	}
	wins := m.Status().Windows
	if len(wins) != 2 || !wins["bili-twitch"].Open || wins["bili-twitch"].AllowCapture || !wins["youtube"].AllowCapture {
		t.Fatal("incorrect merged group or privacy state")
	}
	if err := m.Group("split", nil); err != nil {
		t.Fatal(err)
	}
	wins = m.Status().Windows
	if len(wins) != 3 || !wins["bilibili"].Open || !wins["twitch"].Open || !wins["youtube"].Open {
		t.Fatal("split windows not restored")
	}
	d.mu.Lock()
	d.dispatchLocked(func(d *desktop) {
		for id, g := range before {
			d.remember(d.windows[id])
			current := d.layout[id]
			if abs(current.X-g.X) > 1 || abs(current.Y-g.Y) > 1 || abs(current.Width-g.Width) > 1 || abs(current.Height-g.Height) > 1 {
				t.Errorf("%s geometry changed: %+v vs %+v", id, current, g)
			}
		}
	})
	d.mu.Unlock()
}
func abs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}

type testGrant struct {
	*chat.Buffer
	active atomic.Value
}

func (g *testGrant) MixSession() string { return g.active.Load().(string) }
func TestHiddenYouTubeGrantRevocation(t *testing.T) {
	g := &testGrant{Buffer: chat.NewBuffer()}
	g.active.Store("")
	d := newWindows(g, t.TempDir(), false)
	m := &Manager{d}
	defer m.Close()
	if len(m.Status().Monitors) == 0 {
		t.Skip("no desktop")
	}
	if m.Group("youtube-twitch", nil) == nil {
		t.Fatal("unauthorized group was accepted")
	}
	if err := m.Set("kick", Options{Open: true, Editable: true}); errors.Is(err, errProtection) {
		t.Skip("capture exclusion unavailable")
	} else if err != nil {
		t.Fatal(err)
	}
	g.active.Store("approved")
	if err := m.Group("youtube-twitch", nil); errors.Is(err, errProtection) {
		t.Skip("capture exclusion unavailable")
	} else if err != nil {
		t.Fatal(err)
	}
	if !m.Status().Windows["youtube-twitch"].Open || !m.Status().Windows["bilibili"].Open {
		t.Fatal("authorized arrangement not applied")
	}
	if win := m.Status().Windows["kick"]; !win.Open || !win.Editable || win.AllowCapture {
		t.Fatal("private account grouping changed the independent Kick window")
	}
	if m.Set("youtube-twitch", Options{Open: true, AllowCapture: true, ConfirmCapture: true}) == nil {
		t.Fatal("capturable YouTube mixed group accepted")
	}
	g.active.Store("another-channel")
	// Flush the ordinary timer path. It destroys old windows even when the
	// replacement grant is also authorized.
	d.mu.Lock()
	d.dispatchLocked(func(d *desktop) { d.update() })
	d.mu.Unlock()
	current := m.Status().Windows
	if _, ok := current["youtube-twitch"]; ok {
		t.Fatal("old authorized window survived channel switch")
	}
	if !current["youtube"].Open || !current["twitch"].Open || current["youtube"].AllowCapture {
		t.Fatal("private separate windows were not restored")
	}
	if win := current["kick"]; !win.Open || !win.Editable || win.AllowCapture {
		t.Fatal("grant revocation changed the independent Kick window")
	}
}

func TestDisplayChangeWorkArea(t *testing.T) {
	work := rect{-1920, 38, 0, 1080}
	for _, tc := range []struct{ before, after rect }{
		{rect{-1803, 65, -1310, 408}, rect{-1803, 65, -1310, 408}},
		{rect{-1, -20, 399, 240}, rect{-400, 38, 0, 298}},
		{rect{-2712, 1022, -2260, 1249}, rect{-1920, 853, -1468, 1080}},
		{rect{-3000, 10, 100, 2000}, work},
	} {
		if got := fitWorkArea(tc.before, work); got != tc.after {
			t.Errorf("clamping %v gave %v, want %v", tc.before, got, tc.after)
		}
	}
}

func TestHiddenDisplayChangeRestoresTopmost(t *testing.T) {
	w := newWindows(chat.NewBuffer(), t.TempDir(), false)
	m := &Manager{w}
	defer m.Close()
	if len(m.Status().Monitors) == 0 {
		t.Skip("Windows desktop unavailable")
	}
	if err := m.Set("showroom", Options{Open: true}); errors.Is(err, errProtection) {
		t.Skip("capture exclusion unavailable")
	} else if err != nil {
		t.Fatal(err)
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	if err := w.dispatchLocked(func(d *desktop) {
		p := d.windows["showroom"]
		styles := func() uintptr {
			flags, _, _ := user.NewProc("GetWindowLongW").Call(p.hwnd, ^uintptr(19))
			return flags
		}
		// Only demote this test's hidden HWND. No global mode switch or
		// interaction with another process is needed to test either handler.
		for _, msg := range []uintptr{0x007e, 0x031e} {
			if ok, _, _ := setPos.Call(p.hwnd, ^uintptr(1), 0, 0, 0, 0, 0x13); ok == 0 || styles()&wsExTopmost != 0 {
				t.Error("could not demote hidden fixture")
				return
			}
			user.NewProc("SendMessageW").Call(p.hwnd, msg, 0, 0)
			want := uintptr(wsExTopmost | wsExTransparent | wsExNoActivate | wsExLayered)
			if d.windows[p.id] != p || styles()&want != want || !hasAffinity(p.hwnd, 0x11) {
				t.Errorf("transition %#x lost private TopMost or click-through state", msg)
				return
			}
			if visible, _, _ := user.NewProc("IsWindowVisible").Call(p.hwnd); visible != 0 {
				t.Error("transition revealed a hidden window")
			}
		}
		style := privateStyle(p.opts, p.id)
		label := parts(line{platform: p.id}, style)[0]
		if label.text != "[SHOWROOM] " || label.color != hex(style.Author) {
			t.Errorf("unexpected independent platform label: %+v", label)
		}
	}); err != nil {
		t.Fatal(err)
	}
}

func TestHiddenMonitorSelection(t *testing.T) {
	d := newWindows(chat.NewBuffer(), t.TempDir(), false)
	m := &Manager{d}
	defer m.Close()
	displays := m.Status().Monitors
	if len(displays) == 0 {
		t.Skip("no monitor available")
	}
	for _, display := range displays {
		if err := m.Set("twitch", Options{Open: true, Monitor: display.ID, Editable: true}); errors.Is(err, errProtection) {
			t.Skip("capture exclusion unavailable")
		} else if err != nil {
			t.Fatal(err)
		}
		if state := m.Status().Windows["twitch"]; !state.Open || state.Monitor != display.ID {
			t.Fatalf("could not move private window to monitor %d", display.ID)
		}
		var measured int
		d.mu.Lock()
		err := d.dispatchLocked(func(d *desktop) {
			h := d.windows["twitch"].hwnd
			if v, _, _ := user.NewProc("IsWindowVisible").Call(h); v != 0 {
				t.Error("test window visible")
			}
			if !hasAffinity(h, 0x11) {
				t.Error("excluded state lost after selecting monitor")
			}
			measured = dpi(h)
		})
		d.mu.Unlock()
		if err != nil {
			t.Fatal(err)
		}
		t.Logf("monitor %d accepted the hidden window at %d DPI", display.ID, measured)
	}
	t.Run("SwitchBetweenPhysicalOutputs", func(t *testing.T) {
		if len(displays) < 2 {
			t.Skip("one physical output; switching between physical outputs remains unverified")
		}
		if err := m.Set("twitch", Options{Open: true, Monitor: displays[0].ID}); err != nil {
			t.Fatal(err)
		}
		if got := m.Status().Windows["twitch"]; got.Monitor != displays[0].ID || got.Editable {
			t.Fatal("return to locked window on original monitor failed")
		}
	})
}

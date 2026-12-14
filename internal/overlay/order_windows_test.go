package overlay

import (
	"crypto/rand"
	"runtime"
	"testing"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

func TestOrderRateLimit(t *testing.T) {
	var state orderState
	now := time.Now()
	if !state.repair(17, now) || state.repair(17, now.Add(time.Minute)) {
		t.Fatal("repeatedly raising a covered pane")
	}
	if state.repair(0, now) || state.repair(17, now.Add(400*time.Millisecond)) || !state.repair(17, now.Add(time.Second)) {
		t.Fatal("debounce or new obstruction failed")
	}
	if !state.repair(99, now.Add(3*time.Second)) {
		t.Fatal("missed different obstruction")
	}
}

// All HWNDs belong to this test. No switch to the separate desktop and no
// window, keyboard or cursor operations on the operator's desktop.
func TestIsolatedTopmostRecovery(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	tid := uintptr(windows.GetCurrentThreadId())
	current := user.NewProc("GetThreadDesktop")
	original, _, _ := current.Call(tid)
	desk, _, e := user.NewProc("CreateDesktopW").Call(uintptr(unsafe.Pointer(wide("ChatOrder"+rand.Text()))), 0, 0, 0, 0x000F01FF, 0)
	if desk == 0 {
		t.Skipf("isolated desktop unavailable: %v", e)
	}
	defer user.NewProc("CloseDesktop").Call(desk)
	attach := user.NewProc("SetThreadDesktop")
	if ok, _, e := attach.Call(desk); ok == 0 {
		t.Skipf("cannot bind isolated desktop: %v", e)
	}
	defer attach.Call(original)
	if got, _, _ := current.Call(tid); got != desk || desk == original {
		t.Fatal("must run in an isolated desktop")
	}
	if !initializeClass() {
		t.Fatal("window class")
	}
	module, _, _ := getModuleHandle.Call(0)
	create := func(exstyle, style uintptr) uintptr {
		h, _, e := createWindow.Call(exstyle, uintptr(unsafe.Pointer(className)), 0, style, 20, 20, 280, 120, 0, 0, module, 0)
		if h == 0 {
			t.Fatalf("fixture: %v", e)
		}
		return h
	}
	o := Options{Open: true, Opacity: 100, Theme: "dark", FontSize: 16}
	h := create(styles(o))
	p := &pane{id: "kick", hwnd: h, opts: o}
	d := &desktop{windows: map[string]*pane{p.id: p}, show: true, driver: &winDriver{}}
	handles.Store(h, target{d, p})
	defer func() { handles.Delete(h); destroyWindow.Call(h); p.surface.close() }()
	if ok, _, _ := setAlpha.Call(h, 0, 255, 2); ok == 0 {
		t.Fatal("layered pane")
	}
	if applyCapture(h, false) != nil {
		t.Skip("capture exclusion unavailable")
	}
	showWindow.Call(h, 8)
	normal := create(0, wsPopup)
	defer destroyWindow.Call(normal)
	showWindow.Call(normal, 5)
	if blocker := blockingWindow(h); blocker != 0 {
		t.Fatal("ordinary window should remain below topmost")
	}
	above := create(wsExTopmost, wsPopup)
	defer destroyWindow.Call(above)
	showWindow.Call(above, 5)
	place := func(x uintptr) {
		t.Helper()
		if ok, _, _ := setPos.Call(above, ^uintptr(0), x, 20, 280, 120, 0x10); ok == 0 {
			t.Fatal("position fixture")
		}
	}
	place(360)
	if blockingWindow(h) != 0 {
		t.Fatal("detected non-overlapping window")
	}
	place(32)
	if blockingWindow(h) != above {
		t.Fatal("missed competing topmost")
	}
	active := user.NewProc("GetActiveWindow")
	before, _, _ := active.Call()
	p.opts.Editable = true
	now := time.Now()
	d.ensureOrder(now, false)
	if blockingWindow(h) != above {
		t.Fatal("automatic raise during editing")
	}
	p.opts.Editable = false
	d.ensureOrder(now.Add(time.Second), false)
	assert := func() {
		t.Helper()
		if blockingWindow(h) != 0 || d.windows[p.id] != p {
			t.Fatal("failed to recover ordinary topmost")
		}
		if got, _, _ := active.Call(); got != before || got == h {
			t.Fatal("changed active window")
		}
		flags, _, _ := windowStyle.Call(h, ^uintptr(19))
		want := uintptr(wsExTopmost | wsExTransparent | wsExNoActivate | wsExLayered)
		if flags&want != want || !hasAffinity(h, 0x11) {
			t.Fatal("lost private or click-through state")
		}
	}
	assert()
	place(32)
	if blockingWindow(h) != above {
		t.Fatal("could not repeat overlapping window")
	}
	// The same window can move above us again before the next poll.
	// Keep the cooldown, then repair even without a clear poll in between.
	d.ensureOrder(now.Add(1400*time.Millisecond), false)
	if blockingWindow(h) != above {
		t.Fatal("automatic raise ignored the cooldown")
	}
	d.ensureOrder(now.Add(2*time.Second), false)
	assert()
	place(32)
	if blockingWindow(h) != above {
		t.Fatal("could not cover the pane before the manual restore")
	}
	d.ensureOrder(now.Add(2100*time.Millisecond), true)
	assert()
	// Only this private desktop is used. The competing window remains topmost.
	if style, _, _ := windowStyle.Call(above, ^uintptr(19)); style&wsExTopmost == 0 {
		t.Fatal("altered the competing window")
	}
	t.Log("ordinary and overlapping topmost control, automatic/manual recovery, active HWND, click-through and WDA exclusion verified")
}

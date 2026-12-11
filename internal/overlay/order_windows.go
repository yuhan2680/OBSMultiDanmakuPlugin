package overlay

import (
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	previousWindow     = user.NewProc("GetWindow")
	windowStyle        = user.NewProc("GetWindowLongW")
	visibleWindow      = user.NewProc("IsWindowVisible")
	minimizedWindow    = user.NewProc("IsIconic")
	dwmWindowAttribute = windows.NewLazySystemDLL("dwmapi.dll").NewProc("DwmGetWindowAttribute")
)

const (
	checkOrderInterval = 300 * time.Millisecond
	hotkeyEdit         = 1
	hotkeyRaise        = 2
)

// A foreground change or a later HWND_TOPMOST request can put a game above
// an already topmost chat pane. Repair only a new overlap. Do not repeatedly
// compete with windows that the OS keeps at a higher level.
type orderState struct {
	blocker uintptr
	raised  time.Time
}

func (o *orderState) repair(blocker uintptr, now time.Time) bool {
	if blocker == 0 {
		o.blocker = 0
		return false
	}
	if o.blocker == blocker || now.Sub(o.raised) < time.Second {
		return false
	}
	o.blocker = blocker
	o.raised = now
	return true
}

func visibleBounds(hwnd uintptr) (rect, bool) {
	var r rect
	if shown, _, _ := visibleWindow.Call(hwnd); shown == 0 {
		return r, false
	}
	if iconic, _, _ := minimizedWindow.Call(hwnd); iconic != 0 {
		return r, false
	}
	if ok, _, _ := windowRect.Call(hwnd, uintptr(unsafe.Pointer(&r))); ok == 0 {
		return r, false
	}
	return r, r.Left < r.Right && r.Top < r.Bottom
}

func blockingWindow(hwnd uintptr) uintptr {
	bounds, ok := visibleBounds(hwnd)
	if !ok {
		return 0
	}
	if flags, _, _ := windowStyle.Call(hwnd, ^uintptr(19)); flags&wsExTopmost == 0 {
		return hwnd
	}
	// Check only the Z order, styles and bounds of windows above ours on the
	// same desktop. No process access, hooks, focus requests or title reads.
	cursor := hwnd
	for i := 0; i < 128; i++ {
		prev, _, _ := previousWindow.Call(cursor, 3) // GW_HWNDPREV
		if prev == 0 || prev == cursor || prev == hwnd {
			return 0
		}
		cursor = prev
		if _, own := handles.Load(prev); own {
			continue
		}
		flags, _, _ := windowStyle.Call(prev, ^uintptr(19)) // GWL_EXSTYLE
		if flags&wsExTopmost == 0 || flags&(wsExTransparent|wsExToolWindow|wsExNoActivate) != 0 {
			continue
		}
		r, ok := visibleBounds(prev)
		if !ok || r.Left >= bounds.Right || bounds.Left >= r.Right || r.Top >= bounds.Bottom || bounds.Top >= r.Bottom {
			continue
		}
		var cloaked uint32
		if hr, _, _ := dwmWindowAttribute.Call(prev, 14, uintptr(unsafe.Pointer(&cloaked)), unsafe.Sizeof(cloaked)); hr == 0 && cloaked != 0 {
			continue
		}
		return prev
	}
	return 0
}

func (d *desktop) ensureOrder(now time.Time, manual bool) {
	if !d.show || !manual && now.Sub(d.lastOrder) < checkOrderInterval {
		return
	}
	d.lastOrder = now
	for _, p := range d.windows {
		if !manual && (p.opts.Editable || !p.order.repair(blockingWindow(p.hwnd), now)) {
			continue
		}
		d.restorePresentation(p, false)
	}
}

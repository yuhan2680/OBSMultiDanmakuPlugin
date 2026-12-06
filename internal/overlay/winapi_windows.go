package overlay

import (
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/desktop/winui"
	"golang.org/x/sys/windows"
	"sort"
	"sync"
	"sync/atomic"
	"unsafe"
)

var (
	user              = windows.NewLazySystemDLL("user32.dll")
	gdi               = windows.NewLazySystemDLL("gdi32.dll")
	registerClass     = user.NewProc("RegisterClassExW")
	createWindow      = user.NewProc("CreateWindowExW")
	destroyWindow     = user.NewProc("DestroyWindow")
	showWindow        = user.NewProc("ShowWindow")
	defProc           = user.NewProc("DefWindowProcW")
	getMessage        = user.NewProc("GetMessageW")
	translateMessage  = user.NewProc("TranslateMessage")
	dispatchMessage   = user.NewProc("DispatchMessageW")
	postMessage       = user.NewProc("PostMessageW")
	postQuit          = user.NewProc("PostQuitMessage")
	loadCursor        = user.NewProc("LoadCursorW")
	setStyle          = user.NewProc("SetWindowLongW")
	setPos            = user.NewProc("SetWindowPos")
	windowRect        = user.NewProc("GetWindowRect")
	clientRect        = user.NewProc("GetClientRect")
	screenToClient    = user.NewProc("ScreenToClient")
	setAlpha          = user.NewProc("SetLayeredWindowAttributes")
	setAffinity       = user.NewProc("SetWindowDisplayAffinity")
	getAffinity       = user.NewProc("GetWindowDisplayAffinity")
	registerHotkey    = user.NewProc("RegisterHotKey")
	unregisterHotkey  = user.NewProc("UnregisterHotKey")
	setTimer          = user.NewProc("SetTimer")
	killTimer         = user.NewProc("KillTimer")
	invalidate        = user.NewProc("InvalidateRect")
	enumMonitors      = user.NewProc("EnumDisplayMonitors")
	monitorInfo       = user.NewProc("GetMonitorInfoW")
	monitorFromWindow = user.NewProc("MonitorFromWindow")
	threadDPI         = user.NewProc("SetThreadDpiAwarenessContext")
	dpiForWindow      = user.NewProc("GetDpiForWindow")
	dpiForMonitor     = windows.NewLazySystemDLL("shcore.dll").NewProc("GetDpiForMonitor")
	getModuleHandle   = windows.NewLazySystemDLL("kernel32.dll").NewProc("GetModuleHandleW")

	beginPaint    = user.NewProc("BeginPaint")
	endPaint      = user.NewProc("EndPaint")
	drawText      = user.NewProc("DrawTextW")
	fillRect      = user.NewProc("FillRect")
	createDC      = gdi.NewProc("CreateCompatibleDC")
	createBitmap  = gdi.NewProc("CreateCompatibleBitmap")
	selectObject  = gdi.NewProc("SelectObject")
	deleteObject  = gdi.NewProc("DeleteObject")
	deleteDC      = gdi.NewProc("DeleteDC")
	bitBlt        = gdi.NewProc("BitBlt")
	createBrush   = gdi.NewProc("CreateSolidBrush")
	createFont    = gdi.NewProc("CreateFontW")
	setTextColor  = gdi.NewProc("SetTextColor")
	setBkMode     = gdi.NewProc("SetBkMode")
	createDIB     = gdi.NewProc("CreateDIBSection")
	textExtent    = gdi.NewProc("GetTextExtentExPointW")
	flushGDI      = gdi.NewProc("GdiFlush")
	updateLayered = user.NewProc("UpdateLayeredWindow")
)

type point = winui.Point
type winMessage = winui.Message
type windowClass = winui.Class
type nativeMonitor struct {
	Size         uint32
	Bounds, Work rect
	Flags        uint32
	Device       [32]uint16
}
type paintStruct struct {
	DC                 uintptr
	Erase              int32
	Paint              rect
	Restore, IncUpdate int32
	Reserved           [32]byte
}
type minMax struct{ Reserved, MaxSize, MaxPos, MinTrack, MaxTrack point }

func wide(s string) *uint16 { p, _ := windows.UTF16PtrFromString(s); return p }

var className = wide("OBSMultiDanmaku_PrivateChat_1")
var initializeClass = sync.OnceValue(func() bool {
	module, _, _ := getModuleHandle.Call(0)
	cursor, _, _ := loadCursor.Call(0, 32512)
	c := windowClass{Proc: windows.NewCallback(wndProc), Instance: module, Cursor: cursor, ClassName: className}
	c.Size = uint32(unsafe.Sizeof(c))
	r, _, _ := registerClass.Call(uintptr(unsafe.Pointer(&c)))
	return r != 0
})
var enumerationID atomic.Uint64
var enumerations sync.Map
var monitorCallback = windows.NewCallback(func(h, dc, r, id uintptr) uintptr {
	list, ok := enumerations.Load(id)
	if !ok {
		return 0
	}
	info, ok := describeMonitor(h)
	if ok {
		p := list.(*[]display)
		*p = append(*p, info)
	}
	return 1
})

func describeMonitor(h uintptr) (display, bool) {
	var info nativeMonitor
	info.Size = uint32(unsafe.Sizeof(info))
	if ok, _, _ := monitorInfo.Call(h, uintptr(unsafe.Pointer(&info))); ok == 0 {
		return display{}, false
	}
	d := display{Monitor: Monitor{Name: windows.UTF16ToString(info.Device[:])}, work: info.Work, dpi: 96, primary: info.Flags&1 != 0}
	if dpiForMonitor.Find() == nil {
		var x, y uint32
		if res, _, _ := dpiForMonitor.Call(h, 0, uintptr(unsafe.Pointer(&x)), uintptr(unsafe.Pointer(&y))); res == 0 && x != 0 {
			d.dpi = int(x)
		}
	}
	return d, true
}
func monitors() []display {
	var list []display
	id := uintptr(enumerationID.Add(1))
	enumerations.Store(id, &list)
	enumMonitors.Call(0, 0, monitorCallback, id)
	enumerations.Delete(id)
	sort.Slice(list, func(i, j int) bool {
		if list[i].primary != list[j].primary {
			return list[i].primary
		}
		return list[i].Name < list[j].Name
	})
	for i := range list {
		list[i].ID = i + 1
	}
	return list
}
func dpi(hwnd uintptr) int {
	if dpiForWindow.Find() == nil {
		n, _, _ := dpiForWindow.Call(hwnd)
		if n > 0 {
			return int(n)
		}
	}
	return 96
}

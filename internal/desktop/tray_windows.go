package desktop

import (
	"errors"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/desktop/winui"
	"golang.org/x/sys/windows"
	"runtime"
	"sync"
	"unsafe"
)

var (
	user32           = windows.NewLazySystemDLL("user32.dll")
	kernel32         = windows.NewLazySystemDLL("kernel32.dll")
	notifyIcon       = windows.NewLazySystemDLL("shell32.dll").NewProc("Shell_NotifyIconW")
	createWindow     = user32.NewProc("CreateWindowExW")
	destroyWindow    = user32.NewProc("DestroyWindow")
	postMessage      = user32.NewProc("PostMessageW")
	defWindowProc    = user32.NewProc("DefWindowProcW")
	getMessage       = user32.NewProc("GetMessageW")
	dispatchMessage  = user32.NewProc("DispatchMessageW")
	postQuit         = user32.NewProc("PostQuitMessage")
	createPopup      = user32.NewProc("CreatePopupMenu")
	appendMenu       = user32.NewProc("AppendMenuW")
	destroyMenu      = user32.NewProc("DestroyMenu")
	selectMenu       = user32.NewProc("TrackPopupMenu")
	foreground       = user32.NewProc("SetForegroundWindow")
	instance         = kernel32.NewProc("GetModuleHandleW")
	trayClassName, _ = windows.UTF16PtrFromString("OBSMultiDanmaku.NotificationArea.1")
	taskbarMessage   = sync.OnceValue(func() uintptr {
		name, _ := windows.UTF16PtrFromString("TaskbarCreated")
		id, _, _ := user32.NewProc("RegisterWindowMessageW").Call(uintptr(unsafe.Pointer(name)))
		return id
	})
	registerTray = sync.OnceValue(func() bool {
		module, _, _ := instance.Call(0)
		c := winui.Class{ClassName: trayClassName, Instance: module, Proc: windows.NewCallback(trayProc)}
		c.Size = uint32(unsafe.Sizeof(c))
		res, _, _ := user32.NewProc("RegisterClassExW").Call(uintptr(unsafe.Pointer(&c)))
		return res != 0
	})
	trays sync.Map
)

const trayMessage = 0x8000 + 82

type iconData struct {
	Size               uint32
	Window             uintptr
	ID, Flags, Message uint32
	Icon               uintptr
	Tip                [128]uint16
	State, StateMask   uint32
	Info               [256]uint16
	Version            uint32
	InfoTitle          [64]uint16
	InfoFlags          uint32
	GUID               windows.GUID
	BalloonIcon        uintptr
}
type Tray struct {
	Commands <-chan Command
	send     chan Command
	hwnd     uintptr
	icon     uintptr
	added    bool // owned by the window thread
	done     chan struct{}
	once     sync.Once
}

func StartTray() (*Tray, error) {
	ch := make(chan Command, 8)
	t := &Tray{Commands: ch, send: ch, done: make(chan struct{})}
	ready := make(chan error, 1)
	go t.loop(ready, true)
	return t, <-ready
}
func (t *Tray) loop(ready chan<- error, visible bool) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	defer close(t.done)
	defer close(t.send)
	if !registerTray() {
		ready <- ErrUnavailable
		return
	}
	module, _, _ := instance.Call(0)
	h, _, _ := createWindow.Call(0, uintptr(unsafe.Pointer(trayClassName)), 0, 0, 0, 0, 0, 0, 0, 0, module, 0)
	if h == 0 {
		ready <- ErrUnavailable
		return
	}
	t.hwnd = h
	trays.Store(h, t)
	defer trays.Delete(h)
	defer destroyWindow.Call(h)
	t.icon, _, _ = user32.NewProc("LoadIconW").Call(0, 32512)
	if visible && !t.add() {
		ready <- errors.New("Windows 任务栏暂不可用")
		return
	}
	defer func() {
		if t.added {
			n := t.baseIcon()
			notifyIcon.Call(2, uintptr(unsafe.Pointer(&n)))
		}
	}()
	ready <- nil
	var m winui.Message
	for {
		r, _, _ := getMessage.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if int32(r) <= 0 {
			return
		}
		dispatchMessage.Call(uintptr(unsafe.Pointer(&m)))
	}
}
func (t *Tray) baseIcon() iconData {
	data := iconData{Window: t.hwnd, ID: 1}
	data.Size = uint32(unsafe.Sizeof(data))
	return data
}
func (t *Tray) add() bool {
	n := t.baseIcon()
	n.Flags = 1 | 2 | 4 | 0x80
	n.Message = trayMessage
	n.Icon = t.icon
	tip, _ := windows.UTF16FromString("OBS 多平台直播台")
	copy(n.Tip[:], tip)
	ok, _, _ := notifyIcon.Call(0, uintptr(unsafe.Pointer(&n)))
	if ok == 0 {
		return false
	}
	n.Version = 4
	if ok, _, _ := notifyIcon.Call(4, uintptr(unsafe.Pointer(&n))); ok == 0 {
		notifyIcon.Call(2, uintptr(unsafe.Pointer(&n)))
		return false
	}
	t.added = true
	return true
}
func (t *Tray) emit(cmd Command) {
	select {
	case t.send <- cmd:
	default:
	}
}
func (t *Tray) popup(x, y int16) {
	m, _, _ := createPopup.Call()
	if m == 0 {
		return
	}
	defer destroyMenu.Call(m)
	for _, item := range menu {
		if item.cmd == StartRelay || item.cmd == Exit {
			appendMenu.Call(m, 0x800, 0, 0)
		}
		label, _ := windows.UTF16PtrFromString(item.label)
		appendMenu.Call(m, 0, uintptr(item.cmd), uintptr(unsafe.Pointer(label)))
	}
	foreground.Call(t.hwnd)
	selected, _, _ := selectMenu.Call(m, 0x100|0x80|2, uintptr(x), uintptr(y), 0, t.hwnd, 0)
	postMessage.Call(t.hwnd, 0, 0, 0)
	if selected >= uintptr(OpenConsole) && selected <= uintptr(Exit) {
		t.emit(Command(selected))
	}
}
func trayProc(hwnd, msg, wParam, lParam uintptr) uintptr {
	if entry, ok := trays.Load(hwnd); ok {
		t := entry.(*Tray)
		switch msg {
		case trayMessage:
			switch uint16(lParam) {
			case 0x400, 0x401:
				t.emit(OpenConsole) // NIN_SELECT / NIN_KEYSELECT
			case 0x7b:
				t.popup(int16(wParam), int16(wParam>>16))
			}
			return 0
		case 0x10:
			user32.NewProc("EndMenu").Call()
			postQuit.Call(0)
			return 0
		default:
			if msg != 0 && msg == taskbarMessage() && t.added {
				t.add()
				return 0
			}
		}
	}
	r, _, _ := defWindowProc.Call(hwnd, msg, wParam, lParam)
	return r
}
func (t *Tray) Close() {
	t.once.Do(func() {
		select {
		case <-t.done:
			return
		default:
		}
		postMessage.Call(t.hwnd, 0x10, 0, 0)
		<-t.done
	})
}
func (t *Tray) NotifyError(msg string) {
	select {
	case <-t.done:
		return
	default:
	}
	n := t.baseIcon()
	n.Flags = 0x10 // NIF_INFO, only for results of explicit user actions
	n.InfoFlags = 2
	title, _ := windows.UTF16FromString("OBS 多平台直播台")
	info, _ := windows.UTF16FromString(msg)
	copy(n.InfoTitle[:len(n.InfoTitle)-1], title)
	copy(n.Info[:len(n.Info)-1], info)
	notifyIcon.Call(1, uintptr(unsafe.Pointer(&n)))
}

// Hide only an exclusive console. Do not hide a user's shell/terminal shared
// with other processes when they run multistream -minimized from a prompt.
func HideOwnConsole() {
	var ids [2]uint32
	n, _, _ := kernel32.NewProc("GetConsoleProcessList").Call(uintptr(unsafe.Pointer(&ids[0])), 2)
	if n != 1 || ids[0] != windows.GetCurrentProcessId() {
		return
	}
	h, _, _ := kernel32.NewProc("GetConsoleWindow").Call()
	if h != 0 {
		user32.NewProc("ShowWindow").Call(h, 0)
	}
}

package desktop

import (
	"errors"
	"path/filepath"
	"strings"
	"sync"
	"unsafe"

	"golang.org/x/sys/windows"
)

func activationName(dir string) (*uint16, string, error) {
	u, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		return nil, "", err
	}
	sid := u.User.Sid.String()
	n, err := windows.UTF16PtrFromString(`Local\OBSMultiDanmakuPlugin.OpenConsole.` + sid + "." + profileID(strings.ToLower(filepath.Clean(dir))))
	return n, sid, err
}

// An auto-reset event conveys only "open the local browser". The sender never
// receives a vault entry, bootstrap ticket or session credential.
func Activate(dir string) bool {
	n, _, err := activationName(dir)
	if err != nil {
		return false
	}
	h, err := windows.OpenEvent(windows.EVENT_MODIFY_STATE, false, n)
	if err != nil {
		return false
	}
	defer windows.CloseHandle(h)
	return windows.SetEvent(h) == nil
}
func ListenActivation(dir string) (<-chan struct{}, func(), error) {
	n, sid, err := activationName(dir)
	if err != nil {
		return nil, nil, err
	}
	sd, err := windows.SecurityDescriptorFromString("D:P(A;;GA;;;" + sid + ")")
	if err != nil {
		return nil, nil, err
	}
	attr := windows.SecurityAttributes{SecurityDescriptor: sd}
	attr.Length = uint32(unsafe.Sizeof(attr))
	h, err := windows.CreateEvent(&attr, 0, 0, n)
	if err != nil {
		// CreateEvent can return an existing, valid handle together with ERROR_ALREADY_EXISTS.
		if h != 0 {
			windows.CloseHandle(h)
		}
		return nil, nil, err
	}
	quit, err := windows.CreateEvent(nil, 1, 0, nil)
	if err != nil {
		windows.CloseHandle(h)
		return nil, nil, err
	}
	ch := make(chan struct{}, 1)
	done := make(chan struct{})
	go func() {
		defer close(done)
		defer close(ch)
		for {
			i, err := windows.WaitForMultipleObjects([]windows.Handle{quit, h}, false, windows.INFINITE)
			if err != nil || i != windows.WAIT_OBJECT_0+1 {
				return
			}
			select {
			case ch <- struct{}{}:
			default:
			}
		}
	}()
	return ch, sync.OnceFunc(func() { windows.SetEvent(quit); <-done; windows.CloseHandle(quit); windows.CloseHandle(h) }), nil
}

const startupKey = `Software\Microsoft\Windows\CurrentVersion\Run`
const startupValue = "OBSMultiDanmakuPlugin"

var errStartupLength = errors.New("程序路径过长，Windows 登录启动命令支持最多 260 个字符")

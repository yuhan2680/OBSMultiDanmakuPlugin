package desktop

import (
	"golang.org/x/sys/windows"
	"testing"
	"time"
)

func TestHiddenTrayWindow(t *testing.T) {
	ch := make(chan Command, 8)
	tray := &Tray{Commands: ch, send: ch, done: make(chan struct{})}
	ready := make(chan error, 1)
	go tray.loop(ready, false)
	if err := <-ready; err != nil {
		t.Skip("no Windows desktop")
	}
	defer tray.Close()
	if tray.added {
		t.Fatal("test added a visible tray icon")
	}
	postMessage.Call(tray.hwnd, trayMessage, 0, 0x401)
	select {
	case cmd := <-tray.Commands:
		if cmd != OpenConsole {
			t.Fatal(cmd)
		}
	case <-time.After(time.Second):
		t.Fatal("keyboard selection not dispatched")
	}
	tray.Close()
}
func TestStartupPathQuoting(t *testing.T) {
	dir := `C:\程序 目录\A & B\multistream.exe`
	cmd, err := startupCommand(dir)
	if err != nil {
		t.Fatal(err)
	}
	args, err := windows.DecomposeCommandLine(cmd)
	if err != nil || len(args) != 2 || args[0] != dir || args[1] != "-minimized" {
		t.Fatal("incorrect startup command", args, err)
	}
	if _, err = startupCommand("multistream.exe"); err == nil {
		t.Fatal("relative path accepted")
	}
}

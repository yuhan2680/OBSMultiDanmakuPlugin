//go:build windows

package obs

import (
	"errors"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

func requireOBSClosed() error {
	snapshot, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return errors.New("无法确认 OBS 已退出")
	}
	defer windows.CloseHandle(snapshot)
	var entry windows.ProcessEntry32
	entry.Size = uint32(unsafe.Sizeof(entry))
	for err = windows.Process32First(snapshot, &entry); err == nil; err = windows.Process32Next(snapshot, &entry) {
		switch strings.ToLower(windows.UTF16ToString(entry.ExeFile[:])) {
		case "obs64.exe", "obs32.exe", "obs.exe":
			return errRunning
		}
	}
	if !errors.Is(err, windows.ERROR_NO_MORE_FILES) {
		return errors.New("无法确认 OBS 已退出")
	}
	return nil
}

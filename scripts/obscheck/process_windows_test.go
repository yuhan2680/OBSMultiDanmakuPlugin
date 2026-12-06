//go:build windows && obscheck

package obscheck

import (
	"os"
	"path/filepath"
	"testing"
	"unsafe"

	"golang.org/x/sys/windows"
)

// A separate ordinary (non-input) desktop prevents the Qt/CEF fixture from
// taking focus on the user's desktop. The job owns only this copied instance
// and its children, and releases CEF file locks before TempDir cleanup.
func launch(t *testing.T, binDir, desktop string) windows.Handle {
	t.Helper()
	exe := filepath.Join(binDir, "obs64.exe")
	u := func(s string) *uint16 {
		p, err := windows.UTF16PtrFromString(s)
		if err != nil {
			t.Fatal(err)
		}
		return p
	}
	user32 := windows.NewLazySystemDLL("user32.dll")
	create := user32.NewProc("CreateDesktopW")
	closeDesktop := user32.NewProc("CloseDesktop")
	d, _, err := create.Call(uintptr(unsafe.Pointer(u(desktop))), 0, 0, 0, 0x000F01FF, 0)
	if d == 0 {
		t.Fatalf("create isolated desktop: %v", err)
	}
	t.Cleanup(func() { closeDesktop.Call(d) })
	job, err := windows.CreateJobObject(nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { windows.CloseHandle(job) })
	limits := windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION{}
	limits.BasicLimitInformation.LimitFlags = windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE
	if _, err = windows.SetInformationJobObject(job, windows.JobObjectExtendedLimitInformation, uintptr(unsafe.Pointer(&limits)), uint32(unsafe.Sizeof(limits))); err != nil {
		t.Fatal(err)
	}
	args := []string{exe, "--portable", "--multi", "--only-bundled-plugins", "--disable-updater", "--disable-shutdown-check", "--websocket_ipv4_only", "--profile", "Synthetic", "--collection", "Synthetic"}
	si := windows.StartupInfo{Desktop: u(desktop), Flags: windows.STARTF_USESHOWWINDOW, ShowWindow: windows.SW_HIDE}
	si.Cb = uint32(unsafe.Sizeof(si))
	var pi windows.ProcessInformation
	if err = windows.CreateProcess(u(exe), u(windows.ComposeCommandLine(args)), nil, nil, false, windows.CREATE_SUSPENDED, nil, u(binDir), &si, &pi); err != nil {
		t.Fatal(err)
	}
	defer windows.CloseHandle(pi.Thread)
	t.Cleanup(func() {
		windows.TerminateJobObject(job, 0)
		windows.WaitForSingleObject(pi.Process, 5000)
		windows.CloseHandle(pi.Process)
	})
	if err = windows.AssignProcessToJobObject(job, pi.Process); err != nil {
		windows.TerminateProcess(pi.Process, 1)
		t.Fatal(err)
	}
	if _, err = windows.ResumeThread(pi.Thread); err != nil {
		t.Fatal(err)
	}
	return pi.Process
}

func copyRuntime(t *testing.T, source, dest string) {
	t.Helper()
	// OBS 33 refuses to initialize an incomplete core. Exclude third-party
	// plugins and configuration, seed only generated media, and verify the
	// active scene and input allowlist over RPC before starting any output.
	paths := []string{"bin", "data", "core"}
	for _, rel := range paths {
		sourceDir := filepath.Join(source, rel)
		if err := os.CopyFS(filepath.Join(dest, rel), os.DirFS(sourceDir)); err != nil {
			t.Fatalf("copy OBS 33 runtime module %s: %v", rel, err)
		}
	}
}

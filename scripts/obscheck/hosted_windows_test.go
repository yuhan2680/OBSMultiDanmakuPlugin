//go:build windows && obscheck

package obscheck

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

type hostedDisplay struct {
	name, device  string
	width, height uintptr
}

func TestHostedStudioCapture(t *testing.T) {
	exe := os.Getenv("MULTISTREAM_TEST_OBS")
	if exe == "" || os.Getenv("MULTISTREAM_HOSTED_CAPTURE") != "1" || os.Getenv("GITHUB_ACTIONS") != "true" || os.Getenv("RUNNER_ENVIRONMENT") != "github-hosted" || os.Getenv("GITHUB_RUN_ID") == "" {
		t.Skip("requires the capture step on a dedicated GitHub-hosted Windows VM")
	}
	temp := os.Getenv("RUNNER_TEMP")
	rel, err := filepath.Rel(temp, exe)
	if !filepath.IsAbs(temp) || err != nil || !filepath.IsLocal(rel) || !strings.EqualFold(filepath.Base(exe), "obs64.exe") {
		t.Fatal("expected the pinned OBS executable under the runner temporary directory")
	}
	// Run the single-window control before any SwitchDesktop calls. WGC's
	// compositor must not be reinitializing from a previous display test.
	t.Run("WGCWindowDefault", func(t *testing.T) {
		runCapture(t, exe, captureBackend{"WGCWindowDefault", 2, false}, hostedWindowOnly)
	})
	for _, backend := range []captureBackend{{"WGCWindow", 2, false}, {"DXGIDisplay", 1, true}, {"WGCDisplay", 2, true}} {
		t.Run(backend.name, func(t *testing.T) {
			runCapture(t, exe, backend, hostedSynthetic)
		})
	}
	t.Run("D3DGame", func(t *testing.T) {
		runHostedGame(t, exe, false)
	})
	t.Run("D3DFlip", func(t *testing.T) {
		runHostedGame(t, exe, true)
	})
}

var hostedUser = windows.NewLazySystemDLL("user32.dll")

func activeFixtureName() string {
	input, _, _ := hostedUser.NewProc("OpenInputDesktop").Call(0, 0, 1)
	if input == 0 {
		return ""
	}
	defer hostedUser.NewProc("CloseDesktop").Call(input)
	var value [256]uint16
	var used uint32
	ok, _, _ := hostedUser.NewProc("GetUserObjectInformationW").Call(input, 2, uintptr(unsafe.Pointer(&value[0])), uintptr(unsafe.Sizeof(value)), uintptr(unsafe.Pointer(&used)))
	if ok == 0 {
		return ""
	}
	return windows.UTF16ToString(value[:])
}

func checkHostedSession(t *testing.T) {
	t.Helper()
	if os.Getenv("MULTISTREAM_HOSTED_CAPTURE") != "1" || os.Getenv("GITHUB_ACTIONS") != "true" || os.Getenv("RUNNER_ENVIRONMENT") != "github-hosted" {
		t.Fatal("hosted desktop gate is closed")
	}
	var session uint32
	if err := windows.ProcessIdToSessionId(windows.GetCurrentProcessId(), &session); err != nil || session == 0 {
		t.Skip("runner has no interactive session")
	}
	if n, _, _ := hostedUser.NewProc("GetSystemMetrics").Call(80); n != 1 {
		t.Skip("requires exactly one active VM monitor")
	}
}

func verifyHostedOwnWindow(t *testing.T, name string, hwnd uintptr) {
	t.Helper()
	key, _ := windows.UTF16PtrFromString(name)
	match, _, _ := hostedUser.NewProc("FindWindowW").Call(uintptr(unsafe.Pointer(key)), uintptr(unsafe.Pointer(key)))
	var pid uint32
	hostedUser.NewProc("GetWindowThreadProcessId").Call(match, uintptr(unsafe.Pointer(&pid)))
	if match != hwnd || pid != windows.GetCurrentProcessId() {
		t.Fatal("exact synthetic window identity was lost")
	}
}

func activateHostedFixture(t *testing.T, name string) *hostedDisplay {
	t.Helper()
	checkHostedSession(t)
	original, _, _ := hostedUser.NewProc("OpenInputDesktop").Call(0, 0, 0x0101)
	if original == 0 {
		t.Skip("input desktop is unavailable in this hosted session")
	}
	t.Cleanup(func() { hostedUser.NewProc("CloseDesktop").Call(original) })
	wname, _ := windows.UTF16PtrFromString(name)
	desk, _, _ := hostedUser.NewProc("CreateDesktopW").Call(uintptr(unsafe.Pointer(wname)), 0, 0, 0, 0x000f01ff, 0)
	if desk == 0 {
		t.Skip("runner could not create a fresh fixture desktop")
	}
	t.Cleanup(func() { hostedUser.NewProc("CloseDesktop").Call(desk) })
	switchDesk := hostedUser.NewProc("SwitchDesktop")
	if ok, _, _ := switchDesk.Call(desk); ok == 0 {
		t.Skip("runner cannot activate a separate graphic desktop")
	}
	t.Cleanup(func() {
		if ok, _, _ := switchDesk.Call(original); ok == 0 {
			t.Error("restore runner desktop")
		}
	})
	if activeFixtureName() != name {
		t.Skip("fixture has no active compositor output")
	}
	monitor, _, _ := hostedUser.NewProc("MonitorFromPoint").Call(0, 1)
	type rect struct{ left, top, right, bottom int32 }
	info := struct {
		size         uint32
		bounds, work rect
		flags        uint32
		device       [32]uint16
	}{}
	info.size = uint32(unsafe.Sizeof(info))
	ok, _, _ := hostedUser.NewProc("GetMonitorInfoW").Call(monitor, uintptr(unsafe.Pointer(&info)))
	if ok == 0 || info.bounds.left != 0 || info.bounds.top != 0 || info.bounds.right < 320 || info.bounds.bottom < 180 {
		t.Skip("no usable primary monitor for fixture")
	}
	return &hostedDisplay{name: name, device: windows.UTF16ToString(info.device[:]), width: uintptr(info.bounds.right), height: uintptr(info.bounds.bottom)}
}

func (d *hostedDisplay) check(t *testing.T) {
	t.Helper()
	if activeFixtureName() != d.name {
		t.Fatal("fixture lost its exclusive synthetic desktop")
	}
}
func (d *hostedDisplay) position(t *testing.T, background, window uintptr) {
	t.Helper()
	d.check(t)
	set := hostedUser.NewProc("SetWindowPos")
	if background != 0 {
		if ok, _, _ := set.Call(background, ^uintptr(0), 0, 0, d.width, d.height, 0x10); ok == 0 {
			t.Fatal("cannot position synthetic full-screen background")
		}
	}
	if ok, _, _ := set.Call(window, ^uintptr(0), 4, 4, 256, 160, 0x10); ok == 0 {
		t.Fatal("cannot position synthetic target")
	}
}

// Print just selected fixed diagnostics from the copied OBS instance.
// Its complete log can contain credentials or machine-specific paths.
var captureDiagnostic = regexp.MustCompile(`(?i)method (?:selected|chosen): (?:WGC|BitBlt|Automatic)|method: (?:WGC|DXGI)|(?:CreateForWindow|CreateForMonitor|StartCapture|winrt_capture_supported|winrt_capture_init) \(0x[0-9a-f]{8}\)|Failed to get (?:DXGI|WinRT) device|Microsoft (?:Basic Render Driver|Remote Display Adapter)|Failed to initialize video`)

func logCaptureDecisions(t *testing.T, dir string) {
	t.Helper()
	files, _ := filepath.Glob(filepath.Join(dir, "config", "obs-studio", "logs", "*.txt"))
	seen := make(map[string]bool)
	for _, file := range files {
		data, _ := os.ReadFile(file)
		for _, s := range captureDiagnostic.FindAllString(string(data), -1) {
			if !seen[s] {
				t.Log("OBS capture diagnostic:", s)
				seen[s] = true
			}
		}
	}
}

func usedCaptureMethod(dir, expected string) bool {
	until := time.Now().Add(2 * time.Second)
	for time.Now().Before(until) {
		files, _ := filepath.Glob(filepath.Join(dir, "config", "obs-studio", "logs", "*.txt"))
		for _, path := range files {
			data, err := os.ReadFile(path)
			if err == nil && strings.Contains(string(data), expected) {
				return true
			}
		}
		time.Sleep(100 * time.Millisecond)
	}
	return false
}

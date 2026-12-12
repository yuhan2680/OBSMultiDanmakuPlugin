//go:build windows && obscheck

package obscheck

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"
	"unsafe"

	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/desktop/winui"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/obs"
	"golang.org/x/sys/windows"
)

// The private renderer uses UpdateLayeredWindow with a 32-bit premultiplied
// bitmap. Exercise that surface with a single known color in the OBS fixture.
func paintPrivateFixture(h uintptr) bool {
	g := windows.NewLazySystemDLL("gdi32.dll")
	u := windows.NewLazySystemDLL("user32.dll")
	dc, _, _ := g.NewProc("CreateCompatibleDC").Call(0)
	if dc == 0 {
		return false
	}
	defer g.NewProc("DeleteDC").Call(dc)
	header := struct {
		Size         uint32
		W, H         int32
		Planes, Bits uint16
		Fields       [6]uint32
	}{Size: 40, W: 256, H: -160, Planes: 1, Bits: 32}
	var bits unsafe.Pointer
	bmp, _, _ := g.NewProc("CreateDIBSection").Call(dc, uintptr(unsafe.Pointer(&header)), 0, uintptr(unsafe.Pointer(&bits)), 0, 0)
	if bmp == 0 {
		return false
	}
	defer g.NewProc("DeleteObject").Call(bmp)
	prev, _, _ := g.NewProc("SelectObject").Call(dc, bmp)
	defer g.NewProc("SelectObject").Call(dc, prev)
	pixels := unsafe.Slice((*uint32)(bits), 256*160)
	for i := range pixels {
		pixels[i] = 0xff29c753
	}
	size, source := winui.Point{X: 256, Y: 160}, winui.Point{}
	blend := [4]byte{0, 0, 255, 1}
	ok, _, _ := u.NewProc("UpdateLayeredWindow").Call(h, 0, 0, uintptr(unsafe.Pointer(&size)), dc, uintptr(unsafe.Pointer(&source)), 0, uintptr(unsafe.Pointer(&blend)), 2)
	return ok != 0
}

// The window and its background are entirely fixture-owned, including the
// title, class and colors. Only the hosted experiment can request a display.
func solidFixture(t *testing.T, name, desktopName string, brushColor uintptr, normalWindow bool) uintptr {
	h, _ := newSolidFixture(t, name, desktopName, brushColor, normalWindow)
	return h
}

func newSolidFixture(t *testing.T, name, desktopName string, brushColor uintptr, normalWindow bool) (uintptr, func()) {
	t.Helper()
	u := windows.NewLazySystemDLL("user32.dll")
	g := windows.NewLazySystemDLL("gdi32.dll")
	toW := func(s string) *uint16 {
		v, e := windows.UTF16PtrFromString(s)
		if e != nil {
			panic(e)
		}
		return v
	}
	desk, _, err := u.NewProc("CreateDesktopW").Call(uintptr(unsafe.Pointer(toW(desktopName))), 0, 0, 0, 0x000f01ff, 0)
	if desk == 0 {
		t.Fatal("isolated fixture desktop unavailable", err)
	}
	ready := make(chan uintptr, 1)
	done := make(chan struct{})
	go func() {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		defer close(done)
		prior, _, _ := u.NewProc("GetThreadDesktop").Call(uintptr(windows.GetCurrentThreadId()))
		if ok, _, _ := u.NewProc("SetThreadDesktop").Call(desk); ok == 0 {
			ready <- 0
			return
		}
		defer u.NewProc("SetThreadDesktop").Call(prior)
		module, _, _ := windows.NewLazySystemDLL("kernel32.dll").NewProc("GetModuleHandleW").Call(0)
		brush, _, _ := g.NewProc("CreateSolidBrush").Call(brushColor)
		if brush == 0 {
			ready <- 0
			return
		}
		cls := winui.Class{Instance: module, Brush: brush, ClassName: toW(name)}
		cls.Proc = windows.NewCallback(func(h, msg, w, l uintptr) uintptr {
			if msg == 0x8001 {
				// User32 requires a fresh layered surface when changing draw modes.
				if normalWindow && w != 0 {
					u.NewProc("SetWindowLongW").Call(h, ^uintptr(15), 0x90000000)
				}
				u.NewProc("SetWindowLongW").Call(h, ^uintptr(19), 0)
				u.NewProc("SetWindowLongW").Call(h, ^uintptr(19), 0x80000)
				if ok, _, _ := u.NewProc("SetWindowPos").Call(h, 0, 0, 0, 0, 0, 0x37); ok == 0 {
					return 0
				}
				if w != 0 {
					if ok, _, _ := u.NewProc("SetWindowDisplayAffinity").Call(h, 0x11); ok == 0 || !paintPrivateFixture(h) {
						return 0
					}
				} else {
					privateBrush, _, _ := g.NewProc("CreateSolidBrush").Call(0x53c729)
					if privateBrush == 0 {
						return 0
					}
					prior, _, _ := u.NewProc("SetClassLongPtrW").Call(h, ^uintptr(9), privateBrush)
					if prior != 0 {
						g.NewProc("DeleteObject").Call(prior)
					} else {
						g.NewProc("DeleteObject").Call(privateBrush)
						return 0
					}
					if ok, _, _ := u.NewProc("SetLayeredWindowAttributes").Call(h, 0, 255, 2); ok == 0 {
						return 0
					}
					if ok, _, _ := u.NewProc("SetWindowDisplayAffinity").Call(h, 0); ok == 0 {
						return 0
					}
					// RDW_INVALIDATE | RDW_ERASE | RDW_UPDATENOW | RDW_FRAME.
					if ok, _, _ := u.NewProc("RedrawWindow").Call(h, 0, 0, 0x505); ok == 0 {
						return 0
					}
				}
				return 1
			}
			if msg == 0x0002 {
				u.NewProc("PostQuitMessage").Call(0)
				return 0
			}
			v, _, _ := u.NewProc("DefWindowProcW").Call(h, msg, w, l)
			return v
		})
		cls.Size = uint32(unsafe.Sizeof(cls))
		if ok, _, _ := u.NewProc("RegisterClassExW").Call(uintptr(unsafe.Pointer(&cls))); ok == 0 {
			g.NewProc("DeleteObject").Call(brush)
			ready <- 0
			return
		}
		defer u.NewProc("UnregisterClassW").Call(uintptr(unsafe.Pointer(cls.ClassName)), module)
		exStyle, style := uintptr(0x80000), uintptr(0x80000000)
		if normalWindow {
			// Start WGC's positive control with a normal desktop application
			// window. The private transition below still creates the same
			// layered surface as the production renderer.
			exStyle, style = 0x40000, 0x00cf0000
		}
		h, _, _ := u.NewProc("CreateWindowExW").Call(exStyle, uintptr(unsafe.Pointer(cls.ClassName)), uintptr(unsafe.Pointer(toW(name))), style, 4, 4, 256, 160, 0, 0, module, 0)
		if h == 0 {
			ready <- 0
			return
		}
		if !normalWindow {
			u.NewProc("SetLayeredWindowAttributes").Call(h, 0, 255, 2)
		}
		u.NewProc("ShowWindow").Call(h, 8)
		u.NewProc("InvalidateRect").Call(h, 0, 1)
		u.NewProc("UpdateWindow").Call(h)
		ready <- h
		var m winui.Message
		for {
			r, _, _ := u.NewProc("GetMessageW").Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
			if int32(r) <= 0 {
				break
			}
			u.NewProc("TranslateMessage").Call(uintptr(unsafe.Pointer(&m)))
			u.NewProc("DispatchMessageW").Call(uintptr(unsafe.Pointer(&m)))
		}
	}()
	h := <-ready
	closeFixture := sync.OnceFunc(func() {
		if h != 0 {
			u.NewProc("PostMessageW").Call(h, 0x10, 0, 0)
		}
		<-done
		u.NewProc("CloseDesktop").Call(desk)
	})
	t.Cleanup(closeFixture)
	if h == 0 {
		t.Fatal("failed to create isolated fixture")
	}
	return h, closeFixture
}

type captureBackend struct {
	name    string
	method  int
	display bool
}

type captureDesktop uint8

const (
	offscreen captureDesktop = iota
	hostedSynthetic
	hostedWindowOnly
)

func TestStudioWindowCapture(t *testing.T) {
	exe := os.Getenv("MULTISTREAM_TEST_OBS")
	if exe == "" {
		t.Skip("requires the portable OBS 33 fixture")
	}
	for _, backend := range []captureBackend{{"BitBlt", 1, false}, {"WindowsGraphicsCapture", 2, false}} {
		t.Run(backend.name, func(t *testing.T) {
			runCapture(t, exe, backend, offscreen)
		})
	}
}

func runCapture(t *testing.T, exe string, backend captureBackend, mode captureDesktop) {
	name := "Synthetic" + rand.Text()
	desktopName := name
	var desktop *hostedDisplay
	if backend.display && mode != hostedSynthetic {
		t.Fatal("display capture requires a new isolated hosted desktop")
	}
	switch mode {
	case hostedSynthetic:
		desktop = activateHostedFixture(t, desktopName)
	case hostedWindowOnly:
		checkHostedSession(t)
		desktopName = activeFixtureName()
		if !strings.EqualFold(desktopName, "Default") || backend.display || backend.method != 2 {
			t.Skip("requires the hosted VM default input desktop and a fixed WGC window source")
		}
		desktop = &hostedDisplay{name: desktopName}
	}
	var background uintptr
	if backend.display {
		background = solidFixture(t, name+"Background", desktopName, 0x434343, false)
	}
	h, closeTarget := newSolidFixture(t, name, desktopName, 0xc04f21, mode != offscreen && !backend.display)
	if mode == hostedWindowOnly {
		verifyHostedOwnWindow(t, name, h)
	}
	if desktop != nil {
		desktop.position(t, background, h)
	}
	dir := filepath.Join(t.TempDir(), "portable")
	copyRuntime(t, filepath.Clean(filepath.Join(filepath.Dir(exe), "..", "..")), dir)
	password := rand.Text()
	port := freePort(t)
	seed(t, dir, "about:blank", "", password, port)
	file := filepath.Join(dir, "config", "obs-studio", "basic", "scenes", "Synthetic.json")
	raw, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	var scene map[string]any
	if err = json.Unmarshal(raw, &scene); err != nil {
		t.Fatal(err)
	}
	source := scene["sources"].([]any)[0].(map[string]any)
	own, e := os.Executable()
	if e != nil {
		t.Fatal(e)
	}
	kind := "window_capture"
	// OBS WINDOW_PRIORITY_TITLE accepts only an exact match to this random title.
	source["settings"] = map[string]any{"window": name + ":" + name + ":" + filepath.Base(own), "method": backend.method, "priority": 1, "cursor": false, "client_area": true, "capture_audio": false, "force_sdr": true}
	if backend.display {
		kind = "monitor_capture"
		source["settings"] = map[string]any{"monitor_id": desktop.device, "method": backend.method, "capture_cursor": false, "force_sdr": true}
		desktop.check(t)
	}
	source["id"] = kind
	source["versioned_id"] = kind
	raw, err = json.Marshal(scene)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(file, raw, 0600); err != nil {
		t.Fatal(err)
	}
	obsProcess := launch(t, filepath.Join(dir, "bin", "64bit"), desktopName)
	started := time.Now()
	stage := "startup"
	defer func() {
		if !t.Failed() {
			return
		}
		// Keep the failed phase visible even if OBS died mid-sample.
		// Never print an image, window title or unsanitized log.
		t.Logf("OBS %s failed at %s after %s", backend.name, stage, time.Since(started).Round(time.Millisecond))
		if state, err := windows.WaitForSingleObject(obsProcess, 200); err == nil && state == windows.WAIT_OBJECT_0 {
			var code uint32
			if windows.GetExitCodeProcess(obsProcess, &code) == nil {
				t.Logf("OBS process exited with code 0x%08x", code)
			}
		} else if err == nil {
			t.Log("OBS process still running")
		}
		logCaptureDecisions(t, dir)
	}()
	ctx, cancel := context.WithTimeout(t.Context(), 45*time.Second)
	defer cancel()
	var client *obs.Client
	for ctx.Err() == nil {
		if rc, _ := windows.WaitForSingleObject(obsProcess, 0); rc == windows.WAIT_OBJECT_0 {
			break
		}
		client, err = obs.Dial(ctx, port, password)
		if err == nil {
			break
		}
		time.Sleep(150 * time.Millisecond)
	}
	if client == nil {
		if mode != offscreen {
			logCaptureDecisions(t, dir)
			t.Skip("OBS could not initialize a graphical frontend in this hosted session")
		}
		t.Fatal("isolated OBS did not start")
	}
	defer client.Close()
	stage = "scene verification"
	var inputs struct {
		Inputs []struct {
			Kind string `json:"inputKind"`
			Name string `json:"inputName"`
		} `json:"inputs"`
	}
	for ctx.Err() == nil {
		err = client.FixtureRequest(ctx, "GetInputList", nil, &inputs)
		if err == nil {
			break
		}
		time.Sleep(150 * time.Millisecond)
	}
	if err != nil || len(inputs.Inputs) != 1 || inputs.Inputs[0].Kind != kind || inputs.Inputs[0].Name != "Fixture" {
		t.Fatal("unexpected capture inputs")
	}
	var program struct {
		Name string `json:"currentProgramSceneName"`
	}
	if err = client.FixtureRequest(ctx, "GetCurrentProgramScene", nil, &program); err != nil || program.Name != "Synthetic" {
		t.Fatal("synthetic capture scene is not active")
	}
	count := func(red, green, blue uint32) int {
		if mode == hostedWindowOnly {
			verifyHostedOwnWindow(t, name, h)
		}
		if desktop != nil {
			desktop.position(t, background, h)
		}
		img, err := sourceFrame(ctx, client, "Synthetic", 160, 90)
		if err != nil {
			t.Fatal(err)
		}
		return colorCount(img, red, green, blue)
	}
	stage = "blue positive control"
	affinity := windows.NewLazySystemDLL("user32.dll").NewProc("SetWindowDisplayAffinity")
	if ok, _, e := affinity.Call(h, 0); ok == 0 {
		t.Fatal("enable fixture capture", e)
	}
	allowed := 0
	until := time.Now().Add(5 * time.Second)
	for time.Now().Before(until) {
		allowed = count(0x21, 0x4f, 0xc0)
		if allowed > 100 {
			break
		}
		time.Sleep(200 * time.Millisecond)
	}
	if allowed < 100 {
		logCaptureDecisions(t, dir)
		t.Skip("backend did not capture the blue synthetic control")
	}
	if backend.display && count(0x43, 0x43, 0x43) < 100 {
		t.Skip("display did not show the synthetic background next to the target")
	}
	method := "method chosen: WGC"
	if backend.display {
		if backend.method == 1 {
			method = "method: DXGI"
		} else {
			method = "method: WGC"
		}
	} else if backend.method == 1 {
		method = "method chosen: BitBlt"
	}
	if !usedCaptureMethod(dir, method) {
		t.Skip("OBS log did not confirm the requested capture backend")
	}
	stage = "affinity alone"
	if ok, _, e := affinity.Call(h, 0x11); ok == 0 {
		t.Fatal("exclude fixture from capture", e)
	}
	time.Sleep(800 * time.Millisecond)
	excluded := count(0x21, 0x4f, 0xc0)
	stage = "private surface"
	send := windows.NewLazySystemDLL("user32.dll").NewProc("SendMessageW")
	if ok, _, _ := send.Call(h, 0x8001, 1, 0); ok == 0 {
		t.Fatal("unable to establish private fixture surface")
	}
	time.Sleep(800 * time.Millisecond)
	// A blocked capture source may keep its last authorized frame. Only
	// the new green color can demonstrate disclosure of private content.
	private := 0
	for range 3 {
		private = max(private, count(0x29, 0xc7, 0x53))
		if private != 0 {
			t.Fatalf("private layered window remained in the OBS fixture (%d pixels)", private)
		}
		time.Sleep(150 * time.Millisecond)
	}
	stage = "restored green positive control"
	if mode == offscreen && backend.method == 1 {
		// Returning from per-pixel private drawing to basic GDI creates a
		// fresh HWND in the real renderer. Keep the same OBS source and
		// title, wait for destruction and require a new green capture.
		closeTarget()
		h = solidFixture(t, name, desktopName, 0x53c729, false)
		if ok, _, e := affinity.Call(h, 0); ok == 0 {
			t.Fatal("restore GDI capture", e)
		}
	} else if ok, _, _ := send.Call(h, 0x8001, 0, 0); ok == 0 {
		t.Fatal("restore fixture control")
	}
	restored := 0
	until = time.Now().Add(5 * time.Second)
	for time.Now().Before(until) {
		restored = count(0x29, 0xc7, 0x53)
		if restored > 100 {
			break
		}
		time.Sleep(200 * time.Millisecond)
	}
	t.Logf("OBS %s synthetic color pixels allowed=%d, affinity-only=%d, private layered surface=%d, restored=%d", backend.name, allowed, excluded, private, restored)
	if restored < 100 {
		if mode == offscreen && backend.method == 1 {
			t.Fatal("BitBlt did not reacquire the public control after restoring GDI")
		}
		t.Skip("positive control did not recover")
	}
}

func sourceFrame(ctx context.Context, client *obs.Client, source string, width, height int) (image.Image, error) {
	var shot struct {
		Data string `json:"imageData"`
	}
	if err := client.FixtureRequest(ctx, "GetSourceScreenshot", map[string]any{"sourceName": source, "imageFormat": "png", "imageWidth": width, "imageHeight": height}, &shot); err != nil {
		return nil, err
	}
	b, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(shot.Data, "data:image/png;base64,"))
	if err != nil {
		return nil, err
	}
	return png.Decode(bytes.NewReader(b))
}

func colorCount(img image.Image, red, green, blue uint32) int {
	n := 0
	for y := 0; y < img.Bounds().Dy(); y++ {
		for x := 0; x < img.Bounds().Dx(); x++ {
			r, g, b, _ := img.At(x, y).RGBA()
			if r/257+9 >= red && r/257 <= red+9 && g/257+9 >= green && g/257 <= green+9 && b/257+9 >= blue && b/257 <= blue+9 {
				n++
			}
		}
	}
	return n
}

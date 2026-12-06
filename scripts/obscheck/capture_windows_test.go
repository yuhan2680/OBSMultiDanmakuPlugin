//go:build windows && obscheck

package obscheck

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"image/png"
	"os"
	"path/filepath"
	"runtime"
	"strings"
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

// This is the only capturable input configured in the portable OBS instance.
// Its exact title, class, executable, desktop and solid color are known in
// advance. No display, real application, desktop audio or camera is selected.
func solidFixture(t *testing.T, name string) uintptr {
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
	desk, _, err := u.NewProc("CreateDesktopW").Call(uintptr(unsafe.Pointer(toW(name))), 0, 0, 0, 0x000f01ff, 0)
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
		brush, _, _ := g.NewProc("CreateSolidBrush").Call(0xc04f21)
		privateBrush, _, _ := g.NewProc("CreateSolidBrush").Call(0x53c729)
		cls := winui.Class{Instance: module, Brush: brush, ClassName: toW(name)}
		cls.Proc = windows.NewCallback(func(h, msg, w, l uintptr) uintptr {
			if msg == 0x8001 {
				// User32 requires a fresh layered surface when changing draw modes.
				u.NewProc("SetWindowLongW").Call(h, ^uintptr(19), 0)
				u.NewProc("SetWindowLongW").Call(h, ^uintptr(19), 0x80000)
				if w != 0 {
					if ok, _, _ := u.NewProc("SetWindowDisplayAffinity").Call(h, 0x11); ok == 0 || !paintPrivateFixture(h) {
						return 0
					}
				} else {
					prior, _, _ := u.NewProc("SetClassLongPtrW").Call(h, ^uintptr(9), privateBrush)
					if prior == brush {
						g.NewProc("DeleteObject").Call(brush)
					}
					u.NewProc("SetLayeredWindowAttributes").Call(h, 0, 255, 2)
					u.NewProc("SetWindowDisplayAffinity").Call(h, 0)
					u.NewProc("InvalidateRect").Call(h, 0, 1)
					u.NewProc("UpdateWindow").Call(h)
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
		h, _, _ := u.NewProc("CreateWindowExW").Call(0x80000, uintptr(unsafe.Pointer(cls.ClassName)), uintptr(unsafe.Pointer(toW(name))), 0x80000000, 4, 4, 256, 160, 0, 0, module, 0)
		if h == 0 {
			ready <- 0
			return
		}
		u.NewProc("SetLayeredWindowAttributes").Call(h, 0, 255, 2)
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
	t.Cleanup(func() {
		if h != 0 {
			u.NewProc("PostMessageW").Call(h, 0x10, 0, 0)
		}
		<-done
		u.NewProc("CloseDesktop").Call(desk)
	})
	if h == 0 {
		t.Fatal("failed to create isolated fixture")
	}
	return h
}

func TestStudioWindowCapture(t *testing.T) {
	exe := os.Getenv("MULTISTREAM_TEST_OBS")
	if exe == "" {
		t.Skip("requires the portable OBS 33 fixture")
	}
	for _, backend := range []struct {
		name   string
		method int
	}{{"BitBlt", 1}, {"WindowsGraphicsCapture", 2}} {
		t.Run(backend.name, func(t *testing.T) {
			name := "Synthetic" + rand.Text()
			h := solidFixture(t, name)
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
			source["id"] = "window_capture"
			source["versioned_id"] = "window_capture"
			source["settings"] = map[string]any{"window": name + ":" + name + ":" + filepath.Base(own), "method": backend.method, "priority": 0, "cursor": false, "client_area": true, "capture_audio": false}
			raw, err = json.Marshal(scene)
			if err != nil {
				t.Fatal(err)
			}
			if err = os.WriteFile(file, raw, 0600); err != nil {
				t.Fatal(err)
			}
			launch(t, filepath.Join(dir, "bin", "64bit"), name)
			ctx, cancel := context.WithTimeout(t.Context(), 45*time.Second)
			defer cancel()
			var client *obs.Client
			for ctx.Err() == nil {
				client, err = obs.Dial(ctx, port, password)
				if err == nil {
					break
				}
				time.Sleep(150 * time.Millisecond)
			}
			if client == nil {
				t.Fatal("isolated OBS did not start")
			}
			defer client.Close()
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
			if err != nil || len(inputs.Inputs) != 1 || inputs.Inputs[0].Kind != "window_capture" || inputs.Inputs[0].Name != "Fixture" {
				t.Fatal("unexpected capture inputs")
			}
			count := func(red, green, blue uint32) int {
				var shot struct {
					Data string `json:"imageData"`
				}
				err := client.FixtureRequest(ctx, "GetSourceScreenshot", map[string]any{"sourceName": "Synthetic", "imageFormat": "png", "imageWidth": 160, "imageHeight": 90}, &shot)
				if err != nil {
					t.Fatal(err)
				}
				b, e := base64.StdEncoding.DecodeString(strings.TrimPrefix(shot.Data, "data:image/png;base64,"))
				if e != nil {
					t.Fatal("decode result")
				}
				img, e := png.Decode(bytes.NewReader(b))
				if e != nil {
					t.Fatal("decode frame")
				}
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
				t.Skip("backend did not capture the synthetic control on a non-input desktop")
			}
			if ok, _, e := affinity.Call(h, 0x11); ok == 0 {
				t.Fatal("exclude fixture from capture", e)
			}
			time.Sleep(800 * time.Millisecond)
			excluded := count(0x21, 0x4f, 0xc0)
			send := windows.NewLazySystemDLL("user32.dll").NewProc("SendMessageW")
			if ok, _, _ := send.Call(h, 0x8001, 1, 0); ok == 0 {
				t.Fatal("unable to establish private fixture surface")
			}
			time.Sleep(800 * time.Millisecond)
			// A blocked capture source may keep its last authorized frame. Only
			// the new green color can demonstrate disclosure of private content.
			private := count(0x29, 0xc7, 0x53)
			if ok, _, _ := send.Call(h, 0x8001, 0, 0); ok == 0 {
				t.Fatal("restore fixture control")
			}
			time.Sleep(800 * time.Millisecond)
			restored := count(0x29, 0xc7, 0x53)
			t.Logf("OBS %s synthetic color pixels allowed=%d, affinity-only=%d, private layered surface=%d, restored=%d", backend.name, allowed, excluded, private, restored)
			if restored < 100 {
				t.Skip("positive control did not recover")
			}
			if private >= 100 {
				t.Error("private layered window remained in the OBS fixture")
			}
		})
	}
}

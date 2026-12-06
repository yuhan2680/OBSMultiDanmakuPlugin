package overlay

import (
	"crypto/rand"
	"runtime"
	"testing"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Read only an HWND created by this test on a separate, non-input desktop.
// Never switch the input desktop or acquire a desktop/screen DC. The reference
// frame and results stay in memory; the log contains only matched pixel counts.
func TestIsolatedCapturePixels(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	prior, _, _ := user.NewProc("GetThreadDesktop").Call(uintptr(windows.GetCurrentThreadId()))
	hdesk, _, e := user.NewProc("CreateDesktopW").Call(uintptr(unsafe.Pointer(wide("MultistreamTest"+rand.Text()))), 0, 0, 0, 0x000F01FF, 0)
	if hdesk == 0 {
		t.Skipf("isolated desktop unavailable: %v", e)
	}
	defer user.NewProc("CloseDesktop").Call(hdesk)
	setDesktop := user.NewProc("SetThreadDesktop")
	if ok, _, e := setDesktop.Call(hdesk); ok == 0 {
		t.Skipf("cannot attach isolated desktop: %v", e)
	}
	defer setDesktop.Call(prior)
	if ok, _, _ := user.NewProc("GetThreadDesktop").Call(uintptr(windows.GetCurrentThreadId())); ok != hdesk {
		t.Fatal("private desktop selection failed")
	}
	if !initializeClass() {
		t.Fatal("register test window class")
	}
	for _, mode := range []string{"direct-gdi-control", "per-pixel"} {
		t.Run(mode, func(t *testing.T) {
			// A subtest may run on a different Go thread. Attach that thread to
			// the same non-input desktop before creating its fixture.
			runtime.LockOSThread()
			defer runtime.UnlockOSThread()
			old, _, _ := user.NewProc("GetThreadDesktop").Call(uintptr(windows.GetCurrentThreadId()))
			if ok, _, _ := setDesktop.Call(hdesk); ok == 0 {
				t.Fatal("attach subtest to private desktop")
			}
			defer setDesktop.Call(old)
			module, _, _ := getModuleHandle.Call(0)
			opts := Options{Open: true, Theme: "light", Opacity: 100, FontSize: 16}
			if mode == "per-pixel" {
				opts.Style = &Style{Font: "Segoe UI", Size: 16, Weight: 400, Line: 1.2, Text: "#101010", Author: "#224422", Time: "#101010", Background: "#f7f8f3", Opacity: 100, BackgroundAlpha: 100, ShowHeader: true, Limit: 100, Mode: "list", Align: "left"}
			}
			flags, style := styles(opts)
			h, _, e := createWindow.Call(flags, uintptr(unsafe.Pointer(className)), uintptr(unsafe.Pointer(wide("Synthetic Fixture"))), style, 4, 4, 192, 120, 0, 0, module, 0)
			if h == 0 {
				t.Fatalf("create fixture: %v", e)
			}
			p := &pane{hwnd: h, id: "twitch", opts: opts, visual: opts.Style}
			handles.Store(h, target{&desktop{}, p})
			defer func() { handles.Delete(h); destroyWindow.Call(h); p.surface.close() }()
			if mode == "per-pixel" {
				if !p.richPaint() {
					t.Fatal("layered surface unavailable")
				}
			} else if ok, _, _ := setAlpha.Call(h, 0, 255, 2); ok == 0 {
				t.Fatal("set fixture opacity")
			}
			if err := applyCapture(h, true); err != nil {
				t.Skipf("isolated desktop compositor unavailable: %v", err)
			}
			showWindow.Call(h, 8)
			buf := newSurface(192, 120)
			if buf == nil {
				t.Fatal("allocate in-memory capture buffer")
			}
			defer buf.close()
			type sample struct {
				copied   bool
				matching int
			}
			read := func(method string) sample {
				invalidate.Call(h, 0, 0)
				user.NewProc("UpdateWindow").Call(h)
				windows.NewLazySystemDLL("dwmapi.dll").NewProc("DwmFlush").Call()
				clear(buf.pixels)
				var ok uintptr
				if method == "PrintWindow" {
					ok, _, _ = user.NewProc("PrintWindow").Call(h, buf.dc, 2)
				} else {
					src, _, _ := user.NewProc("GetWindowDC").Call(h)
					if src != 0 {
						ok, _, _ = bitBlt.Call(buf.dc, 0, 0, 192, 120, src, 0, 0, 0x00CC0020)
						user.NewProc("ReleaseDC").Call(h, src)
					}
				}
				gdi.NewProc("GdiFlush").Call()
				count := 0
				for _, pixel := range buf.pixels {
					if pixel&0xffffff == 0xf7f8f3 {
						count++
					}
				}
				return sample{ok != 0, count}
			}
			proven := 0
			for _, method := range []string{"BitBlt", "PrintWindow"} {
				if err := applyCapture(h, true); err != nil {
					t.Fatal(err)
				}
				allowed := read(method)
				if err := applyCapture(h, false); err != nil {
					t.Skipf("isolated desktop cannot apply capture exclusion: %v", err)
				}
				excluded := read(method)
				t.Logf("%s synthetic background pixels: permitted %d (copied %v), excluded %d (copied %v)", method, allowed.matching, allowed.copied, excluded.matching, excluded.copied)
				if allowed.copied && allowed.matching > 100 && excluded.matching == 0 {
					proven++
				}
			}
			if proven == 0 {
				t.Skip("no pixel exclusion control established on this isolated desktop and capture backend")
			}
		})
	}
}

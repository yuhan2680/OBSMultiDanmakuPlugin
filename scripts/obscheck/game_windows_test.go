//go:build windows && obscheck

package obscheck

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"unsafe"

	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/chat"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/obs"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/overlay"
	"golang.org/x/sys/windows"
)

// This child runs the real overlay manager on the parent's isolated desktop.
// The fixed file markers are exchanged only in its disposable directory.
func TestHostedOverlayFixture(t *testing.T) {
	dir := os.Getenv("MULTISTREAM_GRAPHICS_DIR")
	if dir == "" || os.Getenv("MULTISTREAM_HOSTED_CAPTURE") != "1" || os.Getenv("GITHUB_ACTIONS") != "true" || os.Getenv("RUNNER_ENVIRONMENT") != "github-hosted" {
		t.Skip("requires a hosted game capture fixture")
	}
	buffer := chat.NewBuffer()
	manager := overlay.New(buffer, dir)
	defer manager.Close()
	sample := func(on bool) {
		buffer.Clear("twitch")
		author := ""
		if on {
			author = strings.Repeat("█", 9)
		}
		buffer.Publish(chat.Event{Platform: "twitch", RoomID: "synthetic", Kind: "text", AuthorName: author, Text: "Synthetic chat", ReceivedAt: time.Now()})
	}
	sample(false)
	style := overlay.Style{Font: "Segoe UI", Size: 16, Weight: 400, Line: 1.2, Text: "#ffffff", Author: "#dd33cd", Time: "#ffffff", Youtube: "#ffffff", Bilibili: "#ffffff", Twitch: "#ffffff", Opacity: 100, BackgroundAlpha: 100, Border: "none", Align: "left", Limit: 100, Mode: "list", Speed: 100, Rows: 2, Area: 100}
	for _, state := range []string{"public-red", "private-green", "public-green"} {
		waitForFile(t, filepath.Join(dir, state), 2*time.Minute)
		style.Background = "#29c753"
		if state == "public-red" {
			style.Background = "#cb452e"
		}
		allowed := state != "private-green"
		o := overlay.Options{Open: true, Opacity: 100, AllowCapture: allowed, ConfirmCapture: allowed, Style: &style}
		if err := manager.Set("twitch", o); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, state+"-ready"), []byte("ready"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	// Change only the chat buffer, never SetWindowPos or manager.Set. This
	// distinguishes live updates from the desktop's last pre-game frame.
	done := map[string]bool{}
	for until := time.Now().Add(2 * time.Minute); time.Now().Before(until); {
		if _, err := os.Stat(filepath.Join(dir, "stop")); err == nil {
			return
		}
		for _, variant := range []string{"Borderless", "TopmostBorderless", "Exclusive"} {
			for _, action := range []string{"pulse", "clear"} {
				name := action + "-" + variant
				if done[name] {
					continue
				}
				if _, err := os.Stat(filepath.Join(dir, name)); err == nil {
					sample(action == "pulse")
					done[name] = true
					if err := os.WriteFile(filepath.Join(dir, name+"-ready"), []byte("ready"), 0600); err != nil {
						t.Fatal(err)
					}
				}
			}
		}
		time.Sleep(30 * time.Millisecond)
	}
	t.Fatal("fixture control timeout")
}

func waitForFile(t *testing.T, path string, timeout time.Duration) {
	t.Helper()
	until := time.Now().Add(timeout)
	for time.Now().Before(until) {
		if _, err := os.Stat(path); err == nil {
			return
		}
		time.Sleep(75 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s", filepath.Base(path))
}

func startFixtureProcess(t *testing.T, desktop string, args ...string) windows.ProcessInformation {
	t.Helper()
	wide := func(s string) *uint16 {
		p, err := windows.UTF16PtrFromString(s)
		if err != nil {
			t.Fatal(err)
		}
		return p
	}
	si := windows.StartupInfo{Desktop: wide(desktop)}
	si.Cb = uint32(unsafe.Sizeof(si))
	var pi windows.ProcessInformation
	if err := windows.CreateProcess(wide(args[0]), wide(windows.ComposeCommandLine(args)), nil, nil, false, windows.CREATE_NO_WINDOW, nil, nil, &si, &pi); err != nil {
		t.Fatal(err)
	}
	windows.CloseHandle(pi.Thread)
	t.Cleanup(func() {
		windows.TerminateProcess(pi.Process, 0)
		windows.WaitForSingleObject(pi.Process, 3000)
		windows.CloseHandle(pi.Process)
	})
	return pi
}

func windowByProcess(t *testing.T, desktop string, process windows.ProcessInformation, title string) uintptr {
	t.Helper()
	name, _ := windows.UTF16PtrFromString(desktop)
	hdesk, _, _ := hostedUser.NewProc("OpenDesktopW").Call(uintptr(unsafe.Pointer(name)), 0, 0, 0x41)
	if hdesk == 0 {
		t.Fatal("cannot open synthetic desktop")
	}
	defer hostedUser.NewProc("CloseDesktop").Call(hdesk)
	var match uintptr
	find := windows.NewCallback(func(h, _ uintptr) uintptr {
		var pid uint32
		hostedUser.NewProc("GetWindowThreadProcessId").Call(h, uintptr(unsafe.Pointer(&pid)))
		if pid == process.ProcessId {
			var value [128]uint16
			hostedUser.NewProc("GetWindowTextW").Call(h, uintptr(unsafe.Pointer(&value[0])), uintptr(len(value)))
			if windows.UTF16ToString(value[:]) == title {
				match = h
				return 0
			}
		}
		return 1
	})
	for until := time.Now().Add(6 * time.Second); time.Now().Before(until); {
		hostedUser.NewProc("EnumDesktopWindows").Call(hdesk, find, 0)
		if match != 0 {
			return match
		}
		if rc, _ := windows.WaitForSingleObject(process.Process, 0); rc == windows.WAIT_OBJECT_0 {
			var code uint32
			windows.GetExitCodeProcess(process.Process, &code)
			t.Skipf("synthetic graphics process exited before its window appeared (code %d)", code)
		}
		time.Sleep(80 * time.Millisecond)
	}
	t.Skip("could not match the exact fixture PID and title on its isolated desktop")
	return 0
}

func seedGame(t *testing.T, dir, renderer, monitor, password string, port int) {
	t.Helper()
	seed(t, dir, "about:blank", "", password, port)
	path := filepath.Join(dir, "config", "obs-studio", "basic", "scenes", "Synthetic.json")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var collection map[string]any
	if err := json.Unmarshal(raw, &collection); err != nil {
		t.Fatal(err)
	}
	sources := collection["sources"].([]any)
	game := sources[0].(map[string]any)
	game["id"], game["versioned_id"], game["name"] = "game_capture", "game_capture", "Game"
	game["settings"] = map[string]any{"capture_mode": "window", "window": renderer + ":" + renderer + ":SyntheticD3D.exe", "priority": 1, "capture_audio": false, "capture_cursor": false}
	displayID := "9e2fd30f-60e9-4836-96f4-637c689806d8"
	display := map[string]any{"id": "monitor_capture", "versioned_id": "monitor_capture", "name": "Screen", "uuid": displayID, "enabled": true, "settings": map[string]any{"monitor_id": monitor, "method": 1, "capture_cursor": false, "force_sdr": true}}
	scene := sources[1].(map[string]any)
	settings := scene["settings"].(map[string]any)
	items := settings["items"].([]any)
	items[0].(map[string]any)["name"] = "Game"
	settings["id_counter"] = 2
	settings["items"] = append(items, map[string]any{"name": "Screen", "source_uuid": displayID, "id": 2, "visible": true, "align": 5, "scale": map[string]int{"x": 1, "y": 1}})
	collection["sources"] = []any{game, display, scene}
	raw, err = json.Marshal(collection)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(path, raw, 0600); err != nil {
		t.Fatal(err)
	}
}

func runHostedGame(t *testing.T, obsExe string, flip bool) {
	t.Helper()
	renderer := os.Getenv("MULTISTREAM_GAME_EXE")
	expected := filepath.Join(os.Getenv("RUNNER_TEMP"), "SyntheticD3D", "Release", "SyntheticD3D.exe")
	if renderer == "" {
		t.Skip("Windows SDK rendering fixture was unavailable")
	}
	if !strings.EqualFold(filepath.Clean(renderer), expected) {
		t.Fatal("unexpected D3D fixture")
	}
	name := "Synthetic" + rand.Text()
	desktop := activateHostedFixture(t, name)
	background := solidFixture(t, name+"Background", name, 0x434343, false)
	title := name + "Game"
	prefix := ""
	var swapFlag uintptr
	if flip {
		prefix = "Flip"
		title = "SyntheticFlip" + name
		swapFlag = 32
	}
	gameProcess := startFixtureProcess(t, name, renderer, title)
	gameWindow := windowByProcess(t, name, gameProcess, title)
	settingsDir := t.TempDir()
	t.Setenv("MULTISTREAM_GRAPHICS_DIR", settingsDir)
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	layerProcess := startFixtureProcess(t, name, self, "-test.run=^TestHostedOverlayFixture$", "-test.timeout=3m")
	setState := func(state string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(settingsDir, state), []byte("set"), 0600); err != nil {
			t.Fatal(err)
		}
		waitForFile(t, filepath.Join(settingsDir, state+"-ready"), 10*time.Second)
	}
	setState("public-red")
	layer := windowByProcess(t, name, layerProcess, "Twitch · 私有聊天")
	checkGame := func() {
		t.Helper()
		desktop.check(t)
		var pid uint32
		hostedUser.NewProc("GetWindowThreadProcessId").Call(gameWindow, uintptr(unsafe.Pointer(&pid)))
		if pid != gameProcess.ProcessId {
			t.Fatal("synthetic game window identity was lost")
		}
	}
	position := func() {
		t.Helper()
		checkGame()
		set := hostedUser.NewProc("SetWindowPos")
		// Put the game above its background in the normal window band. The
		// product alone sets its own topmost style. The last call preserves Z.
		for _, w := range [][7]uintptr{{background, ^uintptr(1), 0, 0, desktop.width, desktop.height, 0x10}, {gameWindow, 0, 0, 0, 320, 180, 0x10}, {layer, 0, 8, 8, 190, 92, 0x14}} {
			if ok, _, _ := set.Call(w[0], w[1], w[2], w[3], w[4], w[5], w[6]); ok == 0 {
				t.Fatal("cannot position synthetic composition")
			}
		}
	}
	position()
	dir := filepath.Join(t.TempDir(), "portable")
	copyRuntime(t, filepath.Clean(filepath.Join(filepath.Dir(obsExe), "..", "..")), dir)
	password := rand.Text()
	port := freePort(t)
	seedGame(t, dir, title, desktop.device, password, port)
	process := launch(t, filepath.Join(dir, "bin", "64bit"), name)
	ctx, cancel := context.WithTimeout(t.Context(), 115*time.Second)
	defer cancel()
	var client *obs.Client
	for until := time.Now().Add(30 * time.Second); time.Now().Before(until); {
		if rc, _ := windows.WaitForSingleObject(process, 0); rc == windows.WAIT_OBJECT_0 {
			break
		}
		if client, _ = obs.Dial(ctx, port, password); client != nil {
			break
		}
		time.Sleep(150 * time.Millisecond)
	}
	if client == nil {
		t.Skip("OBS could not initialize a frontend on the isolated graphics desktop")
	}
	defer client.Close()
	var inputs struct {
		Inputs []struct {
			Kind string `json:"inputKind"`
			Name string `json:"inputName"`
		} `json:"inputs"`
	}
	for ctx.Err() == nil {
		if err = client.FixtureRequest(ctx, "GetInputList", nil, &inputs); err == nil {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	got := map[string]string{}
	for _, input := range inputs.Inputs {
		got[input.Name] = input.Kind
	}
	if err != nil || len(inputs.Inputs) != 2 || got["Game"] != "game_capture" || got["Screen"] != "monitor_capture" {
		t.Fatal("unexpected inputs on isolated game desktop")
	}
	type counts struct{ gameBlue, gameGreen, screenBlue, screenRed, screenGreen, screenGray, screenAmber, screenMarker int }
	// Read the two independent source inputs. A screenshot of the program
	// scene can put the game above the monitor and hide the public overlay.
	scale := max(2, (int(desktop.width)+959)/960)
	read := func() (counts, bool) {
		checkGame()
		g, err1 := sourceFrame(ctx, client, "Game", 160, 90)
		screen, err2 := sourceFrame(ctx, client, "Screen", int(desktop.width)/scale, int(desktop.height)/scale)
		var c counts
		if err1 == nil {
			c.gameBlue, c.gameGreen = colorCount(g, 33, 79, 192), colorCount(g, 41, 199, 83)
		}
		if err2 == nil {
			c.screenBlue, c.screenRed = colorCount(screen, 33, 79, 192), colorCount(screen, 203, 69, 46)
			c.screenGreen, c.screenGray = colorCount(screen, 41, 199, 83), colorCount(screen, 67, 67, 67)
			c.screenAmber, c.screenMarker = colorCount(screen, 232, 158, 35), colorCount(screen, 221, 51, 205)
		}
		return c, err2 == nil
	}
	var initial counts
	for until := time.Now().Add(18 * time.Second); time.Now().Before(until); {
		position()
		initial, _ = read()
		if initial.gameBlue > 300 && initial.screenBlue > 300 && initial.screenRed > 100 && initial.screenGray > 300 {
			break
		}
		time.Sleep(175 * time.Millisecond)
	}
	t.Logf("game initial blue=%d; other source DXGI screen gray=%d, blue=%d, public red overlay=%d", initial.gameBlue, initial.screenGray, initial.screenBlue, initial.screenRed)
	gameVerified := initial.gameBlue >= 300
	if initial.screenBlue < 300 || initial.screenRed < 100 || initial.screenGray < 300 || !usedCaptureMethod(dir, "method: DXGI") {
		type rect struct{ left, top, right, bottom int32 }
		var bounds rect
		visible, _, _ := hostedUser.NewProc("IsWindowVisible").Call(layer)
		var affinity uint32
		readable, _, _ := hostedUser.NewProc("GetWindowDisplayAffinity").Call(layer, uintptr(unsafe.Pointer(&affinity)))
		hostedUser.NewProc("GetWindowRect").Call(layer, uintptr(unsafe.Pointer(&bounds)))
		t.Logf("fixture overlay visible=%t affinity_readable=%t affinity=0x%x bounds=(%d,%d,%d,%d)", visible != 0, readable != 0, affinity, bounds.left, bounds.top, bounds.right, bounds.bottom)
		t.Skip("independent DXGI game and overlay positive controls were unavailable")
	}
	setState("private-green")
	time.Sleep(800 * time.Millisecond)
	for range 3 {
		current, valid := read()
		if !valid || (gameVerified && current.gameBlue < 300) || current.screenBlue < 300 {
			t.Fatal("lost a previously confirmed blue game during the private phase")
		}
		if current.gameGreen != 0 || current.screenGreen != 0 {
			t.Fatalf("private native overlay green pixels: game=%d, DXGI=%d", current.gameGreen, current.screenGreen)
		}
		time.Sleep(180 * time.Millisecond)
	}
	setState("public-green")
	var restored counts
	for until := time.Now().Add(6 * time.Second); time.Now().Before(until); {
		restored, _ = read()
		if restored.screenGreen > 100 && (!gameVerified || restored.gameBlue > 300) {
			break
		}
		time.Sleep(150 * time.Millisecond)
	}
	t.Logf("game source verified=%t; native private green: game=%d, DXGI=0 over three frames; public green: game=%d, DXGI=%d; game blue=%d", gameVerified, 0, restored.gameGreen, restored.screenGreen, restored.gameBlue)
	if restored.screenGreen < 100 || (gameVerified && restored.gameBlue < 300) {
		t.Skip("restored independent display control did not recover")
	}
	mode := func(w uintptr) uintptr {
		checkGame()
		var result uintptr
		ok, _, _ := hostedUser.NewProc("SendMessageTimeoutW").Call(gameWindow, 0x8000+29, w, 0, 2, 5000, uintptr(unsafe.Pointer(&result)))
		if ok == 0 {
			return 0
		}
		return result
	}
	for _, variant := range []struct {
		name    string
		request uintptr
		flags   uintptr
	}{{"Borderless", 1, 11}, {"TopmostBorderless", 4, 27}, {"Exclusive", 2, 15}} {
		t.Run(prefix+variant.name, func(t *testing.T) {
			// The overlay is already visible. From here through sampling only
			// the game's own window is allowed to request a mode/focus change.
			t.Cleanup(func() { mode(0) })
			if mode(variant.request) == 0 {
				t.Skip("the synthetic rendering application could not enter this display mode")
			}
			// Give DWM time to settle and the overlay one bounded recovery cycle.
			time.Sleep(1400 * time.Millisecond)
			var current counts
			var flags uintptr
			fullArea := (int(desktop.width) / scale) * (int(desktop.height) / scale)
			var samples, withOverlay int
			for until := time.Now().Add(7 * time.Second); time.Now().Before(until); {
				flags = mode(3)
				current, _ = read()
				if flags == (variant.flags|swapFlag) && current.screenBlue >= fullArea*65/100 {
					samples++
					if current.screenGreen > 100 {
						withOverlay++
					}
					if samples >= 3 {
						break
					}
				} else {
					samples, withOverlay = 0, 0
				}
				time.Sleep(175 * time.Millisecond)
			}
			t.Logf("foreground=%t bounds_cover_monitor=%t DXGI_exclusive=%t competing_topmost=%t flip_discard=%t blue=%d of %d green_overlay=%d qualifying_frames=%d overlay_frames=%d", flags&1 != 0, flags&2 != 0, flags&4 != 0, flags&16 != 0, flags&32 != 0, current.screenBlue, fullArea, current.screenGreen, samples, withOverlay)
			if samples < 3 {
				t.Skip("no positive control for the requested focused full-screen mode")
			}
			if withOverlay != 3 {
				if variant.request == 2 {
					t.Skip("exclusive foreground game was captured; ordinary topmost overlay was not reliably visible")
				}
				t.Fatal("focused borderless game obscured the ordinary topmost product overlay")
			}
			// Require fresh pixels from both processes while focus, bounds, swap
			// effect and exclusivity remain unchanged. No color swap on the layer
			// window itself: an ordinary new event is its only stimulus.
			for _, pulse := range []bool{true, false} {
				action, command := "clear", uintptr(6)
				if pulse {
					action, command = "pulse", 5
				}
				if variant.request == 4 {
					// Issue a second and third raise from the game's own
					// process. The chat pane must recover without a hotkey.
					if mode(7) == 0 {
						t.Fatal("foreground game could not reassert topmost")
					}
					t.Logf("%s: game reasserted topmost without resizing", action)
				}
				if mode(command) == 0 {
					t.Fatal("synthetic game color switch failed")
				}
				setState(action + "-" + variant.name)
				stable := 0
				var c counts
				for until := time.Now().Add(5 * time.Second); time.Now().Before(until); {
					before := mode(3)
					c, _ = read()
					game, marker := c.screenBlue, c.screenMarker == 0
					if pulse {
						game, marker = c.screenAmber, c.screenMarker > 30
					}
					if before == variant.flags|swapFlag && mode(3) == before && game >= fullArea*65/100 && c.screenGreen > 100 && marker {
						stable++
						if stable == 3 {
							break
						}
					} else {
						stable = 0
					}
					time.Sleep(160 * time.Millisecond)
				}
				t.Logf("%s: blue=%d amber=%d green=%d chat_marker=%d stable_frames=%d", action, c.screenBlue, c.screenAmber, c.screenGreen, c.screenMarker, stable)
				if stable != 3 {
					t.Fatal("game and live chat did not update together in the selected mode")
				}
			}
		})
	}
	if err := os.WriteFile(filepath.Join(settingsDir, "stop"), []byte("done"), 0600); err != nil {
		t.Fatal(err)
	}
	if !gameVerified {
		t.Skip("native OBS game source did not return the blue rendering control; display-mode trials used DXGI independently")
	}
}

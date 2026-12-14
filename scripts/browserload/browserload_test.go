// Run on a desktop with MULTISTREAM_TEST_CHROME set to the absolute path of
// Chrome or Edge: go test -v -count=1 ./scripts/browserload
package browserload_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/app"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/chat"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/config"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/localui"
)

const count = 1000

// The first animation callback runs before paint. Sample in the subsequent
// animation frame, after the browser has had a chance to paint the new row.
const probe = `
const seen = new Set(), samples = [];
let submitted = false;
new MutationObserver((changes) => {
  const batch = [];
  for (const change of changes) {
    for (const element of change.addedNodes) {
      if (!element.classList?.contains("chat-msg")) continue;
      const text = element.textContent.match(/fixture-(\d+)$/);
      if (!text || seen.has(text[1])) continue;
      seen.add(text[1]);
      batch.push(Date.parse(element.querySelector("time").dateTime));
    }
  }
  if (batch.length) requestAnimationFrame(() => requestAnimationFrame(() => {
    const now = Date.now();
    for (const published of batch) samples.push(now - published);
    if (samples.length === 1000 && !submitted) {
      submitted = true;
      fetch("/test-result", {method:"POST",body:JSON.stringify(samples)});
    }
  }));
}).observe(document.body, {childList:true, subtree:true});
`

type browserFixture struct {
	host       string
	app        *app.App
	store      *config.Store
	subscribed <-chan struct{}
	result     <-chan json.RawMessage
	ctx        context.Context
}

func startBrowser(t *testing.T, script string) browserFixture {
	t.Helper()
	return startBrowserAtSize(t, script, "1280,1200")
}

func startBrowserAtSize(t *testing.T, script, size string) browserFixture {
	t.Helper()
	store, err := config.Open(t.TempDir(), false)
	if err != nil {
		t.Fatal(err)
	}
	return startWithStore(t, script, size, store)
}

func startWithStore(t *testing.T, script, size string, store *config.Store) browserFixture {
	t.Helper()
	return startWithLaunch(t, script, size, store, func(string) error { return nil })
}
func startWithLaunch(t *testing.T, script, size string, store *config.Store, launch func(string) error) browserFixture {
	t.Helper()
	chrome := os.Getenv("MULTISTREAM_TEST_CHROME")
	if chrome == "" {
		t.Skip("set MULTISTREAM_TEST_CHROME to run the optional browser benchmark")
	}
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	host := ln.Addr().String()
	controller := app.NewAtPort(store, launch, ln.Addr().(*net.TCPAddr).Port)
	t.Cleanup(controller.Close)
	console := localui.New(controller, host, func() {})
	subscribed := make(chan struct{}, 1)
	// The console and the independent authorization tab can finish together.
	result := make(chan json.RawMessage, 2)
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Host != host {
			// The production listener decides which OAuth callback aliases are
			// accepted. Never expose the test-only routes on an alternate host.
			console.ServeHTTP(w, r)
			return
		}
		switch r.URL.Path {
		case "/test-start":
			http.Redirect(w, r, console.BrowserURL(), http.StatusFound)
		case "/", "/oauth/vklive":
			if r.Method != http.MethodGet {
				console.ServeHTTP(w, r)
				return
			}
			// Use the actual embedded page and preserve its CSP and dependencies.
			page := httptest.NewRecorder()
			console.ServeHTTP(page, r)
			for key, values := range page.Header() {
				w.Header()[key] = values
			}
			fmt.Fprint(w, strings.Replace(page.Body.String(), "</head>", `<script defer src="/test-probe.js"></script></head>`, 1))
		case "/test-probe.js":
			w.Header().Set("Content-Type", "text/javascript")
			fmt.Fprint(w, script)
		case "/test-result":
			if r.Method != "POST" || r.Header.Get("Origin") != "http://"+host {
				http.Error(w, "wrong origin", http.StatusForbidden)
				return
			}
			var values json.RawMessage
			if json.NewDecoder(http.MaxBytesReader(w, r.Body, 16000)).Decode(&values) == nil {
				select {
				case result <- values:
				default:
				}
			}
			w.WriteHeader(http.StatusNoContent)
		case "/api/events":
			select {
			case subscribed <- struct{}{}:
			default:
			}
			console.ServeHTTP(w, r)
		default:
			console.ServeHTTP(w, r)
		}
	})
	server := &http.Server{Handler: handler, ReadHeaderTimeout: 3 * time.Second}
	go server.Serve(ln)
	t.Cleanup(func() { server.Close() })
	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
	t.Cleanup(cancel)
	openTestWindow(t, ctx, chrome, size, "http://"+host+"/test-start")
	return browserFixture{host, controller, store, subscribed, result, ctx}
}

func openTestWindow(t *testing.T, parent context.Context, chrome, size, startURL string) {
	t.Helper()
	ctx, cancel := context.WithCancel(parent)
	t.Cleanup(cancel)
	profile := t.TempDir()
	args := []string{"--headless", "--disable-gpu", "--disable-background-networking", "--no-first-run", "--disable-component-update", "--window-size=" + size, "--user-data-dir=" + profile}
	if runtime.GOOS == "windows" && strings.EqualFold(filepath.Base(chrome), "msedge.exe") {
		// Keep ownership of this isolated test process through cancel/Wait.
		// https://github.com/microsoft/playwright/blob/main/packages/playwright-core/src/server/chromium/chromiumSwitches.ts
		args = append(args, "--edge-skip-compat-layer-relaunch")
	}
	if strings.HasPrefix(size, "390,") {
		// The tab strip in recent Chromium builds forces an inner width of
		// at least ~500px even in headless mode. App windows have no strip.
		startURL = "--app=" + startURL
	}
	cmd := exec.CommandContext(ctx, chrome, append(args, startURL)...)
	if runtime.GOOS != "windows" {
		// Let Chromium flush the profile and wait for renderer processes.
		// CommandContext otherwise sends SIGKILL immediately.
		cmd.Cancel = func() error { return cmd.Process.Signal(syscall.SIGTERM) }
		cmd.WaitDelay = 3 * time.Second
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		cancel()
		_ = cmd.Wait()
		if err := retireProfile(profile, time.Sleep); err != nil {
			t.Errorf("clean up test browser profile: %v", err)
		}
	})
}

// Chromium helpers can recreate a successfully removed directory after the
// main process has exited. Wait for a quiet interval before testing.T removes
// the parent shared with the config store. Only touch this test's profile.
func retireProfile(profile string, wait func(time.Duration)) error {
	deadline := time.Now().Add(4 * time.Second)
	for {
		err := os.RemoveAll(profile)
		wait(150 * time.Millisecond)
		if err == nil {
			_, err = os.Lstat(profile)
			if os.IsNotExist(err) {
				return nil
			}
			if err == nil {
				err = fmt.Errorf("profile was recreated after browser exit")
			}
		}
		if time.Now().After(deadline) {
			return err
		}
	}
}

func TestLateProfileWrite(t *testing.T) {
	profile := t.TempDir()
	configDir := t.TempDir()
	waits := 0
	err := retireProfile(profile, func(time.Duration) {
		waits++
		if waits == 1 {
			if err := os.Mkdir(profile, 0700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(profile, "late"), nil, 0600); err != nil {
				t.Fatal(err)
			}
		}
	})
	if err != nil || waits != 2 {
		t.Fatalf("profile cleanup took %d attempts: %v", waits, err)
	}
	if _, err := os.Lstat(profile); !os.IsNotExist(err) {
		t.Fatalf("profile still present: %v", err)
	}
	if _, err := os.Stat(configDir); err != nil {
		t.Fatal(err)
	}
}

func TestBrowserChatLoad(t *testing.T) {
	fixture := startBrowser(t, probe)
	ctx, controller, subscribed, result := fixture.ctx, fixture.app, fixture.subscribed, fixture.result
	select {
	case <-subscribed:
	case <-ctx.Done():
		t.Fatal("browser did not subscribe")
	}
	start := time.Now()
	for i := 0; i < count; i++ {
		due := start.Add(time.Duration(i) * 10 * time.Millisecond)
		time.Sleep(time.Until(due))
		platform := config.IDs[i%len(config.IDs)]
		controller.Events.Publish(chat.Event{Platform: platform, RoomID: "fixture", Kind: "message", AuthorName: "测试", EventID: strconv.Itoa(i), Text: "fixture-" + strconv.Itoa(i)})
	}
	elapsed := time.Since(start)
	select {
	case data := <-result:
		var samples []int
		if err := json.Unmarshal(data, &samples); err != nil || len(samples) != count {
			t.Fatal("invalid browser samples")
		}
		sort.Ints(samples)
		p95 := samples[(95*count+99)/100-1]
		t.Logf("%d messages, %.1f/s; receipt to post-paint opportunity p50=%dms p95=%dms max=%dms", count, float64(count-1)/elapsed.Seconds(), samples[count/2-1], p95, samples[count-1])
		if p95 > 500 {
			t.Fatalf("chat UI p95 exceeds 500 ms")
		}
	case <-ctx.Done():
		t.Fatal("timed out waiting for all messages to render")
	}
}

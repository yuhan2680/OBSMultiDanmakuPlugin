//go:build linux || darwin

package main

import (
	"crypto/rand"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

// Opt in only on a desktop reserved for acceptance. A browser must evaluate
// the page and echo the fragment; an open(1) exit status alone is insufficient.
func TestSystemBrowserRoundTrip(t *testing.T) {
	if os.Getenv("MULTISTREAM_TEST_SYSTEM_BROWSER") != "1" {
		t.Skip("requires a dedicated graphical desktop with a default browser")
	}
	ticket := rand.Text()
	seen := make(chan struct{}, 1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/":
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			fmt.Fprint(w, `<!doctype html><title>Browser acceptance</title><script>
fetch("/opened",{method:"POST",headers:{"X-Test-Ticket":location.hash.slice(1)}})
</script>`)
		case r.Method == http.MethodPost && r.URL.Path == "/opened" && r.Header.Get("X-Test-Ticket") == ticket:
			select {
			case seen <- struct{}{}:
			default:
			}
			w.WriteHeader(http.StatusNoContent)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	if err := openBrowser(server.URL + "/#" + ticket); err != nil {
		t.Fatalf("system browser launcher failed: %v", err)
	}
	select {
	case <-seen:
		t.Log("System browser opened the loopback page and returned its fragment.")
	case <-time.After(45 * time.Second):
		t.Fatal("system browser did not render the local test page")
	}
}

func TestDesktopBrowserArgumentsAndFallback(t *testing.T) {
	bin := t.TempDir()
	name := "open"
	if runtime.GOOS == "linux" {
		name = "xdg-open"
	}
	opener := filepath.Join(bin, name)
	log := filepath.Join(bin, "arg")
	t.Setenv("PATH", bin)
	t.Setenv("RECORDED", log)
	t.Setenv("DISPLAY", ":test")
	t.Setenv("WAYLAND_DISPLAY", "")
	// A recording executable stands in for the user's browser. No desktop
	// windows are shown and the fragment cannot be interpreted by a shell.
	if err := os.WriteFile(opener, []byte("#!/bin/sh\n[ \"$#\" = 1 ] || exit 2\nprintf '%s' \"$1\" > \"$RECORDED\"\n"), 0700); err != nil {
		t.Fatal(err)
	}
	const url = "http://127.0.0.1:17863/#token=test-one&param=$HOME"
	if err := openBrowser(url); err != nil {
		t.Fatal(err)
	}
	if b, err := os.ReadFile(log); err != nil || string(b) != url {
		t.Fatal("desktop handler did not receive exactly the original URL")
	}
	if err := os.WriteFile(opener, []byte("#!/bin/sh\nexit 3\n"), 0700); err != nil {
		t.Fatal(err)
	}
	if openBrowser(url) == nil {
		t.Fatal("handler failure must permit a terminal fallback")
	}
	if runtime.GOOS == "linux" {
		t.Setenv("DISPLAY", "")
		if openBrowser(url) == nil {
			t.Fatal("headless desktop was accepted")
		}
	}
}

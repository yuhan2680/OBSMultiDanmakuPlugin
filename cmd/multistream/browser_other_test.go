//go:build linux || darwin

package main

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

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

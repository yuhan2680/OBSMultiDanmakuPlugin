//go:build windows || linux || darwin

package desktop

import (
	"path/filepath"
	"testing"
	"time"
)

func TestCurrentProfileActivation(t *testing.T) {
	dir := t.TempDir()
	ch, stop, err := ListenActivation(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer stop()
	if Activate(filepath.Join(dir, "different")) {
		t.Fatal("activated different profile")
	}
	if !Activate(dir) {
		t.Fatal("existing instance unavailable")
	}
	select {
	case <-ch:
	case <-time.After(time.Second):
		t.Fatal("unable to wake existing instance")
	}
	stop()
	if Activate(dir) {
		t.Fatal("stale notification endpoint")
	}
}

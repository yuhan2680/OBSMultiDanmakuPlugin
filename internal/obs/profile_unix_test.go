//go:build darwin || linux

package obs

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestOfflineWizardDetectsRunningOBS(t *testing.T) {
	// Use a synthetic executable with the same process name, without touching
	// a real OBS profile or requiring the graphical application in CI.
	sleep, err := os.ReadFile("/bin/sleep")
	if err != nil {
		t.Fatal(err)
	}
	program := filepath.Join(t.TempDir(), "obs")
	if err := os.WriteFile(program, sleep, 0700); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(program, "30")
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() {
		cmd.Process.Kill()
		cmd.Wait()
	}()
	if err := requireOBSClosed(); !errors.Is(err, errRunning) {
		t.Fatalf("expected running OBS to block an offline write, got %v", err)
	}
}

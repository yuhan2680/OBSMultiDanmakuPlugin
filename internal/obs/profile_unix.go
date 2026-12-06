//go:build darwin || linux

package obs

import (
	"context"
	"errors"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

func requireOBSClosed() error {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	// Both platforms provide the executable name via ucomm, independent of
	// the process arguments. Only inspect names, never command lines.
	out, err := exec.CommandContext(ctx, "/bin/ps", "-A", "-o", "ucomm=").Output()
	if err != nil || len(out) == 0 {
		return errors.New("无法确认 OBS 已退出")
	}
	for name := range strings.SplitSeq(string(out), "\n") {
		switch strings.ToLower(filepath.Base(strings.TrimSpace(name))) {
		case "obs", "obs-studio":
			return errRunning
		}
	}
	return nil
}

//go:build !windows

package extra

import "os/exec"

func hideWorker(*exec.Cmd) {}

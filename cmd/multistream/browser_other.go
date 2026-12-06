//go:build !windows

package main

import (
	"errors"
	"os"
	"os/exec"
	"runtime"
	"time"
)

func openBrowser(address string) error {
	var command string
	switch runtime.GOOS {
	case "linux":
		if os.Getenv("DISPLAY") == "" && os.Getenv("WAYLAND_DISPLAY") == "" {
			return errors.New("没有可用图形桌面，请使用终端显示的控制台链接")
		}
		command = "xdg-open"
	case "darwin":
		command = "open"
	default:
		return errors.New("本系统需手动打开控制台链接")
	}
	// Pass exactly one argument. Some xdg-open installations keep running
	// with the browser; others return immediately with a handler error.
	cmd := exec.Command(command, address)
	if err := cmd.Start(); err != nil {
		return err
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	select {
	case err := <-done:
		return err
	case <-time.After(700 * time.Millisecond):
		return nil
	}
}

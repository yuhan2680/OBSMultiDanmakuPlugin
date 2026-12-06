//go:build !windows

package main

import "errors"

func openBrowser(string) error { return errors.New("自动打开浏览器需要 Windows") }

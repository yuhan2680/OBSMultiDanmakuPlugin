//go:build !windows

package main

func chooseRecording(bool) (string, error) {
	return "", errSelectRecording
}

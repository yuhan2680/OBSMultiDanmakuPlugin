//go:build !windows

package main

func chooseRecording(bool, string) (string, error) {
	return "", errSelectRecording
}

func chooseReport(string) (string, error) { return "", errReviewPaths }

package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/synccheck"
)

func TestPlayerInputs(t *testing.T) {
	var seen []string
	picker := func(alt bool, prompt string) (string, error) {
		if !alt {
			t.Fatal("decoder choice lost")
		}
		seen = append(seen, prompt)
		return "selection", nil
	}
	files, ok, err := playerInputs(nil, true, false, picker)
	if err != nil || !ok || len(seen) != 4 {
		t.Fatal(err, ok, seen)
	}
	for i, role := range synccheck.PlayerNames() {
		if !strings.Contains(seen[i], role) || files[i] != "selection" {
			t.Fatal("dialog order", seen)
		}
	}
	for _, args := range [][]string{nil, {"one"}, {"a", "b", "c"}, {"a", "b", "c", "d", "e"}} {
		if _, ok, err := playerInputs(args, true, true, picker); !errors.Is(err, errPlayerInputs) || ok {
			t.Fatal(args, err)
		}
	}
	if _, ok, err := playerInputs([]string{"a", "b", "c", "d"}, true, true, picker); err != nil || !ok || len(seen) != 4 {
		t.Fatal("CLI opened dialogs")
	}
	files, ok, err = playerInputs(nil, false, false, func(bool, string) (string, error) { return "", nil })
	if err != nil || ok || files != [4]string{} {
		t.Fatal("cancel must not write a report")
	}
}

func TestCompareRecordingsPrivateReports(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	paths := [4]string{"private-user.mp4", "https://private-user.invalid/", "private-user.wav", "private-user.mkv"}
	var out bytes.Buffer
	if err := compareRecordings(t.Context(), &out, paths, true, true); err == nil {
		t.Fatal("invalid files accepted")
	}
	var report synccheck.Players
	if json.Unmarshal(out.Bytes(), &report) != nil || report.Schema != synccheck.PlayerSchema || report.WithinBudget() || strings.Contains(out.String(), "private-user") {
		t.Fatal("JSON output")
	}
	if entries, _ := os.ReadDir("."); len(entries) != 0 {
		t.Fatal("unexpected files in JSON mode")
	}
	out.Reset()
	if err := compareRecordings(t.Context(), &out, paths, false, false); err == nil || strings.Contains(out.String(), "private-user") {
		t.Fatal("incomplete result")
	}
	records, _ := filepath.Glob("multistream-players-*.json")
	if len(records) != 1 {
		t.Fatal("missing report")
	}
	for _, p := range []string{records[0], strings.TrimSuffix(records[0], ".json") + ".html"} {
		raw, err := os.ReadFile(p)
		if err != nil || len(raw) == 0 || bytes.Contains(raw, []byte("private-user")) || bytes.Contains(raw, []byte(dir)) {
			t.Fatal("invalid offline report")
		}
	}
}

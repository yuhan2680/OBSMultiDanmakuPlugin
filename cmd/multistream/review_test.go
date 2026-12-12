package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/livecheck"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/synccheck"
)

func TestReviewCommand(t *testing.T) {
	t.Chdir(t.TempDir())
	r := livecheck.New(time.Now()).Snapshot()
	r.Exit = &livecheck.Exit{}
	p := synccheck.Players{Schema: synccheck.PlayerSchema, LimitMS: synccheck.LimitMS, Measured: time.Now().UTC()}
	for i, source := range []string{"local", "youtube", "bilibili", "twitch"} {
		p.Samples[i] = synccheck.PlayerSample{Source: source, Problem: "private path should not be copied"}
	}
	a, err := saveReportData("private-check-*.json", r)
	if err != nil {
		t.Fatal(err)
	}
	b, err := saveReportData("private-players-*.json", p)
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	paths := []string{a, b}
	selects := 0
	choose := func(prompt string) (string, error) {
		if selects >= 2 || !strings.Contains(prompt, []string{"multistream-check", "multistream-players"}[selects]) {
			t.Fatal("incorrect report prompt", prompt)
		}
		selects++
		return paths[selects-1], nil
	}
	if err := reviewCommand(&out, nil, true, choose); !errors.Is(err, errReviewPaths) || selects != 0 {
		t.Fatal("JSON mode popped a picker", err)
	}
	if err := reviewCommand(&out, nil, false, func(prompt string) (string, error) {
		if strings.Contains(prompt, "1 / 2") {
			return a, nil
		}
		return "", nil
	}); err != nil || out.Len() != 0 {
		t.Fatal("cancellation", err)
	}
	if err := reviewCommand(&out, []string{b, a}, false, choose); !errors.Is(err, livecheck.ErrTrialReport) {
		t.Fatal("wrong order", err)
	}
	if err := reviewCommand(&out, paths, true, choose); err != nil || !json.Valid(out.Bytes()) || !bytes.Contains(out.Bytes(), []byte(livecheck.ReviewSchema)) || strings.Contains(out.String(), "private") {
		t.Fatal("review output", err)
	}
	if files, _ := os.ReadDir("."); len(files) != 2 {
		t.Fatal("files written on failure, cancel or JSON mode")
	}
	if err := reviewCommand(&out, nil, false, choose); err != nil || selects != 2 {
		t.Fatal("review file picker", err)
	}
	for _, ext := range []string{".json", ".html"} {
		files, _ := filepath.Glob("multistream-review-*" + ext)
		if len(files) != 1 {
			t.Fatal(files)
		}
		data, err := os.ReadFile(files[0])
		if err != nil || bytes.Contains(data, []byte("private")) || bytes.Contains(data, []byte("<script")) {
			t.Fatal("personal data in report", err)
		}
	}
	if err := os.WriteFile("oversize.json", make([]byte, livecheck.MaxReportBytes+1), 0600); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"https://example.invalid/private.json", "//example.invalid/private.json", `\\example.invalid\share\private.json`, "oversize.json", "notes.txt", "."} {
		if err := reviewCommand(&out, []string{a, name}, true, choose); !errors.Is(err, livecheck.ErrPlayerReport) {
			t.Fatal("invalid recording report accepted", err)
		}
	}
}

package synccheck

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestPlayerComparison(t *testing.T) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("FFmpeg required to synthesize delayed recordings")
	}
	var paths [4]string
	paths[0] = clipPath
	dir := t.TempDir()
	for i, delay := range []string{"0.08", "0.30", "0.25"} {
		paths[i+1] = filepath.Join(dir, "secret-"+delay+".mp4")
		video, audio := "0:v", "1:a"
		if i == 1 {
			video, audio = "1:v", "0:a"
		}
		cmd := exec.CommandContext(t.Context(), "ffmpeg", "-nostdin", "-loglevel", "error", "-i", clipPath, "-itsoffset", delay, "-i", clipPath, "-map", video, "-map", audio, "-map_metadata", "-1", "-c", "copy", paths[i+1])
		if b, err := cmd.CombinedOutput(); err != nil {
			t.Fatal(err, string(b))
		}
	}
	for _, ff := range []bool{true, false} {
		if !ff && runtime.GOOS != "windows" {
			continue
		}
		p, err := ComparePlayers(t.Context(), paths, ff)
		if err != nil || p.Schema != PlayerSchema || p.WithinBudget() || p.LimitMS != 125 || p.Measured.IsZero() {
			t.Fatal(err)
		}
		if !ff && p.Samples[0].Problem == errMFUnavailable.Error() {
			continue
		}
		for i, want := range []float64{0, 80, -300, 250} {
			item := p.Samples[i]
			if item.Result != nil {
				t.Logf("ffmpeg=%v role=%s median=%.1f peak=%.1f pairs=%d", ff, item.Source, item.MedianMS, item.PeakMS, item.Pairs)
			}
			if item.Source != roles[i] || item.Result == nil || item.WithinBudget != (i <= 1) || item.Pairs < 8 || item.DuplicateOf != "" || item.Problem != "" {
				t.Fatal(ff, i, item)
			}
			if i == 0 {
				if item.DifferenceMS != nil {
					t.Fatal("control compared against itself")
				}
			} else if item.DifferenceMS == nil || math.Abs(*item.DifferenceMS-want) > 35 {
				t.Fatal("incorrect relative offset", i)
			}
		}
		page := p.page()
		if page.Good != 2 || page.Over != 2 || page.Unknown != 0 || page.Rows[2].Position >= page.Left || page.Rows[3].Position <= page.Left+page.Band {
			t.Fatal(page)
		}
		var out bytes.Buffer
		if err := p.WriteHTML(&out); err != nil || !strings.Contains(out.String(), "声音晚") || !strings.Contains(out.String(), "声音早") || !strings.Contains(out.String(), "default-src 'none'") || strings.Contains(out.String(), "Zgotmpl") {
			t.Fatal("invalid comparison page", err)
		}
		body, _ := json.Marshal(p)
		for _, private := range []string{dir, "secret-", ".mp4", "file://", "<script", "https://"} {
			if bytes.Contains(body, []byte(private)) || strings.Contains(out.String(), private) {
				t.Fatal("external asset or local path in report")
			}
		}
	}
}

func TestPlayerComparisonIncomplete(t *testing.T) {
	dir := t.TempDir()
	var paths [4]string
	for i, path := range []string{"sensitive1.mp4", "sensitive2.mp4"} {
		paths[i] = filepath.Join(dir, path)
		if err := os.WriteFile(paths[i], []byte("invalid recording sensitive"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	paths[2] = "https://sensitive.invalid/"
	paths[3] = paths[0]
	p, err := ComparePlayers(t.Context(), paths, false)
	if err != nil || p.WithinBudget() || p.page().Unknown != 4 {
		t.Fatal("missing signals marked as passing", err)
	}
	for i, r := range p.Samples {
		if r.Problem == "" || strings.Contains(r.Problem, "sensitive") || r.Result != nil || r.DifferenceMS != nil {
			t.Fatal(r)
		}
		if (i == 1 || i == 3) != (r.DuplicateOf == "local") {
			t.Fatal("identical files not detected", i)
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err = ComparePlayers(ctx, paths, false); !errors.Is(err, context.Canceled) {
		t.Fatal("cancel ignored")
	}
	if msg := Problem(errors.New("sensitive file")); strings.Contains(msg, "sensitive") {
		t.Fatal(msg)
	}
}

func TestPlayerPageUsesRawPeak(t *testing.T) {
	var p Players
	for i := range p.Samples {
		p.Samples[i].Result = &Result{Pairs: 6, MedianMS: 0, PeakMS: 95, WithinBudget: true}
	}
	if !p.WithinBudget() || p.page().Good != 4 {
		t.Fatal("all in bounds")
	}
	p.Samples[1].Result = &Result{Pairs: 8, MedianMS: 12, PeakMS: 200}
	if p.WithinBudget() || p.page().Over != 1 {
		t.Fatal("outlier hidden by median")
	}
	p.Samples[0] = PlayerSample{Problem: "recording unavailable"}
	if p.page().Rows[1].Delta != "缺本机对照" {
		t.Fatal("missing control measured as zero")
	}
}

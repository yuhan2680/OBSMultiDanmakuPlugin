package synccheck

import (
	"errors"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
)

var clipPath = filepath.Join("..", "..", "docs", "media", "sync.mp4")

func TestClip(t *testing.T) {
	path, err := localPath(clipPath)
	if err != nil {
		t.Fatal(err)
	}
	for _, ff := range []bool{false, true} {
		if ff || runtime.GOOS != "windows" {
			if _, err := exec.LookPath("ffmpeg"); err != nil {
				continue
			}
		}
		var v, a track
		got, err := analyzeTracks(t.Context(), path, ff, &v, &a)
		if errors.Is(err, errMFUnavailable) {
			t.Log("native decoder unavailable")
			continue
		}
		t.Logf("ffmpeg=%v: %+v %v, synthetic video=%+v audio=%+v", ff, got, err, v, a)
		if err != nil || !got.WithinBudget || got.Pairs != 10 || got.PeakMS > 50 {
			t.Error("unexpected sync result")
		}
		if runtime.GOOS != "windows" {
			break
		}
	}
}

func TestShiftedMP4(t *testing.T) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("requires ffmpeg")
	}
	for _, tc := range []struct {
		name, video, audio string
		want               float64
	}{
		{"sound later", "0:v", "1:a", 250},
		{"sound early", "1:v", "0:a", -250},
		{"whole second", "0:v", "1:a", 1000},
	} {
		t.Run(tc.name, func(t *testing.T) {
			delay := "0.25"
			if tc.want == 1000 {
				delay = "1"
			}
			out := filepath.Join(t.TempDir(), "本地 样本.mp4")
			cmd := exec.CommandContext(t.Context(), "ffmpeg", "-nostdin", "-v", "error", "-i", clipPath, "-itsoffset", delay, "-i", clipPath, "-map", tc.video, "-map", tc.audio, "-c", "copy", "-map_metadata", "-1", out)
			if data, err := cmd.CombinedOutput(); err != nil {
				t.Fatal(err, string(data))
			}
			for _, ff := range []bool{false, true} {
				got, err := Analyze(t.Context(), out, ff)
				if errors.Is(err, errMFUnavailable) {
					t.Log("native decoder unavailable")
					continue
				}
				t.Logf("ffmpeg=%v: %+v %v", ff, got, err)
				if err != nil || got.WithinBudget || got.Pairs < 8 || math.Abs(got.MedianMS-tc.want) > 55 {
					t.Error("offset lost")
				}
				if runtime.GOOS != "windows" {
					break
				}
			}
		})
	}
}

func TestMidLoop(t *testing.T) {
	for first := range onset {
		for _, shift := range []float64{0, -0.085, 0.125, 0.126, -0.31, 1, -1, 2.25} {
			var v, a []float64
			for i := 0; i < 13; i++ {
				t0 := float64(i) - 0.52 + onset[(first+i)%len(onset)]
				if t0 >= 0 && t0 < 11 {
					v = append(v, t0)
				}
				if t0+shift >= 0 && t0+shift < 11 {
					a = append(a, t0+shift)
				}
			}
			got, err := match(v, a)
			if err != nil || got.Pairs < 7 || got.WithinBudget != (math.Abs(shift) <= .125) || got.MedianMS != 1000*shift {
				t.Fatalf("first=%d shift=%v: %+v %v", first, shift, got, err)
			}
		}
	}
}

func TestRecordedPlayback(t *testing.T) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("requires ffmpeg")
	}
	for _, tc := range []struct {
		name string
		args []string
		ok   bool
	}{
		{"silent", []string{"-c:v", "copy", "-af", "volume=0", "-c:a", "aac"}, false},
		{"cut-off", []string{"-c:v", "copy", "-af", "volume=0:enable=gte(t\\,5)", "-c:a", "aac"}, false},
		{"missing", []string{"-c:v", "copy", "-an"}, false},
		{"recording", []string{"-ss", "2.57", "-vf", "fps=25,scale=854:480", "-c:v", "libx264", "-threads", "2", "-preset", "ultrafast", "-ar", "44100", "-c:a", "aac"}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			out := filepath.Join(t.TempDir(), "本地 & 录屏.mp4")
			args := []string{"-nostdin", "-v", "error", "-threads", "2", "-filter_threads", "1", "-i", clipPath}
			cmd := exec.CommandContext(t.Context(), "ffmpeg", append(append(args, tc.args...), out)...)
			if b, err := cmd.CombinedOutput(); err != nil {
				t.Fatal(err, string(b))
			}
			for _, ff := range []bool{false, true} {
				got, err := Analyze(t.Context(), out, ff)
				if errors.Is(err, errMFUnavailable) {
					t.Log("native decoder unavailable")
					continue
				}
				if (err == nil) != tc.ok || got.WithinBudget != tc.ok {
					t.Fatalf("ffmpeg=%v: %+v %v", ff, got, err)
				}
				if runtime.GOOS != "windows" {
					break
				}
			}
		})
	}
}

func TestInsufficientEvidence(t *testing.T) {
	good := []float64{.4, 1.6, 2.2, 3.6, 4.2, 5.2, 6.6}
	for _, bad := range [][]float64{nil, good[:3], {.4, 1.4, 2.4, 3.4, 4.4}, slices.Delete(slices.Clone(good), 2, 3), {.4, 1.6, 2.2, 2.25, 3.6}} {
		for _, p := range [][2][]float64{{bad, good}, {good, bad}} {
			if got, err := match(p[0], p[1]); err == nil || got.WithinBudget {
				t.Errorf("unexpected result %+v for %v", got, p)
			}
		}
	}
	var p track
	if err := p.observe(0, true); err != nil {
		t.Fatal(err)
	}
	if err := p.observe(.1, false); err != nil || len(p.starts) != 0 {
		t.Error("partial first pulse counted")
	}
	if err := p.observe(.01, true); err == nil {
		t.Error("backward timestamps accepted")
	}
}

func TestRejectInput(t *testing.T) {
	for _, path := range []string{"", "file:///tmp/a.mp4", "https://example.invalid/value.mp4", "//example.invalid/share/x.mp4", `\\example.invalid\share\x.mp4`, t.TempDir()} {
		if _, err := localPath(path); err != errFile {
			t.Error("accepted non-local or non-regular file")
		}
	}
	path := filepath.Join(t.TempDir(), "sensitive-name.m3u8")
	if err := os.WriteFile(path, []byte("#EXTM3U"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, ff := range []bool{false, true} {
		if _, err := Analyze(t.Context(), path, ff); err == nil || strings.Contains(err.Error(), "sensitive-name") {
			t.Error("playlist accepted or name exposed")
		}
	}
	for _, data := range []string{"k=42", "pts_time:1\nk=NaN", "pts_time:0\npts_time:1", "pts_time:NaN\nk=1"} {
		if observations(strings.NewReader(data), &track{}, "k", 0) == nil {
			t.Error("invalid samples accepted")
		}
	}
}

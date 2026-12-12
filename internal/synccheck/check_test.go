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

func TestOBSLoopSeams(t *testing.T) {
	// Fourteen seconds captured downstream of OBS. Two restarts of the
	// media source, and the recording cuts through the final tone.
	video := []float64{.877, 1.977, 3.177, 3.777, 5.177, 5.777, 6.777, 8.177, 8.977, 9.777, 10.977, 12.044, 13.244, 13.844}
	audio := []float64{.85914, 1.89082, 3.09828, 3.692, 5.09519, 5.69891, 6.69737, 8.09057, 8.89327, 9.69274, 10.89018, 12.05118, 13.25862}
	r, err := match(video, audio)
	if err != nil || r.Pairs != 13 || !r.WithinBudget || r.PeakMS != 86.8 {
		t.Fatalf("recording: %+v %v", r, err)
	}
	// A pause on only one track must remain visible in the result.
	v := []float64{.2, 1.4, 2.4, 3.6, 4.2, 5.6}
	a := []float64{.2, 1.4, 2.6, 3.8, 4.4, 5.8}
	r, err = match(v, a)
	if err != nil || r.WithinBudget || r.PeakMS != 200 {
		t.Fatalf("unilateral pause: %+v %v", r, err)
	}
	for _, invalid := range [][]float64{
		{.2, 1.4, 2.66, 3.86, 4.46, 5.86}, // over 250 ms at the seam
		{.2, 1.4, 2.2, 3.4, 4, 5.4},       // backward at the seam
		{.2, 1.4, 2.4, 3.8, 4.4, 5.8},     // jump away from the seam
		a[:4],                             // too short to relax the timing
	} {
		if _, err := phase(invalid); !errors.Is(err, errPattern) {
			t.Errorf("unexpected phase for %v", invalid)
		}
	}
}

func TestLoopTiming(t *testing.T) {
	for start := range onset {
		for _, pause := range []float64{0, .1, .16, .2, .25} {
			var v []float64
			for i := 0; i < scanSeconds; i++ {
				p := start + i
				v = append(v, float64(i)+onset[p%len(onset)]+float64(p/len(onset))*pause)
				if len(v) <= minPairs {
					continue
				}
				for _, offset := range []float64{-1, -.25, -.125, 0, .125, .126, .25, 1} {
					a := slices.Clone(v)
					for j := range a {
						a[j] += offset
					}
					r, err := match(v, a)
					if err != nil || r.Pairs != len(v) || r.WithinBudget != (math.Abs(offset) <= .125) || r.PeakMS != math.Abs(offset)*1000 || r.MedianMS != offset*1000 {
						t.Fatalf("start=%d n=%d pause=%g offset=%g: %+v %v", start, len(v), pause, offset, r, err)
					}
				}
				for k := 1; k < len(v)-1; k++ {
					drop := slices.Delete(slices.Clone(v), k, k+1)
					if _, err := phase(drop); err == nil {
						t.Fatalf("missed dropped pulse at %d in %v", k, v)
					}
				}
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
		// Cuts through both an opening and a closing tone. The native
		// Windows AAC decoder may expose silence from the last packet.
		{"padded-tail", []string{"-ss", "2.22", "-t", "6.05", "-vf", "scale=320:180", "-c:v", "libx264", "-threads", "1", "-g", "60", "-bf", "2", "-preset", "ultrafast", "-ar", "44100", "-b:a", "96k", "-c:a", "aac"}, true},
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

func TestCutAtAudioPadding(t *testing.T) {
	var p track
	for _, s := range []struct {
		at     float64
		strong bool
	}{
		{-0.02322, false}, {-0.0132, true}, {.128, false},
		{1.38, true}, {1.55, false}, {1.98, true}, {2.14, false}, {2.98, true}, {3.14, false}, {4.38, true}, {4.54, false}, {5.18, true}, {5.34, false},
		{5.97753, true}, {6.04719, false}, {6.06, false},
	} {
		if err := p.observe(s.at, s.strong); err != nil {
			t.Fatal(s, err)
		}
	}
	if !slices.Equal(p.starts, []float64{1.38, 1.98, 2.98, 4.38, 5.18}) || !p.covered(5) {
		t.Fatal("edge counted or body lost", p.starts)
	}
	for _, s := range []struct {
		at     float64
		strong bool
	}{{6.08, true}, {6.12, false}} {
		q := p
		if err := q.observe(s.at, s.strong); !errors.Is(err, errDuration) {
			t.Fatal("short interior signal accepted", s, err)
		}
	}
	var frozen track
	if frozen.observe(0, true) != nil || !errors.Is(frozen.observe(.5, true), errDuration) {
		t.Fatal("long first signal ignored")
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

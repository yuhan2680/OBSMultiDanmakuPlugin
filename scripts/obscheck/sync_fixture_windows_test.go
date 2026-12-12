//go:build windows && obscheck

package obscheck

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/abema/go-mp4"
	"github.com/bluenviron/gortmplib/pkg/message"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/livecheck"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/synccheck"
)

// Generate deterministic A/V cues. The center flashes for five frames
// every second while a sine wave plays. The corners stay navy to retain
// the independent program-preview check. No desktop or device is opened.
func syncFixture(t *testing.T, dir, ffmpeg string) string {
	t.Helper()
	dst := filepath.Join(dir, "pulse.flv")
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, ffmpeg, "-hide_banner", "-nostdin", "-v", "error",
		"-f", "lavfi", "-i", `color=c=navy:s=320x180:r=30,drawbox=x=120:y=50:w=80:h=80:color=white:t=fill:enable='lt(mod(t,1),0.16)'`,
		"-f", "lavfi", "-i", `aevalsrc='if(lt(mod(t,1),0.16),0.45*sin(2*PI*880*t),0)':s=44100`,
		"-t", "15", "-c:v", "libx264", "-pix_fmt", "yuv420p", "-g", "60", "-bf", "2", "-c:a", "aac", "-b:a", "96k", "-ac", "2", "-map_metadata", "-1", dst)
	if useCard() {
		// Keep the existing preview sentinel, with the timing pattern from
		// the same local recording card as the portable package.
		cmd = exec.CommandContext(ctx, ffmpeg, "-nostdin", "-v", "error", "-threads", "2", "-i", "../../docs/media/sync.mp4",
			"-vf", "scale=320:180,drawbox=x=8:y=8:w=32:h=32:color=navy:t=fill",
			"-c:v", "libx264", "-threads", "2", "-pix_fmt", "yuv420p", "-g", "60", "-bf", "2",
			"-ar", "44100", "-c:a", "aac", "-b:a", "96k", "-ac", "2", "-map_metadata", "-1", dst)
	}
	if b, err := cmd.CombinedOutput(); err != nil {
		t.Fatal("creating generated fixture", err, string(b))
	}
	return dst
}

// Retain small, independently decodable FLV windows from the sink, never
// the full soak. Timestamps are taken from the transmitted packets, including
// the signed H.264 composition offset. Both tracks share one time origin.
type clip struct {
	data     bytes.Buffer
	origin   time.Duration
	duration time.Duration
	span     time.Duration
}

func clipSpan() time.Duration {
	if useCard() {
		// Cross a loop boundary even when sampling just after a restart.
		return 16 * time.Second
	}
	return 6 * time.Second
}

func (c *clip) tag(kind byte, dts time.Duration, header, payload []byte) {
	n := len(header) + len(payload)
	stamp := uint32((dts - c.origin) / time.Millisecond)
	c.data.Write([]byte{kind, byte(n >> 16), byte(n >> 8), byte(n), byte(stamp >> 16), byte(stamp >> 8), byte(stamp), byte(stamp >> 24), 0, 0, 0})
	c.data.Write(header)
	c.data.Write(payload)
	c.data.Write(binary.BigEndian.AppendUint32(nil, uint32(n+11)))
}
func newClip(at time.Duration, vc, ac []byte) *clip {
	c := &clip{origin: at, span: clipSpan()}
	c.data.Write([]byte{'F', 'L', 'V', 1, 5, 0, 0, 0, 9, 0, 0, 0, 0})
	c.tag(9, at, []byte{0x17, 0, 0, 0, 0}, vc)
	c.tag(8, at, []byte{0xaf, 0}, ac)
	return c
}
func (c *clip) append(m message.Message) {
	if c == nil || c.duration >= c.span {
		return
	}
	switch v := m.(type) {
	case *message.Video:
		if v.DTS >= c.origin {
			c.duration = v.DTS - c.origin
			offset := uint32(v.PTSDelta / time.Millisecond)
			c.tag(9, v.DTS, []byte{byte(v.FrameType)<<4 | 7, 1, byte(offset >> 16), byte(offset >> 8), byte(offset)}, v.AU)
		}
	case *message.Audio:
		if v.DTS >= c.origin {
			c.tag(8, v.DTS, []byte{0xaf, 1}, v.AU)
		}
	}
}
func avcBytes(v *message.Video) []byte {
	var data bytes.Buffer
	if v.AVCConfig == nil {
		return nil
	}
	if _, err := mp4.Marshal(&data, v.AVCConfig, mp4.Context{}); err != nil {
		return nil
	}
	return data.Bytes()
}

func pulseTimes(t *testing.T, ffmpeg, file string, audio bool, span float64) []float64 {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	// Decode both tracks independently. Keep original PTS so that the
	// decoder cannot align their beginnings and accidentally hide A/V drift.
	stream, filter, key, threshold := "0:v:0", "-vf", "lavfi.signalstats.YAVG", 160.0
	chain := "crop=40:40:140:70,signalstats,metadata=print:key=" + key + ":file=-"
	if audio {
		stream, filter, key, threshold = "0:a:0", "-af", "lavfi.astats.Overall.Peak_level", -42.0
		chain = "aresample=8000,asetnsamples=n=80:p=0,astats=metadata=1:reset=1,ametadata=print:key=" + key + ":file=-"
	}
	cmd := exec.CommandContext(ctx, ffmpeg, "-hide_banner", "-nostdin", "-v", "error", "-xerror", "-copyts", "-i", file, "-map", stream, filter, chain, "-f", "null", "-")
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	b, err := cmd.Output()
	if err != nil {
		t.Fatal("decoder failed", err, stderr.String())
	}
	var starts []float64
	var at float64
	on := false
	for _, raw := range strings.Split(string(b), "\n") {
		line := strings.TrimSpace(raw)
		if _, value, ok := strings.Cut(line, "pts_time:"); ok {
			at, err = strconv.ParseFloat(strings.TrimSpace(value), 64)
			if err != nil {
				t.Fatal("missing presentation time", line)
			}
		}
		if value, ok := strings.CutPrefix(line, key+"="); ok {
			n, err := strconv.ParseFloat(value, 64)
			if err != nil {
				t.Fatal("invalid sample", line)
			}
			if n > threshold && !on && at > 0.25 && at < span-0.25 {
				starts = append(starts, at)
			}
			on = n > threshold
		}
	}
	return starts
}

func checkPulses(t *testing.T, ffmpeg string, c *clip) (int, time.Duration, string) {
	t.Helper()
	if c == nil || c.duration < c.span {
		t.Fatal("incomplete sample")
	}
	path := filepath.Join(t.TempDir(), "sink.flv")
	if err := os.WriteFile(path, c.data.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	var sample string
	if useCard() {
		sample = checkRecordedCard(t, ffmpeg, path)
	}
	span := c.span.Seconds()
	flash := pulseTimes(t, ffmpeg, path, false, span)
	sound := pulseTimes(t, ffmpeg, path, true, span)
	var pairs int
	var worst time.Duration
	for _, at := range flash {
		if at < 0.5 || at > span-0.5 {
			continue
		}
		closest := math.Inf(1)
		for _, tone := range sound {
			closest = math.Min(closest, math.Abs(tone-at))
		}
		if closest > 0.125 {
			t.Fatalf("A/V skew %.3fs beyond 125ms: flashes %v, tones %v", closest, flash, sound)
		}
		pairs++
		worst = max(worst, time.Duration(math.Round(closest*1e6))*time.Microsecond)
	}
	if pairs < int(span)-2 || len(flash) > int(span)+1 || len(sound) > int(span)+1 {
		t.Fatalf("unexpected decoded flash/tone counts: %v, %v", flash, sound)
	}
	return pairs, worst, sample
}

func useCard() bool {
	mode := os.Getenv("MULTISTREAM_OBS_SYNC_CARD")
	return mode == "1" || mode == "ffmpeg"
}

// Exercise the end-user check independently from the historical FLV probe.
// Remux without re-encoding to retain each received timestamp.
func checkRecordedCard(t *testing.T, ffmpeg, path string) string {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	mp4file := filepath.Join(filepath.Dir(path), "sink.mp4")
	cmd := exec.CommandContext(ctx, ffmpeg, "-nostdin", "-v", "error", "-copyts", "-start_at_zero", "-i", path, "-c", "copy", mp4file)
	if data, err := cmd.CombinedOutput(); err != nil {
		t.Fatal("remux sample", err, string(data))
	}
	for _, cli := range []bool{false, true} {
		// Windows Server runners need not have the optional Media Foundation
		// components installed. Local opt-in runs still check both decoders.
		if !cli && os.Getenv("MULTISTREAM_OBS_SYNC_CARD") == "ffmpeg" {
			continue
		}
		r, err := synccheck.Analyze(ctx, mp4file, cli)
		t.Logf("recording check ffmpeg=%v pairs=%d median=%.1fms peak=%.1fms", cli, r.Pairs, r.MedianMS, r.PeakMS)
		if err != nil || !r.WithinBudget || r.Pairs < int(clipSpan()/time.Second)-2 {
			t.Fatalf("recording check: %+v %v", r, err)
		}
	}

	return mp4file
}

func checkThreeRecordings(t *testing.T, paths [4]string, trial livecheck.Report) {
	t.Helper()
	// The controller closed, but this test is still running. The report
	// must not claim a process exit, port checks or operator observations.
	trial.Exit = &livecheck.Exit{ControllerClosed: true}
	raw, err := json.Marshal(trial)
	if err != nil {
		t.Fatal(err)
	}
	paths[0] = "../../docs/media/sync.mp4"
	for _, cli := range []bool{false, true} {
		if !cli && os.Getenv("MULTISTREAM_OBS_SYNC_CARD") == "ffmpeg" {
			continue
		}
		r, err := synccheck.ComparePlayers(t.Context(), paths, cli)
		if err != nil {
			t.Fatal(err)
		}
		for index, sample := range r.Samples {
			if sample.Result == nil || index > 0 && sample.DifferenceMS == nil {
				t.Fatal("missing player sample", index, sample.Problem)
			}
			diff := 0.0
			if sample.DifferenceMS != nil {
				diff = *sample.DifferenceMS
			}
			t.Logf("player comparison ffmpeg=%v source=%s pairs=%d peak=%.1fms relative=%+.1fms", cli, sample.Source, sample.Pairs, sample.PeakMS, diff)
		}
		if !r.WithinBudget() {
			t.Fatal("combined player check outside reference range")
		}
		player, err := json.Marshal(r)
		if err != nil {
			t.Fatal(err)
		}
		v, err := livecheck.ReviewReports(bytes.NewReader(raw), bytes.NewReader(player))
		if err != nil || v.LocalExit || v.Checked != 0 || v.InRange != 4 || v.AVMS == 0 || v.CombinedMS != trial.AVChat.LongestMS {
			t.Fatal("review did not preserve actual local observations", err)
		}
		var page bytes.Buffer
		if err = v.WriteHTML(&page); err != nil || !strings.Contains(page.String(), "4 / 4 份录屏在参考范围内") || !strings.Contains(page.String(), "人工确认 0 / 17") {
			t.Fatal("review page does not match local observations", err)
		}
		t.Logf("offline review ffmpeg=%v measured=%d range=%d manual=%d/%d exit=%t longestAVChat=%dms", cli, v.Usable, v.InRange, v.Checked, v.Count, v.LocalExit, v.CombinedMS)
	}
}

package media

import (
	"bytes"
	"context"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

// MULTISTREAM_SOAK=4h go test -run TestSoak -timeout 4h2m ./internal/media
// A real-time FFmpeg publisher and a separate TCP connection for each receiver.
func TestSoak(t *testing.T) {
	setting := os.Getenv("MULTISTREAM_SOAK")
	if setting == "" {
		t.Skip("set MULTISTREAM_SOAK to run the three-output real-time workload")
	}
	duration, err := time.ParseDuration(setting)
	if err != nil || duration < 100*time.Second {
		t.Fatal("set MULTISTREAM_SOAK to at least 100s to cover throttle and recovery")
	}
	ffmpeg, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Fatal("FFmpeg is required for the opt-in soak")
	}
	ctx, cancel := context.WithTimeout(context.Background(), duration+45*time.Second)
	defer cancel()
	// Pre-encode a synthetic CBR sample so the encoder does not compete with the relay during measurement.
	sample := filepath.Join(t.TempDir(), "load.flv")
	encode := exec.CommandContext(ctx, ffmpeg, "-hide_banner", "-loglevel", "error", "-f", "lavfi", "-i", "testsrc2=size=1280x720:rate=30", "-f", "lavfi", "-i", "sine=frequency=440:sample_rate=48000", "-t", "6", "-c:v", "libx264", "-threads", "2", "-preset", "veryfast", "-pix_fmt", "yuv420p", "-b:v", "5750k", "-minrate", "5750k", "-maxrate", "5750k", "-bufsize", "11500k", "-x264-params", "nal-hrd=cbr:force-cfr=1:scenecut=0", "-g", "60", "-bf", "2", "-c:a", "aac", "-b:a", "128k", "-y", sample)
	if output, err := encode.CombinedOutput(); err != nil {
		t.Fatalf("sample: %v %s", err, output)
	}
	e := New()
	peers := map[string]*peer{}
	for _, tc := range []struct{ id, host string }{{"youtube", "a.rtmp.youtube.com"}, {"bilibili", "live-push.bilivideo.com"}, {"twitch", "ingest.global-contribute.live-video.net"}} {
		peers[tc.host] = newPeer(t, nil)
		if err := e.SetTarget(tc.id, "rtmp://"+tc.host+"/live", "test", true); err != nil {
			t.Fatal(err)
		}
	}
	slow := peers["live-push.bilivideo.com"]
	e.dial = func(ctx context.Context, n, a string) (net.Conn, error) {
		host, _, _ := net.SplitHostPort(a)
		var d net.Dialer
		return d.DialContext(ctx, n, peers[host].listener.Addr().String())
	}
	routinesBefore := runtime.NumGoroutine()
	base := startEngine(t, e)
	sender := exec.CommandContext(ctx, ffmpeg, "-v", "error", "-re", "-stream_loop", "-1", "-i", sample, "-c", "copy", "-f", "flv", base+"/test-key")
	var senderLog bytes.Buffer
	sender.Stderr = &senderLog
	if err := sender.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { cancel(); sender.Wait() }()
	start := time.Now()
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	var maxQueue int
	var heapMax uint64
	var bps uint64
	var samples uint64
	var previous [2]uint64
	var endState Status
	for now := range tick.C {
		elapsed := now.Sub(start)
		slow.paused.Store(elapsed >= 10*time.Second && elapsed < 70*time.Second)
		s := e.Status()
		if elapsed > 8*time.Second {
			if s.Input != "RECEIVING" {
				t.Fatalf("publisher interrupted after %s: %s", elapsed, s.Error)
			}
			for i, id := range []string{"youtube", "twitch"} {
				out := s.Targets[id]
				if out.State != "PUBLISHING" || out.Retries != 0 || out.BytesSent <= previous[i] {
					t.Fatalf("healthy output %s interrupted after %s: %+v", id, elapsed, out)
				}
				previous[i] = out.BytesSent
			}
			bps += s.InputBitrate
			samples++
		}
		e.mu.Lock()
		for _, tgt := range e.targets {
			if w := tgt.worker; w != nil && w.queue != nil {
				w.queue.mu.Lock()
				maxQueue = max(maxQueue, w.queue.bytes)
				w.queue.mu.Unlock()
			}
		}
		e.mu.Unlock()
		var mem runtime.MemStats
		runtime.ReadMemStats(&mem)
		heapMax = max(heapMax, mem.HeapAlloc)
		if elapsed >= duration {
			endState = s
			break
		}
	}
	if heapMax > 200<<20 {
		t.Fatalf("soak process Go heap exceeded 200 MiB: %.1f MiB", float64(heapMax)/(1<<20))
	}
	if maxQueue > 8<<20 {
		t.Fatalf("queue exceeded budget: %d bytes", maxQueue)
	}
	if slow.frames.Load() == 0 || endState.Targets["bilibili"].Retries == 0 || endState.Targets["bilibili"].State != "PUBLISHING" {
		t.Fatalf("slow output did not fail and recover: %+v", endState.Targets["bilibili"])
	}
	e.Stop()
	waitFor(t, func() bool { return runtime.NumGoroutine() <= routinesBefore+3 })
	var lines string
	for _, id := range []string{"youtube", "bilibili", "twitch"} {
		out := endState.Targets[id]
		lines += fmt.Sprintf(" %s=%d B/%d retries", id, out.BytesSent, out.Retries)
	}
	t.Logf("duration=%s throttle=60s source_avg=%.2f Mbps queue_sampled_max=%d B test_process_heap_sampled_max=%.1f MiB goroutines_before=%d after_stop=%d outputs%s",
		duration, float64(bps)/float64(samples)/1e6, maxQueue, float64(heapMax)/(1<<20), routinesBefore, runtime.NumGoroutine(), lines)
}

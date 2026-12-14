package media

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"sync"
	"testing"
	"time"
)

// Each cycle stops three workers while their reconnect timers are pending,
// then binds the exact same listener port again. All publications are local.
func TestRelayChurn(t *testing.T) {
	setting := os.Getenv("MULTISTREAM_CHURN")
	if setting == "" {
		t.Skip("set MULTISTREAM_CHURN to the number of restart cycles")
	}
	cycles, err := strconv.Atoi(setting)
	if err != nil || cycles < 1 || cycles > 500 {
		t.Fatal("MULTISTREAM_CHURN must be in 1..500")
	}
	e := New()
	defer e.Stop()
	e.dial = func(context.Context, string, string) (net.Conn, error) {
		return nil, errors.New("fixture ingest offline")
	}
	outputs := map[string]string{"youtube": "rtmp://a.rtmp.youtube.com/live2", "twitch": "rtmp://test.live-video.net/app", "bilibili": "rtmp://test.bilivideo.com/live"}
	for id, raw := range outputs {
		if err := e.SetTarget(id, raw, "fixture", true); err != nil {
			t.Fatal(err)
		}
	}
	port := unusedPort(t)
	base := "rtmp://127.0.0.1:" + strconv.Itoa(port) + "/live"
	before := runtime.NumGoroutine()
	var maxHeap uint64
	var totalRetries int
	for cycle := range cycles {
		if !t.Run(strconv.Itoa(cycle+1), func(t *testing.T) {
			if err := e.Start(port, "test-key"); err != nil {
				t.Fatal(err)
			}
			client, _, _, _ := startPublisher(t, base)
			waitFor(t, func() bool {
				stats := e.Status()
				for id := range outputs {
					out := stats.Targets[id]
					if out.Retries < 2 || out.State != "RETRY_WAIT" {
						return false
					}
				}
				return true
			})
			for _, out := range e.Status().Targets {
				totalRetries += out.Retries
			}
			e.Stop()
			client.Close()
			if e.Status().Input != "IDLE" {
				t.Fatal("listener still active")
			}
		}) {
			return
		}
		runtime.GC()
		var memory runtime.MemStats
		runtime.ReadMemStats(&memory)
		maxHeap = max(maxHeap, memory.HeapAlloc)
	}
	waitFor(t, func() bool { return runtime.NumGoroutine() <= before })
	if maxHeap > 200<<20 {
		t.Fatal("retained heap over budget")
	}
	t.Logf("cycles=%d retries=%d retained_heap_max_MiB=%.2f goroutines_before=%d after=%d", cycles, totalRetries, float64(maxHeap)/(1<<20), before, runtime.NumGoroutine())
}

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
	// Wait joins os/exec's context watcher and stderr copier. They weren't
	// present at baseline and must not be counted as retained relay workers.
	stopSender := sync.OnceFunc(func() {
		cancel()
		_ = sender.Wait()
	})
	defer stopSender()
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
	stopSender()
	waitFor(t, func() bool { return runtime.NumGoroutine() <= routinesBefore })
	var lines string
	for _, id := range []string{"youtube", "bilibili", "twitch"} {
		out := endState.Targets[id]
		lines += fmt.Sprintf(" %s=%d B/%d retries/p95<=%dms", id, out.BytesSent, out.Retries, out.LatencyP95Ms)
		if id != "bilibili" && out.LatencyP95Ms > 500 {
			t.Fatalf("healthy destination %s exceeded media latency budget: %dms", id, out.LatencyP95Ms)
		}
	}
	t.Logf("duration=%s throttle=60s source_avg=%.2f Mbps queue_sampled_max=%d B test_process_heap_sampled_max=%.1f MiB goroutines_before=%d after_stop=%d outputs%s",
		duration, float64(bps)/float64(samples)/1e6, maxQueue, float64(heapMax)/(1<<20), routinesBefore, runtime.NumGoroutine(), lines)
}

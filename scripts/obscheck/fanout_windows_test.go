//go:build windows && obscheck

package obscheck

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"fmt"
	"math/big"
	"net"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	rtmp "github.com/bluenviron/gortmplib"
	"github.com/bluenviron/gortmplib/pkg/message"

	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/app"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/config"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/media"
)

type fanout struct {
	withChats bool
	duration  time.Duration
	ffmpeg    string
	sinks     [3]*sink
}

type sink struct {
	id         string
	listener   net.Listener
	mu         sync.Mutex
	conn       net.Conn
	stopping   bool
	lastWindow bool
	sessions   []*segment
}

type segment struct {
	start, last                                  time.Time
	longestPause                                 time.Duration
	closedBy                                     string
	video, audio                                 int
	videoDTS, audioDTS, maxVideoGap, maxAudioGap time.Duration
	vc, ac                                       []byte
	fault                                        string
	first, end                                   *clip
	windows                                      []*clip
}

// This mode is opt-in because it also needs an FFmpeg development executable.
func prepareFanout(t *testing.T, controller *app.App, settings *config.Store, withChats bool) *fanout {
	t.Helper()
	spec := os.Getenv("MULTISTREAM_OBS_FANOUT")
	if spec == "" {
		return nil
	}
	d, err := time.ParseDuration(spec)
	ffmpeg := os.Getenv("MULTISTREAM_OBS_FFMPEG")
	if err != nil || d < time.Minute || d > 6*time.Hour || ffmpeg == "" {
		t.Fatal("fanout requires 1m to 6h and MULTISTREAM_OBS_FFMPEG")
	}
	f := &fanout{duration: d, ffmpeg: ffmpeg, withChats: withChats}
	// Simulate the approved host suffixes without performing name resolution.
	hosts := []string{"fixture.rtmps.youtube.com", "fixture.bilivideo.com", "fixture.live-video.net"}
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	template := &x509.Certificate{SerialNumber: big.NewInt(1), NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(d + time.Hour), DNSNames: hosts, KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}}
	der, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	cert, err := x509.ParseCertificate(der)
	if err != nil {
		t.Fatal(err)
	}
	roots := x509.NewCertPool()
	roots.AddCert(cert)
	tlsCfg := &tls.Config{Certificates: []tls.Certificate{{Certificate: [][]byte{der}, PrivateKey: key}}, MinVersion: tls.VersionTLS12}
	ports := map[string]uint16{}
	edits := map[string]string{}
	cfg := settings.Settings()
	for n, id := range []string{"youtube", "bilibili", "twitch"} {
		l, err := net.Listen("tcp4", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		ports[hosts[n]] = uint16(l.Addr().(*net.TCPAddr).Port)
		scheme := "rtmp"
		if n != 1 {
			l = tls.NewListener(l, tlsCfg)
			scheme = "rtmps"
		}
		s := &sink{id: id, listener: l}
		f.sinks[n] = s
		done := make(chan struct{})
		go func() { defer close(done); s.accept() }()
		t.Cleanup(func() {
			s.mu.Lock()
			s.stopping = true
			l.Close()
			if s.conn != nil {
				s.conn.Close()
			}
			s.mu.Unlock()
			<-done
		})
		if withChats && id != "bilibili" {
			// The real setup code must fetch these two keys from the mock platforms.
			continue
		}
		edits[id+"/ingestURL"] = scheme + "://" + hosts[n] + []string{"/live2", "/live-bvc", "/app"}[n]
		edits[id+"/streamKey"] = "local-fixture-" + id
		for i := range cfg.Targets {
			if cfg.Targets[i].ID == id {
				cfg.Targets[i].Enabled = true
			}
		}
	}
	controller.RouteFixture(ports, roots)
	if err := settings.Update(&cfg, edits, true); err != nil {
		t.Fatal(err)
	}
	return f
}

func (s *sink) accept() {
	for {
		conn, err := s.listener.Accept()
		if err != nil {
			return
		}
		s.mu.Lock()
		if s.stopping {
			s.mu.Unlock()
			conn.Close()
			return
		}
		s.conn = conn
		s.mu.Unlock()
		s.receive(conn)
		conn.Close()
		s.mu.Lock()
		s.conn = nil
		s.mu.Unlock()
	}
}

func (s *sink) receive(c net.Conn) {
	c.SetDeadline(time.Now().Add(15 * time.Second))
	sc := &rtmp.ServerConn{RW: c}
	if sc.Initialize() != nil || sc.AcceptConn() != nil || sc.AcceptAction() != nil {
		return
	}
	if !sc.Publish || !strings.HasSuffix(sc.URL.Path, "/local-fixture-"+s.id) {
		return
	}
	c.SetDeadline(time.Time{})
	part := &segment{start: time.Now()}
	s.mu.Lock()
	s.sessions = append(s.sessions, part)
	s.mu.Unlock()
	for {
		msg, err := sc.Read()
		if err != nil {
			s.mu.Lock()
			part.closedBy = fmt.Sprintf("%T", err)
			s.mu.Unlock()
			return
		}
		s.mu.Lock()
		part.observe(msg, s.lastWindow)
		s.mu.Unlock()
	}
}

func (s *segment) observe(m message.Message, final bool) {
	if s.fault != "" {
		return
	}
	switch v := m.(type) {
	case *message.Video:
		if v.Codec != message.CodecH264 {
			s.fault = "expected H.264"
			return
		}
		if v.PacketType == message.VideoPacketTypeConfig {
			s.vc = avcBytes(v)
			return
		}
		if v.PacketType != message.VideoPacketTypeAU {
			return
		}
		if len(s.vc) == 0 || len(s.ac) == 0 || len(v.AU) == 0 {
			s.fault = "missing stream headers"
			return
		}
		idr := v.FrameType == message.VideoFrameTypeKeyFrame
		if s.video == 0 {
			if !idr || v.DTS != 0 {
				s.fault = "reconnect must begin with a keyframe at zero"
				return
			}
			s.first = newClip(v.DTS, s.vc, s.ac)
		} else if v.DTS <= s.videoDTS {
			s.fault = "video decode timestamp did not advance"
			return
		}
		// Periodic independent samples are keyed to the sink timeline.
		// A reconnect already starts a fresh segment with its own sample.
		if !final && idr && v.DTS >= time.Duration(1+len(s.windows))*30*time.Minute {
			s.windows = append(s.windows, newClip(v.DTS, s.vc, s.ac))
		}
		if final && idr && s.end == nil {
			s.end = newClip(v.DTS, s.vc, s.ac)
		}
		s.maxVideoGap = max(s.maxVideoGap, v.DTS-s.videoDTS)
		s.videoDTS = v.DTS
		s.video++
	case *message.Audio:
		if v.Codec != message.CodecMPEG4Audio {
			s.fault = "expected MPEG-4 audio"
			return
		}
		if v.AACType == message.AudioAACTypeConfig {
			if v.AACConfig == nil || v.AACConfig.Type != 2 {
				s.fault = "expected AAC-LC"
				return
			}
			s.ac, _ = v.AACConfig.Marshal()
			return
		}
		if s.video == 0 || len(v.AU) == 0 || s.audio > 0 && v.DTS <= s.audioDTS {
			s.fault = "missing or out of order AAC"
			return
		}
		if s.audio > 0 {
			s.maxAudioGap = max(s.maxAudioGap, v.DTS-s.audioDTS)
		}
		s.audioDTS = v.DTS
		s.audio++
	default:
		return
	}
	now := time.Now()
	if !s.last.IsZero() {
		s.longestPause = max(s.longestPause, now.Sub(s.last))
	}
	s.last = now
	s.first.append(m)
	if n := len(s.windows); n > 0 {
		s.windows[n-1].append(m)
	}
	s.end.append(m)
}

func (s *sink) snapshot() (int, segment) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.sessions) == 0 {
		return 0, segment{}
	}
	return len(s.sessions), *s.sessions[len(s.sessions)-1]
}

func (f *fanout) monitor(t *testing.T, ctx context.Context, controller *app.App) {
	t.Helper()
	if f == nil {
		return
	}
	start := time.Now()
	launched := start
	started := false
	var interrupted time.Time
	resumed := false
	// Arm early enough to get a full sample after the next keyframe.
	lastWindowAt := f.duration - clipSpan() - 12*time.Second
	nextLog := time.Duration(0)
	var worstTick time.Duration
	defer func() {
		t.Logf("slowest monitor poll delay %v", worstTick.Round(time.Millisecond))
		if !t.Failed() {
			return
		}
		status := controller.Status()["outputs"].(map[string]media.TargetStatus)
		for _, s := range f.sinks {
			v := status[s.id]
			t.Logf("%s: state=%s retries=%d queue_resets=%d queued_bytes=%d p95=%dms sent=%d", s.id, v.State, v.Retries, v.QueueResets, v.QueueBytes, v.LatencyP95Ms, v.BytesSent)
			s.mu.Lock()
			for i, p := range s.sessions {
				t.Logf("%s part %d start=%s duration=%s read_pause=%s A/V_DTS_gap=%s/%s close=%s", s.id, i+1, p.start.Sub(start).Round(time.Millisecond), p.last.Sub(p.start).Round(time.Millisecond), p.longestPause.Round(time.Millisecond), p.maxAudioGap, p.maxVideoGap, p.closedBy)
			}
			s.mu.Unlock()
		}
	}()
	tick := time.NewTicker(250 * time.Millisecond)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			t.Fatal("fanout timeout")
		case now := <-tick.C:
			worstTick = max(worstTick, time.Since(now))
			elapsed := now.Sub(start)
			ready := true
			for i, s := range f.sinks {
				count, part := s.snapshot()
				if part.fault != "" {
					t.Fatal(s.id, part.fault)
				}
				if count > 1 && (i != 1 || count > 2 || interrupted.IsZero()) {
					t.Fatal("unexpected reconnect", s.id, count)
				}
				if count == 0 || part.video == 0 || part.audio == 0 || now.Sub(part.last) > 2*time.Second {
					ready = false
					if now.Sub(launched) > 18*time.Second && (i != 1 || interrupted.IsZero() || now.Sub(interrupted) > 18*time.Second) {
						t.Fatalf("%s stopped: %#v", s.id, part.fault)
					}
				}
				if i == 1 && count == 2 && part.video > 0 && part.audio > 0 && !resumed {
					resumed = true
					t.Logf("RTMP two-track reconnect in %s", part.last.Sub(interrupted).Round(time.Millisecond))
				}
				if started && elapsed > lastWindowAt {
					s.mu.Lock()
					s.lastWindow = true
					s.mu.Unlock()
				}
			}
			if !started {
				if !ready {
					continue
				}
				// Don't spend any of the requested delivery window on OBS
				// encoder startup, RTMP handshakes or the first keyframe.
				t.Logf("all sinks have audio and video after %v, starting %v measurement", elapsed.Round(time.Millisecond), f.duration)
				started, start, elapsed = true, now, 0
			}
			if elapsed >= nextLog && ready {
				t.Logf("all three output tracks active at %s", elapsed.Round(time.Second))
				status := controller.Status()["outputs"].(map[string]media.TargetStatus)
				for _, s := range f.sinks {
					count, part := s.snapshot()
					v := status[s.id]
					t.Logf("%s session=%d video_dts=%s audio_dts=%s max_read_pause=%v queue_resets=%d p95=%dms", s.id, count, part.videoDTS, part.audioDTS, part.longestPause.Round(time.Millisecond), v.QueueResets, v.LatencyP95Ms)
				}
				nextLog += 5 * time.Minute
			}
			if ready && interrupted.IsZero() && elapsed >= f.duration/3 {
				s := f.sinks[1]
				s.mu.Lock()
				if s.conn != nil {
					interrupted = time.Now()
					s.conn.Close()
				}
				s.mu.Unlock()
			}
			if elapsed >= f.duration {
				if !ready || !resumed {
					t.Fatal("all three outputs must recover")
				}
				outputs := controller.Status()["outputs"].(map[string]media.TargetStatus)
				record := controller.Check.Snapshot()
				t.Logf("local three-output samples=%d total=%dms longest=%dms gaps=%d", record.Samples, record.Media.TotalMS, record.Media.LongestMS, record.Gaps)
				t.Logf("simultaneous audio/video total=%dms longest=%dms with_chat=%dms", record.AV.TotalMS, record.AV.LongestMS, record.AVChat.TotalMS)
				// Leave time for the single intentional reconnect and status
				// sampling. A long run must remain healthy beyond its midpoint.
				minimum := (f.duration - 30*time.Second).Milliseconds()
				if record.AV.TotalMS < minimum || record.AV.TotalMS > record.Media.TotalMS {
					t.Fatal("local media was not timed")
				}
				if f.withChats {
					if record.AVChat.TotalMS < minimum || record.AVChat.TotalMS > record.AV.TotalMS || record.AVChat.TotalMS > record.Combined.TotalMS {
						t.Fatal("simultaneous audio/video and chat count missing or inconsistent")
					}
					if record.Combined.TotalMS < minimum || record.Combined.TotalMS > record.Media.TotalMS || record.Combined.TotalMS > record.Chat.TotalMS || record.Project.Starts != 1 || record.Project.Heartbeats < 1 {
						t.Fatal("combined media/chat samples or project heartbeat missing")
					}
				} else if record.AVChat.TotalMS != 0 || record.Chat.TotalMS != 0 || record.Combined.TotalMS != 0 || record.Project.Starts != 0 {
					t.Fatal("local media alone was counted as account acceptance")
				}
				for n, s := range f.sinks {
					v := outputs[s.id]
					channel := record.Channels[s.id]
					t.Logf("%s frames=%d audio_packets=%d isolated_auto=%d restored_after_edit=%d", s.id, channel.VideoFrames, channel.AudioPackets, channel.Recovery.Automatic, channel.Recovery.Reconfigured)
					if channel.VideoFrames == 0 || channel.AudioPackets == 0 || (channel.Recovery.Automatic > 0) != (n == 1) || channel.Recovery.Reconfigured != 0 {
						t.Fatalf("%s: simultaneous tracks or isolated recovery not confirmed: %+v", s.id, channel)
					}
					if channel.WrittenBytes == 0 || (channel.OfficialEvents != 0) != f.withChats || channel.Reconnects != v.Retries || n == 1 && channel.Resumptions < 1 {
						t.Fatalf("%s: local observations do not match the forced reconnection: %+v", s.id, channel)
					}
					if v.State != "PUBLISHING" || v.QueueResets != 0 || v.Bitrate == 0 || v.LatencyP95Ms > 500 || (n != 1 && v.Retries != 0) {
						t.Fatalf("%s output: %+v", s.id, v)
					}
					t.Logf("%s publish P95=%dms retries=%d bytes=%d", s.id, v.LatencyP95Ms, v.Retries, v.BytesSent)
				}
				return
			}
		}
	}
}

// Use the second OBS session so the interruption and timing checks in
// the first session remain independent of the manual control path.
func (f *fanout) checkManualRecovery(t *testing.T, ctx context.Context, a *app.App) {
	t.Helper()
	if f == nil {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	tick := time.NewTicker(100 * time.Millisecond)
	defer tick.Stop()
	wait := func(stage string, ready func() bool) {
		t.Helper()
		for !ready() {
			select {
			case <-ctx.Done():
				t.Fatalf("manual recovery timed out during %s", stage)
			case <-tick.C:
			}
		}
	}
	const target = "twitch"
	wait("stable second stream", func() bool {
		if a.Check.Snapshot().AV.CurrentMS < 2000 {
			return false
		}
		for i, s := range f.sinks {
			want := 2
			if i == 1 {
				want++
			}
			count, seg := s.snapshot()
			if count != want || seg.video < 30 || seg.audio < 40 {
				return false
			}
		}
		return true
	})
	var before [3]segment
	var counts [3]int
	for i, s := range f.sinks {
		counts[i], before[i] = s.snapshot()
	}
	prior := a.Check.Snapshot()
	saved := prior.Channels[target].Recovery
	if err := a.Target(target, false); err != nil {
		t.Fatal(err)
	}
	wait("disabled single output", func() bool {
		r := a.Check.Snapshot()
		c := r.Channels[target]
		return r.Samples >= prior.Samples+2 && !c.Media.Active && !c.AV.Active
	})
	if err := a.Target(target, true); err != nil {
		t.Fatal(err)
	}
	wait("restored single output", func() bool {
		r := a.Check.Snapshot()
		return r.AV.CurrentMS >= 1000 && r.Channels[target].Recovery.Reconfigured > saved.Reconfigured
	})
	after := a.Check.Snapshot()
	for i, s := range f.sinks {
		count, seg := s.snapshot()
		prev, next := prior.Channels[s.id], after.Channels[s.id]
		if prev.Reconnects != next.Reconnects || prev.QueueResets != next.QueueResets || seg.fault != "" {
			t.Fatalf("%s: retries, resets or decode error after manual operation", s.id)
		}
		if s.id == target {
			if count != counts[i]+1 || seg.video == 0 || seg.audio == 0 || next.Recovery.Automatic != saved.Automatic || next.Recovery.Reconfigured != saved.Reconfigured+1 {
				t.Fatal("manual restart misclassified", next.Recovery, count)
			}
		} else if count != counts[i] || seg.video <= before[i].video || seg.audio <= before[i].audio || seg.maxVideoGap > 250*time.Millisecond || seg.maxAudioGap > 250*time.Millisecond || prev.Recovery != next.Recovery {
			t.Fatalf("%s: peer feed interrupted by manual restart", s.id)
		}
	}
	t.Logf("manual restart confirmed for %s, both peers continuous, observed window %dms", target, after.Channels[target].Recovery.LastWindowMS)
}

func (f *fanout) verify(t *testing.T) (recordings [4]string) {
	t.Helper()
	if f == nil {
		return recordings
	}
	for i, s := range f.sinks {
		deadline := time.Now().Add(5 * time.Second)
		s.mu.Lock()
		for s.conn != nil {
			s.mu.Unlock()
			if time.Now().After(deadline) {
				t.Fatal("sink still running after input stopped")
			}
			time.Sleep(10 * time.Millisecond)
			s.mu.Lock()
		}
		parts := append([]*segment(nil), s.sessions...)
		s.mu.Unlock()
		expected := 1
		if i == 1 {
			expected++
		}
		if len(parts) != expected {
			t.Fatal("wrong number of connections", s.id, len(parts))
		}
		var clips []*clip
		frames, samples := 0, 0
		var videoGap, audioGap time.Duration
		for _, part := range parts {
			if part.fault != "" || part.video < 150 || part.audio < 200 || part.maxVideoGap > 250*time.Millisecond || part.maxAudioGap > 250*time.Millisecond {
				t.Fatal(s.id, "discontinuity", part.fault, part.video, part.audio, part.maxVideoGap, part.maxAudioGap)
			}
			frames += part.video
			samples += part.audio
			videoGap = max(videoGap, part.maxVideoGap)
			audioGap = max(audioGap, part.maxAudioGap)
			clips = append(clips, part.first)
			for _, c := range part.windows {
				if c.duration >= c.span {
					clips = append(clips, c)
				}
			}
		}
		if i != 1 && (float64(frames) < f.duration.Seconds()*27 || float64(samples) < f.duration.Seconds()*39) {
			t.Fatal(s.id, "incomplete stream", frames, samples)
		}
		clips = append(clips, parts[len(parts)-1].end)
		var worst time.Duration
		pairs := 0
		for nclip, c := range clips {
			n, skew, path := checkPulses(t, f.ffmpeg, c)
			// Separate time windows of the three real sinks. Simultaneous
			// segments can be byte-identical because we reuse the input.
			if i == 0 && nclip == 0 || i == 1 && c == parts[1].first || i == 2 && nclip == len(clips)-1 {
				recordings[1+i] = path
			}
			t.Logf("%s clip at %s: %d pulse pairs, peak offset %s", s.id, c.origin, n, skew)
			pairs += n
			worst = max(worst, skew)
		}
		t.Logf("%s sessions=%d video=%d audio=%d max packet gaps %s/%s, %d decoded flash/tone pairs worst offset %s", s.id, len(parts), frames, samples, videoGap, audioGap, pairs, worst)
	}

	return recordings
}

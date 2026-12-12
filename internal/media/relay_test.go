package media

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"errors"
	"math/big"
	"net"
	"net/url"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	rtmp "github.com/bluenviron/gortmplib"
	"github.com/bluenviron/gortmplib/pkg/codecs"
	"github.com/bluenviron/gortmplib/pkg/message"
	"github.com/bluenviron/mediacommon/v2/pkg/codecs/h264"
	"github.com/bluenviron/mediacommon/v2/pkg/codecs/mpeg4audio"
)

func TestEndpoints(t *testing.T) {
	for _, tc := range []struct{ id, base, key, app, stream string }{
		{"youtube", "rtmps://a.rtmps.youtube.com/live2", "abcd", "/live2", "abcd"},
		{"bilibili", "rtmp://live-push.bilivideo.com/live-bvc/?server=x%2By", "live_123?k=b%2Bz&b=2", "/live-bvc?server=x%2By", "live_123?k=b%2Bz&b=2"},
		{"twitch", "rtmps://ingest.global-contribute.live-video.net/app/live_abc?bandwidthtest=true", "", "/app", "live_abc?bandwidthtest=true"},
	} {
		u, err := targetURL(tc.id, tc.base, tc.key)
		if err != nil || u.RequestURI() != tc.app || u.Fragment != tc.stream {
			t.Errorf("provider %s split failed", tc.id)
		}
	}
	for _, base := range []string{"http://remote.example/app", "rtmp://127.0.0.1/live", "rtmp://[::ffff:127.0.0.1]/app", "rtmp://10.0.0.1/app", "rtmp://user:password@host/app", "rtmp://localhost/app", "rtmp://target.example:99999/app", "rtmp://provider/app#embedded"} {
		if ValidateTarget("generic", base, "sensitive") == nil {
			t.Errorf("accepted %q", base)
		}
	}
	if ValidateTarget("youtube", "rtmp://a.rtmp.youtube.com.example.org/live2", "secret") == nil {
		t.Fatal("lookalike host accepted")
	}
}

func TestQueueAndClock(t *testing.T) {
	q := newQueue()
	if !q.offer(packet{size: 1}) {
		t.Fatal("unexpected overflow")
	}
	if _, ok := q.take(); ok {
		t.Fatal("queued audio before first keyframe")
	}
	q.offer(packet{key: true, size: 8 << 20})
	if q.offer(packet{size: 1}) {
		t.Fatal("byte cap exceeded")
	}
	q.take()
	q.offer(packet{dts: time.Second, size: 1})
	if q.offer(packet{dts: 4 * time.Second, size: 1}) {
		t.Fatal("duration cap exceeded")
	}
	var clock timeline
	ts := func(raw int64, video bool) (int64, bool) {
		d, r := clock.unwrap(time.Duration(raw)*time.Millisecond, video)
		return int64(d / time.Millisecond), r
	}
	const wrap int64 = 1 << 32
	ts(wrap-30, true)
	if n, reset := ts(5, true); n != wrap+5 || reset {
		t.Fatalf("wrap: %d %v", n, reset)
	}
	if n, reset := ts(wrap-5, false); n != wrap-5 || reset {
		t.Fatalf("interleaved audio: %d %v", n, reset)
	}
	if _, reset := ts(3, true); !reset {
		t.Fatal("backward video timestamp did not request fresh output")
	}
}

type peer struct {
	paused   atomic.Bool
	frames   atomic.Uint64
	listener net.Listener
	got      chan message.Message
	accepted chan *url.URL
	mu       sync.Mutex
	conns    map[net.Conn]bool
	wg       sync.WaitGroup
}

func newPeer(t *testing.T, cert *tls.Certificate) *peer {
	t.Helper()
	l, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	if cert != nil {
		l = tls.NewListener(l, &tls.Config{Certificates: []tls.Certificate{*cert}})
	}
	p := &peer{listener: l, got: make(chan message.Message, 256), accepted: make(chan *url.URL, 16), conns: make(map[net.Conn]bool)}
	p.wg.Go(func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			p.mu.Lock()
			p.conns[c] = true
			p.mu.Unlock()
			p.wg.Go(func() {
				defer func() { c.Close(); p.mu.Lock(); delete(p.conns, c); p.mu.Unlock() }()
				c.SetDeadline(time.Now().Add(12 * time.Second))
				sc := &rtmp.ServerConn{RW: c}
				if sc.Initialize() != nil || sc.AcceptConn() != nil || sc.AcceptAction() != nil {
					return
				}
				select {
				case p.accepted <- sc.URL:
				default:
				}
				c.SetDeadline(time.Time{})
				for {
					for p.paused.Load() {
						time.Sleep(50 * time.Millisecond)
					}
					m, err := sc.Read()
					if err != nil {
						return
					}
					if v, ok := m.(*message.Video); ok && v.PacketType == message.VideoPacketTypeAU {
						p.frames.Add(1)
					}
					select {
					case p.got <- m:
					default:
					}
				}
			})
		}
	})
	t.Cleanup(func() { p.paused.Store(false); l.Close(); p.drop(); p.wg.Wait() })
	return p
}

func (p *peer) drop() {
	p.mu.Lock()
	defer p.mu.Unlock()
	for c := range p.conns {
		c.Close()
	}
}

func testCert(t *testing.T, host string) (tls.Certificate, *x509.CertPool) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	c := &x509.Certificate{SerialNumber: big.NewInt(1), NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour), DNSNames: []string{host}, KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}}
	der, err := x509.CreateCertificate(rand.Reader, c, c, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	cert, err := x509.ParseCertificate(der)
	if err != nil {
		t.Fatal(err)
	}
	roots := x509.NewCertPool()
	roots.AddCert(cert)
	return tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key}, roots
}

func unusedPort(t *testing.T) int {
	t.Helper()
	l, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	return l.Addr().(*net.TCPAddr).Port
}

func startEngine(t *testing.T, e *Engine) string {
	t.Helper()
	port := unusedPort(t)
	if err := e.Start(port, "test-key"); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(e.Stop)
	return "rtmp://127.0.0.1:" + strconv.Itoa(port) + "/live"
}

func publisher(base, key string) (*rtmp.Client, error) {
	u, err := url.Parse(base)
	if err != nil {
		return nil, err
	}
	u.Fragment = key
	c := &rtmp.Client{URL: u, Publish: true}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if err = c.Initialize(ctx); err != nil {
		return nil, err
	}
	return c, nil
}

func waitFor(t *testing.T, f func() bool) {
	t.Helper()
	end := time.Now().Add(6 * time.Second)
	for !f() {
		if time.Now().After(end) {
			t.Fatal("timed out waiting for state")
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func waitQueue(t *testing.T, e *Engine, id string) {
	t.Helper()
	waitFor(t, func() bool {
		e.mu.Lock()
		defer e.mu.Unlock()
		w := e.targets[id].worker
		return w != nil && w.queue != nil
	})
}

func popMedia[T message.Message](t *testing.T, p *peer, match func(T) bool) T {
	t.Helper()
	end := time.After(5 * time.Second)
	for {
		select {
		case msg := <-p.got:
			if m, ok := msg.(T); ok && match(m) {
				return m
			}
		case <-end:
			t.Fatal("timed out waiting for RTMP packet")
		}
	}
}

func tracks() (*rtmp.Track, *rtmp.Track) {
	// Parameter sets from the generated 96x64 test pattern in testdata.
	sps, _ := hex.DecodeString("6764000aacd94626c044000003000400000300503c489658")
	pps, _ := hex.DecodeString("68ebe3cb22c0")
	return &rtmp.Track{Codec: &codecs.H264{SPS: sps, PPS: pps}}, &rtmp.Track{Codec: &codecs.MPEG4Audio{Config: &mpeg4audio.AudioSpecificConfig{Type: 2, SampleRate: 44100, ChannelConfig: 1}}}
}

func startPublisher(t *testing.T, base string) (*rtmp.Client, *rtmp.Writer, *rtmp.Track, *rtmp.Track) {
	t.Helper()
	c, err := publisher(base, "test-key")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(c.Close)
	v, a := tracks()
	w := &rtmp.Writer{Conn: c, Tracks: []*rtmp.Track{v, a}}
	if err = w.Initialize(); err != nil {
		t.Fatal(err)
	}
	return c, w, v, a
}

func TestRelayLifecycle(t *testing.T) {
	const yt = "a.rtmps.youtube.com"
	cert, roots := testCert(t, yt)
	y, b, tw := newPeer(t, &cert), newPeer(t, nil), newPeer(t, nil)
	e := New()
	e.tlsConfig = &tls.Config{RootCAs: roots}
	peers := map[string]*peer{yt: y, "live-push.bilivideo.com": b, "ingest.global-contribute.live-video.net": tw}
	e.dial = func(ctx context.Context, network, address string) (net.Conn, error) {
		host, _, _ := net.SplitHostPort(address)
		var d net.Dialer
		return d.DialContext(ctx, network, peers[host].listener.Addr().String())
	}
	yURL, bURL, twURL := "rtmps://"+yt+"/live2", "rtmp://live-push.bilivideo.com/live-bvc", "rtmp://ingest.global-contribute.live-video.net/app"
	for id, u := range map[string]string{"youtube": yURL, "bilibili": bURL, "twitch": twURL} {
		if err := e.SetTarget(id, u, "test-publish?k=s%2B1", true); err != nil {
			t.Fatal(err)
		}
	}
	base := startEngine(t, e)
	if c, err := publisher(base, "incorrect"); err == nil {
		c.Close()
		t.Fatal("invalid key accepted")
	}
	c, w, v, a := startPublisher(t, base)
	for _, id := range []string{"youtube", "bilibili", "twitch"} {
		waitQueue(t, e, id)
	}
	if c, err := publisher(base, "test-key"); err == nil {
		c.Close()
		t.Fatal("second publisher accepted")
	}
	frame := func(n int, key bool) {
		t.Helper()
		id := byte(0x41)
		if key {
			id = 0x65
		}
		dts := time.Duration(n) * time.Millisecond
		if err := w.WriteH264(v, dts-2*time.Millisecond, dts, [][]byte{{id, 0x88, byte(n)}}); err != nil {
			t.Fatal(err)
		}
		if err := w.WriteMPEG4Audio(a, dts+time.Millisecond, []byte{1, 2, byte(n)}); err != nil {
			t.Fatal(err)
		}
	}
	frame(10, false)
	frame(20, true)
	for _, p := range []*peer{y, b, tw} {
		if u := <-p.accepted; u.RawQuery != "k=s%2B1" || !strings.HasSuffix(u.Path, "/test-publish") {
			t.Fatal("publish name or signed query changed")
		}
		got := popMedia(t, p, func(m *message.Video) bool { return m.PacketType == message.VideoPacketTypeAU })
		if got.FrameType != message.VideoFrameTypeKeyFrame || got.DTS != 0 || got.PTSDelta != -2*time.Millisecond || !bytes.Equal(got.AU, []byte{0, 0, 0, 3, 0x65, 0x88, 20}) {
			t.Fatal("keyframe or composition offset changed")
		}
		aud := popMedia(t, p, func(m *message.Audio) bool { return m.AACType == message.AudioAACTypeAU })
		if aud.DTS != time.Millisecond || !bytes.Equal(aud.AU, []byte{1, 2, 20}) {
			t.Fatal("audio timing or payload changed")
		}
	}
	b.drop()
	waitFor(t, func() bool { return e.Status().Targets["bilibili"].State == "RETRY_WAIT" })
	frame(30, false)
	popMedia(t, y, func(m *message.Video) bool { return m.DTS == 10*time.Millisecond })
	popMedia(t, tw, func(m *message.Video) bool { return m.DTS == 10*time.Millisecond })
	waitQueue(t, e, "bilibili")
	frame(40, false)
	frame(50, true)
	restart := popMedia(t, b, func(m *message.Video) bool { return m.PacketType == message.VideoPacketTypeAU })
	if restart.DTS != 0 || restart.AU[4] != 0x65 {
		t.Fatal("retry did not start from IDR")
	}
	if err := e.SetTarget("twitch", "", "", false); err != nil {
		t.Fatal(err)
	}
	if e.Status().Targets["twitch"].State != "DISABLED" {
		t.Fatal("twitch stop failed")
	}
	if err := e.SetTarget("twitch", twURL, "new-key", true); err != nil {
		t.Fatal(err)
	}
	waitQueue(t, e, "twitch")
	frame(60, true)
	if s := e.Status().Targets["youtube"]; s.BytesSent == 0 || s.VideoFrames == 0 || s.AudioPackets == 0 {
		t.Fatal("missing output metrics")
	}
	c.Close()
	waitFor(t, func() bool {
		s := e.Status()
		return s.Input == "WAITING_FOR_INPUT" && s.Targets["youtube"].State == "WAITING_FOR_INPUT"
	})
	startPublisher(t, base)
	for _, id := range []string{"youtube", "bilibili", "twitch"} {
		waitQueue(t, e, id)
	}
	e.Stop()
	if e.Status().Input != "IDLE" {
		t.Fatal("engine did not stop")
	}
}

func TestTLSFailures(t *testing.T) {
	cert, roots := testCert(t, "a.rtmps.youtube.com")
	for _, tc := range []struct {
		name, host string
		roots      *x509.CertPool
	}{{"untrusted", "a.rtmps.youtube.com", x509.NewCertPool()}, {"mismatch", "b.rtmps.youtube.com", roots}} {
		t.Run(tc.name, func(t *testing.T) {
			peer := newPeer(t, &cert)
			e := New()
			e.tlsConfig = &tls.Config{RootCAs: tc.roots}
			e.dial = func(ctx context.Context, n, _ string) (net.Conn, error) {
				var d net.Dialer
				return d.DialContext(ctx, n, peer.listener.Addr().String())
			}
			if err := e.SetTarget("youtube", "rtmps://"+tc.host+"/live2", "private", true); err != nil {
				t.Fatal(err)
			}
			startPublisher(t, startEngine(t, e))
			waitFor(t, func() bool { return e.Status().Targets["youtube"].State == "ACTION_REQUIRED" })
			if strings.Contains(e.Status().Targets["youtube"].Error, "private") {
				t.Fatal("key leaked")
			}
		})
	}
}

func TestRejectUnsupportedTrack(t *testing.T) {
	e := New()
	base := startEngine(t, e)
	c, err := publisher(base, "test-key")
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	err = c.Write(&message.Audio{ChunkStreamID: 4, MessageStreamID: 0x1000000, Codec: message.CodecMPEG1Audio, AU: []byte{0xff, 0xfb}})
	if err != nil {
		t.Fatal(err)
	}
	waitFor(t, func() bool { return e.Status().Error == errFormat.Error() })
}

func TestIndependentEncoder(t *testing.T) {
	ffmpeg, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Skip("FFmpeg development tool unavailable")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	p := newPeer(t, nil)
	e := New()
	e.dial = func(ctx context.Context, n, _ string) (net.Conn, error) {
		var d net.Dialer
		return d.DialContext(ctx, n, p.listener.Addr().String())
	}
	base := startEngine(t, e)
	if err := e.SetTarget("generic", "rtmp://encoder.example/out", "check", true); err != nil {
		t.Fatal(err)
	}
	send := exec.CommandContext(ctx, ffmpeg, "-hide_banner", "-loglevel", "error", "-re", "-stream_loop", "1", "-i", "testdata/avc-aac.flv", "-c", "copy", "-f", "flv", base+"/test-key")
	if output, err := send.CombinedOutput(); err != nil {
		t.Fatalf("encoder: %v %s", err, output)
	}
	waitFor(t, func() bool { return e.Status().Input == "WAITING_FOR_INPUT" })
	var picture, sound bytes.Buffer
	var decoder decoder
	frames, audioFrames := 0, 0
	for len(p.got) > 0 {
		packet, _, err := decoder.decode(<-p.got)
		if err != nil {
			t.Fatal(err)
		}
		if packet == nil {
			continue
		}
		if packet.video != nil {
			nalus := packet.video
			if packet.key {
				nalus = append([][]byte{decoder.format.video.SPS, decoder.format.video.PPS}, nalus...)
			}
			data, err := h264.AnnexB(nalus).Marshal()
			if err != nil {
				t.Fatal(err)
			}
			picture.Write(data)
			frames++
		} else {
			ac := decoder.format.audio
			data, err := (mpeg4audio.ADTSPackets{&mpeg4audio.ADTSPacket{Type: ac.Type, SampleRate: ac.SampleRate, ChannelConfig: ac.ChannelConfig, AU: packet.audio}}).Marshal()
			if err != nil {
				t.Fatal(err)
			}
			sound.Write(data)
			audioFrames++
		}
	}
	if frames < 5 || audioFrames < 15 {
		t.Fatalf("insufficient captured video/audio frames: %d/%d", frames, audioFrames)
	}
	for name, elementary := range map[string]*bytes.Buffer{"h264": &picture, "aac": &sound} {
		file, err := os.CreateTemp(t.TempDir(), "capture-*."+name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = file.Write(elementary.Bytes()); err != nil {
			file.Close()
			t.Fatal(err)
		}
		file.Close()
		decode := exec.CommandContext(ctx, ffmpeg, "-v", "error", "-xerror", "-i", file.Name(), "-f", "null", "-")
		if msg, err := decode.CombinedOutput(); err != nil {
			t.Fatalf("%s capture decode: %v %s", name, err, msg)
		}
	}
}

func TestDenialClassification(t *testing.T) {
	if action, msg := describeFailure(errors.New("bad result: NetStream.Publish.BadName secret")); !action || strings.Contains(msg, "secret") {
		t.Fatal("remote denial mishandled")
	}
}
func TestPublisherCodecChange(t *testing.T) {
	p := newPeer(t, nil)
	e := New()
	e.dial = func(ctx context.Context, n, _ string) (net.Conn, error) {
		var d net.Dialer
		return d.DialContext(ctx, n, p.listener.Addr().String())
	}
	if err := e.SetTarget("generic", "rtmp://media.example/live", "stream", true); err != nil {
		t.Fatal(err)
	}
	c, w, v, _ := startPublisher(t, startEngine(t, e))
	waitQueue(t, e, "generic")
	<-p.accepted
	popMedia(t, p, func(m *message.Audio) bool { return m.AACConfig != nil && m.AACConfig.SampleRate == 44100 })
	if err := c.Write(&message.Audio{ChunkStreamID: 4, MessageStreamID: 0x1000000, Codec: message.CodecMPEG4Audio, AACType: message.AudioAACTypeConfig, AACConfig: &mpeg4audio.AudioSpecificConfig{Type: 2, SampleRate: 48000, ChannelConfig: 1}}); err != nil {
		t.Fatal(err)
	}
	select {
	case <-p.accepted:
	case <-time.After(3 * time.Second):
		t.Fatal("codec change did not start a new connection")
	}
	popMedia(t, p, func(m *message.Audio) bool { return m.AACConfig != nil && m.AACConfig.SampleRate == 48000 })
	waitQueue(t, e, "generic")
	if err := w.WriteH264(v, time.Second, time.Second, [][]byte{{0x41, 1}}); err != nil {
		t.Fatal(err)
	}
	if err := w.WriteH264(v, 2*time.Second, 2*time.Second, [][]byte{{0x65, 2}}); err != nil {
		t.Fatal(err)
	}
	got := popMedia(t, p, func(m *message.Video) bool { return m.PacketType == message.VideoPacketTypeAU })
	if got.DTS != 0 || got.AU[4] != 0x65 {
		t.Fatal("codec change forwarded a partial GOP")
	}
}

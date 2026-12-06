package media

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/pem"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"sync"
	"testing"
	"time"
)

// Optional development peer, with both RTMP/RTMPS bound to ephemeral loopback ports.
// FFmpeg pulls from each MediaMTX path and decodes both video and audio.
func TestMediaMTX(t *testing.T) {
	binary := os.Getenv("MULTISTREAM_MEDIAMTX")
	if binary == "" {
		t.Skip("set MULTISTREAM_MEDIAMTX to a development MediaMTX executable")
	}
	ffmpeg, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	dir := t.TempDir()
	plain := net.JoinHostPort("127.0.0.1", strconv.Itoa(unusedPort(t)))
	secure := net.JoinHostPort("127.0.0.1", strconv.Itoa(unusedPort(t)))
	const ytHost = "a.rtmps.youtube.com"
	cert, roots := testCert(t, ytHost)
	pk, err := x509.MarshalPKCS8PrivateKey(cert.PrivateKey)
	if err != nil {
		t.Fatal(err)
	}
	for name, block := range map[string]*pem.Block{"cert.pem": {Type: "CERTIFICATE", Bytes: cert.Certificate[0]}, "key.pem": {Type: "PRIVATE KEY", Bytes: pk}} {
		if err := os.WriteFile(filepath.Join(dir, name), pem.EncodeToMemory(block), 0600); err != nil {
			t.Fatal(err)
		}
	}
	conf := fmt.Sprintf("rtsp: false\nrtmp: true\nrtmpEncryption: optional\nrtmpAddress: %s\nrtmpsAddress: %s\nrtmpServerKey: key.pem\nrtmpServerCert: cert.pem\nhls: false\nwebrtc: false\nsrt: false\nmoq: false\npaths:\n  all_others:\n", plain, secure)
	if err := os.WriteFile(filepath.Join(dir, "mediamtx.yml"), []byte(conf), 0600); err != nil {
		t.Fatal(err)
	}
	server := exec.CommandContext(ctx, binary, "mediamtx.yml")
	server.Dir = dir
	if err := server.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { cancel(); server.Wait() }()
	waitFor(t, func() bool {
		c, err := net.DialTimeout("tcp4", plain, 50*time.Millisecond)
		if err != nil {
			return false
		}
		c.Close()
		return true
	})
	e := New()
	e.tlsConfig = &tls.Config{RootCAs: roots}
	e.dial = func(ctx context.Context, n, a string) (net.Conn, error) {
		host, _, _ := net.SplitHostPort(a)
		addr := plain
		if host == ytHost {
			addr = secure
		}
		var d net.Dialer
		return d.DialContext(ctx, n, addr)
	}
	for id, u := range map[string]string{"youtube": "rtmps://" + ytHost + "/sink", "bilibili": "rtmp://live-push.bilivideo.com/sink", "twitch": "rtmp://ingest.global-contribute.live-video.net/sink"} {
		if err := e.SetTarget(id, u, id, true); err != nil {
			t.Fatal(err)
		}
	}
	base := startEngine(t, e)
	pub := exec.CommandContext(ctx, ffmpeg, "-v", "error", "-re", "-stream_loop", "-1", "-i", "testdata/avc-aac.flv", "-c", "copy", "-f", "flv", base+"/test-key")
	if err := pub.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { cancel(); pub.Wait() }()
	waitFor(t, func() bool {
		s := e.Status()
		return s.Targets["youtube"].State == "PUBLISHING" && s.Targets["bilibili"].State == "PUBLISHING" && s.Targets["twitch"].State == "PUBLISHING"
	})
	var wg sync.WaitGroup
	for _, id := range []string{"youtube", "bilibili", "twitch"} {
		wg.Go(func() {
			end := time.Now().Add(12 * time.Second)
			for {
				play := exec.CommandContext(ctx, ffmpeg, "-v", "error", "-xerror", "-analyzeduration", "1000000", "-i", "rtmp://"+plain+"/sink/"+id, "-t", "1", "-map", "0:v:0", "-map", "0:a:0", "-f", "null", "-")
				msg, err := play.CombinedOutput()
				if err == nil {
					return
				}
				if time.Now().After(end) {
					t.Errorf("%s read/decode: %v %s", id, err, msg)
					return
				}
				time.Sleep(100 * time.Millisecond)
			}
		})
	}
	wg.Wait()
}

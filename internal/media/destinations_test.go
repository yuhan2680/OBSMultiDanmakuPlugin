package media

import (
	"context"
	"crypto/tls"
	"errors"
	"io"
	"net"
	"net/netip"
	"strings"
	"testing"
	"time"

	"github.com/bluenviron/gortmplib/pkg/handshake"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/publicnet"
)

const customFixture = "rtmp-Qwe123456789"

func TestCustomHealthHandshake(t *testing.T) {
	for _, secure := range []bool{false, true} {
		e := New()
		var scheme = "rtmp"
		cert, roots := testCert(t, "public.example")
		if secure {
			scheme = "rtmps"
			e.tlsConfig = &tls.Config{RootCAs: roots}
		}
		serverResult := make(chan error, 1)
		e.dial = func(ctx context.Context, network, addr string) (net.Conn, error) {
			client, server := net.Pipe()
			go func() {
				defer server.Close()
				server.SetDeadline(time.Now().Add(2 * time.Second))
				if secure {
					server = tls.Server(server, &tls.Config{Certificates: []tls.Certificate{cert}})
				}
				_, _, err := handshake.DoServer(server, false)
				if err == nil {
					var extra [1]byte
					n, end := server.Read(extra[:])
					if n > 0 || !errors.Is(end, io.EOF) && !errors.Is(end, io.ErrUnexpectedEOF) {
						err = errors.New("unexpected post-handshake data")
					}
				}
				serverResult <- err
			}()
			return client, nil
		}
		r, err := e.Probe(context.Background(), customFixture, scheme+"://public.example/app/private?signature=secret")
		if err != nil || r.TLS != secure {
			t.Fatalf("probe failed for %s: %v", scheme, err)
		}
		if err = <-serverResult; err != nil {
			t.Fatal(err)
		}
	}
}
func TestCustomRejectPrivateWithoutDial(t *testing.T) {
	e := New()
	e.dial = func(context.Context, string, string) (net.Conn, error) {
		t.Fatal("attempted private dial")
		return nil, nil
	}
	for _, host := range []string{"localhost", "127.0.0.1", "10.0.0.1", "169.254.1.1", "100.64.0.1", "[::ffff:127.0.0.1]", "[64:ff9b::7f00:1]"} {
		if _, err := e.Probe(context.Background(), customFixture, "rtmp://"+host+"/app"); err == nil {
			t.Fatal("accepted", host)
		}
	}
	if !publicnet.IsPublic(netip.MustParseAddr("8.8.8.8")) {
		t.Fatal("public IPv4 rejected")
	}
}
func TestIndependentCustomSlots(t *testing.T) {
	e := New()
	for _, id := range []string{customFixture, "rtmp-Asdfg1234567"} {
		if err := e.SetTarget(id, "rtmps://public.example/app", "key", true); err != nil {
			t.Fatal(err)
		}
	}
	e.RemoveTarget(customFixture)
	s := e.Status()
	if _, ok := s.Targets[customFixture]; ok || s.Targets["rtmp-Asdfg1234567"].State != "WAITING_FOR_INPUT" {
		t.Fatal("custom slot isolation failed")
	}
	if err := e.SetTarget("rtmp-"+strings.Repeat("x", 100), "", "", false); err == nil {
		t.Fatal("invalid ID allocated")
	}
}

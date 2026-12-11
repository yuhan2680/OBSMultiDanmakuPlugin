package extra

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/binary"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/chat"
)

func TestDouyuGatewayTLS(t *testing.T) {
	negotiated := make(chan uint16, 1)
	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ws, err := websocket.Accept(w, r, &websocket.AcceptOptions{OriginPatterns: []string{"www.douyu.com"}})
		if err != nil {
			return
		}
		negotiated <- r.TLS.CipherSuite
		ws.CloseNow()
	}))
	srv.TLS = &tls.Config{MinVersion: tls.VersionTLS12, MaxVersion: tls.VersionTLS12, CipherSuites: []uint16{tls.TLS_RSA_WITH_AES_256_GCM_SHA384}}
	srv.StartTLS()
	defer srv.Close()
	url := "wss" + strings.TrimPrefix(srv.URL, "https")
	if ws, err := dialWithClient(t.Context(), douyuHTTP, url, "https://www.douyu.com"); err == nil {
		ws.CloseNow()
		t.Fatal("accepted an untrusted gateway certificate")
	}
	cfg := douyuHTTP.Transport.(*http.Transport).Clone()
	cfg.TLSClientConfig.RootCAs = x509.NewCertPool()
	cfg.TLSClientConfig.RootCAs.AddCert(srv.Certificate())
	trusted := *douyuHTTP
	trusted.Transport = cfg
	defer cfg.CloseIdleConnections()
	ws, err := dialWithClient(t.Context(), &trusted, url, "https://www.douyu.com")
	if err != nil {
		t.Fatal("trusted TLS 1.2 barrage gateway failed", err)
	}
	defer ws.CloseNow()
	if suite := <-negotiated; suite != tls.TLS_RSA_WITH_AES_256_GCM_SHA384 {
		t.Fatalf("unexpected cipher suite %x", suite)
	}
}

// Opt in with a public numeric room. Count events without retaining or logging
// any message content, usernames, credentials or provider payloads.
func TestDouyuLiveRead(t *testing.T) {
	room := os.Getenv("MULTISTREAM_TEST_DOUYU_ROOM")
	if room == "" {
		t.Skip("set MULTISTREAM_TEST_DOUYU_ROOM for a live guest connection")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 70*time.Second)
	defer cancel()
	start := time.Now()
	var connected time.Time
	var count int
	err := Douyu(ctx, chat.Config{Room: room}, func(chat.Event) { count++ }, func(s, _ string) {
		if s == "CONNECTED" {
			connected = time.Now()
		}
	})
	if connected.IsZero() {
		t.Fatalf("public room login did not complete: %v", err)
	}
	window := time.Since(connected)
	t.Logf("public room login %.2fs, connected %.2fs, displayed event count %d", connected.Sub(start).Seconds(), window.Seconds(), count)
	if !errors.Is(err, context.DeadlineExceeded) && !errors.Is(err, chat.ErrEnded) {
		t.Fatal(err)
	}
}

func TestDouyuPublicSession(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Cookie") != "" || r.Header.Get("Authorization") != "" {
			t.Error("guest connection sent credentials")
		}
		ws, err := websocket.Accept(w, r, &websocket.AcceptOptions{OriginPatterns: []string{"www.douyu.com"}})
		if err != nil {
			return
		}
		defer ws.CloseNow()
		ctx, cancel := context.WithTimeout(r.Context(), 4*time.Second)
		defer cancel()
		command := func(want string) bool {
			kind, packet, err := ws.Read(ctx)
			if err != nil {
				t.Error("client command", err)
				return false
			}
			if kind != websocket.MessageBinary || !bytes.Equal(packet, douyuPacket(689, want)) {
				t.Error("incorrect client command")
				return false
			}
			return true
		}
		if !command("type@=loginreq/roomid@=42/") {
			return
		}
		ws.Write(ctx, websocket.MessageBinary, append(douyuPacket(690, "type@=chatmsg/rid@=42/txt@=before-login/"), douyuPacket(690, "type@=loginres/roomid@=42/")...))
		if !command("type@=joingroup/rid@=42/gid@=-9999/") || !command("type@=mrkl/") || !command("type@=mrkl/") {
			return
		}
		var batch []byte
		for _, body := range []string{
			"type@=mrkl/", "type@=chatmsg/rid@=41/txt@=other room/",
			"type@=chatmsg/rid@=42/uid@=7/nn@=测试/cid@=cid-1/txt@=你好@S@Atoday@AS/bnn@=星光/bl@=3/",
			"type@=dgb/rid@=42/gfid@=99/gfcnt@=2/nn@=测试/",
			"type@=spbc/rid@=42/drid@=90/gn@=elsewhere/", "type@=rss/rid@=42/ss@=0/",
		} {
			batch = append(batch, douyuPacket(690, body)...)
		}
		ws.Write(ctx, websocket.MessageBinary, batch)
	}))
	defer srv.Close()
	var events []chat.Event
	var connected int
	err := douyuSession(t.Context(), "ws"+strings.TrimPrefix(srv.URL, "http"), "00042", 10*time.Millisecond, func(e chat.Event) { events = append(events, e) }, func(s, _ string) {
		if s == "CONNECTED" {
			connected++
		}
	})
	if !errors.Is(err, chat.ErrEnded) || connected != 1 || len(events) != 2 {
		t.Fatalf("session: %v connected=%d events=%v", err, connected, events)
	}
	e := events[0]
	if e.Text != "你好/@today@S" || e.AuthorName != "测试" || e.AuthorID != "7" || e.EventID != "cid-1" || e.Badges != "星光 3级" || e.Platform != "douyu" || e.RoomID != "42" || e.ReceivedAt.IsZero() {
		t.Fatal(e)
	}
	if events[1].Text != "礼物 #99" || events[1].SourceUnits != "2 个" || events[1].Amount != nil {
		t.Fatal(events[1])
	}
}

func TestDouyuDenialAndCancellation(t *testing.T) {
	for _, denied := range []bool{false, true} {
		connected := make(chan struct{})
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ws, err := websocket.Accept(w, r, &websocket.AcceptOptions{OriginPatterns: []string{"www.douyu.com"}})
			if err != nil {
				return
			}
			defer ws.CloseNow()
			ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
			defer cancel()
			if _, _, err := ws.Read(ctx); err != nil {
				return
			}
			if denied {
				ws.Write(ctx, websocket.MessageBinary, douyuPacket(690, "type@=error/code@=99/"))
				return
			}
			close(connected)
			ws.Read(ctx)
		}))
		ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
		result := make(chan error, 1)
		go func() {
			result <- douyuSession(ctx, "ws"+strings.TrimPrefix(srv.URL, "http"), "30", time.Minute, func(chat.Event) { t.Error("event before login") }, func(string, string) { t.Error("reported connected") })
		}()
		if !denied {
			select {
			case <-connected:
				cancel()
			case <-ctx.Done():
				t.Error("login not sent")
			}
		}
		err := <-result
		cancel()
		srv.Close()
		if denied && !errors.Is(err, chat.ErrAction) || !denied && !errors.Is(err, context.Canceled) {
			t.Fatalf("denied=%v: %v", denied, err)
		}
	}
}

func TestDouyuPacketValidation(t *testing.T) {
	valid := douyuPacket(690, "type@=chatmsg/")
	wrongSize := bytes.Clone(valid)
	binary.LittleEndian.PutUint32(wrongSize[:4], 2)
	duplicate := bytes.Clone(valid)
	duplicate[4]++
	noTerminator := bytes.Clone(valid)
	noTerminator[len(noTerminator)-1] = 'a'
	encrypted := bytes.Clone(valid)
	encrypted[10] = 1
	for _, invalid := range [][]byte{nil, valid[:7], wrongSize, duplicate, noTerminator, encrypted, douyuPacket(689, "type@=chatmsg/"), douyuPacket(690, "type@=chatmsg/type@=rss/"), douyuPacket(690, "type@=x/\xff"), douyuPacket(690, strings.Repeat("a", 256<<10))} {
		if err := readDouyuPackets(invalid, 690, func(map[string]string) error { return nil }); !errors.Is(err, protocolError) {
			t.Error("invalid packet accepted")
		}
	}
	for _, room := range []string{"", "0", "abc", "1/rid@=2", "-1", "18446744073709551616"} {
		if err := Douyu(t.Context(), chat.Config{Room: room}, nil, nil); !errors.Is(err, chat.ErrAction) {
			t.Fatal("invalid room allowed", room)
		}
	}
}

func TestDouyuRoomNotices(t *testing.T) {
	var events []chat.Event
	for _, body := range []string{
		"type@=bc_buy_deserve/rid@=42/sui@=id@A=7@Snick@A=斗@AS鱼@S/cnt@=3/",
		"type@=spbc/rid@=42/drid@=42/sn@=主播/gn@=火箭/gc@=1/",
		"type@=uenter/rid@=42/uid@=3/nn@=观众/", "type@=rss/rid@=42/ss@=1/",
	} {
		fields, err := douyuFields(body)
		if err != nil {
			t.Fatal(err)
		}
		if err := douyuEvent("42", fields, func(e chat.Event) { events = append(events, e) }); err != nil {
			t.Fatal(err)
		}
	}
	if len(events) != 4 || events[0].AuthorName != "斗/鱼" || events[0].SourceUnits != "3 份" || events[1].Kind != "gift_notice" || events[2].Kind != "join" || events[3].Kind != "stream_start" {
		t.Fatal(events)
	}
}

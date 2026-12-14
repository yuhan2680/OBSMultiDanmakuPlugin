package extra

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/binary"
	"errors"
	"io"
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
func TestDouyuRoomAccess(t *testing.T) {
	const open = `{"room":{"room_id":42,"show_status":1,"is_password":0,"pwd":false,"chat_age_limit":false,"cate_limit":{"limit_type":0},"room_url":"https://example.invalid/43"}}`
	for _, tc := range []struct {
		name, old, replace string
		want               error
	}{
		{"open", "", "", nil},
		{"offline", `"show_status":1`, `"show_status":2`, chat.ErrWaiting},
		{"private offline", `"show_status":1,"is_password":0`, `"show_status":2,"is_password":1`, chat.ErrAction},
		{"password", `"pwd":false`, `"pwd":true`, chat.ErrAction},
		{"age", `"chat_age_limit":false`, `"chat_age_limit":true`, chat.ErrAction},
		{"category", `"limit_type":0`, `"limit_type":1`, chat.ErrAction},
		{"other room", `"room_id":42`, `"room_id":43`, chat.ErrAction},
		{"missing gate", `"is_password":0,`, "", chat.ErrAction},
		{"missing status", `"show_status":1,`, "", chat.ErrAction},
		{"unknown status", `"show_status":1`, `"show_status":3`, chat.ErrAction},
		{"no category", `"limit_type":0`, "", chat.ErrAction},
	} {
		t.Run(tc.name, func(t *testing.T) {
			calls := 0
			useFixtureClient(t, func(req *http.Request) (*http.Response, error) {
				calls++
				if req.URL.String() != "https://www.douyu.com/betard/42" || req.Method != http.MethodGet || req.Header.Get("Cookie") != "" || req.Header.Get("Authorization") != "" {
					t.Fatal("unexpected metadata request")
				}
				return fixtureResponse(200, strings.Replace(open, tc.old, tc.replace, 1)), nil
			})
			if err := checkDouyuRoom(t.Context(), "42"); !errors.Is(err, tc.want) || calls != 1 {
				t.Fatalf("room access: got %v, expected %v (%d requests)", err, tc.want, calls)
			}
		})
	}
}

func TestDouyuLiveRead(t *testing.T) {
	room := os.Getenv("MULTISTREAM_TEST_DOUYU_ROOM")
	if room == "" {
		t.Skip("set MULTISTREAM_TEST_DOUYU_ROOM for a live guest connection")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 70*time.Second)
	defer cancel()
	start := time.Now()
	var connected time.Time
	var count, gifts, named, combos int
	missing := map[string]int{}
	err := Douyu(ctx, chat.Config{Room: room}, func(e chat.Event) {
		count++
		if e.Kind == "gift" {
			gifts++
			if strings.HasPrefix(e.Text, "送出 ") {
				named++
			} else if id, ok := strings.CutPrefix(e.Text, "礼物 #"); ok && douyuID(id) {
				missing[id]++
			}
			if strings.Contains(e.SourceUnits, "连击") {
				combos++
			}
		}
	}, func(s, _ string) {
		if s == "CONNECTED" {
			connected = time.Now()
		}
	})
	if connected.IsZero() {
		t.Fatalf("public room login did not complete: %v", err)
	}
	window := time.Since(connected)
	t.Logf("public room login %.2fs, connected %.2fs, displayed event count %d", connected.Sub(start).Seconds(), window.Seconds(), count)
	t.Logf("gifts %d, named %d, with combo counter %d", gifts, named, combos)
	t.Logf("unlisted public gift type counts: %v", missing)
	if !errors.Is(err, context.DeadlineExceeded) && !errors.Is(err, chat.ErrEnded) {
		t.Fatal(err)
	}
}

func TestDouyuLiveCatalog(t *testing.T) {
	room := os.Getenv("MULTISTREAM_TEST_DOUYU_ROOM")
	if room == "" {
		t.Skip("set MULTISTREAM_TEST_DOUYU_ROOM to check the public gift list")
	}
	gifts := douyuGifts(t.Context(), room)
	if len(gifts) == 0 {
		t.Fatal("no public gifts returned")
	}
	props := douyuProps(t.Context(), room)
	if len(props) == 0 {
		t.Fatal("no global prop names returned")
	}
	images := func(items douyuCatalog) int {
		n := 0
		for _, v := range items {
			if v.chatPic != "" {
				n++
			}
		}
		return n
	}
	t.Logf("public gift catalog contains %d room gifts (%d pictures) and %d global props (%d pictures)", len(gifts), images(gifts), len(props), images(props))
}

func TestDouyuPropList(t *testing.T) {
	const good = `DYConfigCallback({"error":0,"callback":"propGiftConfig","data":{"1582":{"name":"小怪兽","pc":42,"cimg":"https://gfs-op.douyucdn.cn/dygift/1805/c592faf2794ccb353ca45b5c6d9bf172.gif"},"0":{"name":"invalid"},"3":{"name":"hidden\nname"},"20462":{"name":"星星","cimg":123},"7":{"name":"礼物","cimg":"https://example.invalid/dygift/1805/c592faf2794ccb353ca45b5c6d9bf172.gif"}}});`
	for _, bad := range []string{good + "alert(1);", strings.Replace(good, "DYConfigCallback", "other", 1), strings.Replace(good, "propGiftConfig", "wrong", 1), strings.Replace(good, ":0", ":1", 1), strings.Replace(good, "});", "},{});", 1)} {
		if len(decodeDouyuProps([]byte(bad))) > 0 {
			t.Error("accepted invalid prop response")
		}
	}
	props := decodeDouyuProps([]byte(good))
	if len(props) != 3 || props["1582"].Name != "小怪兽" || props["1582"].PriceInfo.Price != "" ||
		props["1582"].chatPic != "/1805/c592faf2794ccb353ca45b5c6d9bf172.gif" || props["20462"].chatPic != "" || props["7"].chatPic != "" {
		t.Fatal(props)
	}
	var got chat.Event
	props.event("42", map[string]string{"type": "dgb", "gfid": "1582", "gfcnt": "3"}, func(e chat.Event) { got = e })
	if got.Text != "送出 小怪兽" || got.Icons == nil || len(*got.Icons) != 1 || got.SourceUnits != "3 个" || got.Amount != nil {
		t.Fatal(got)
	}
	old := client
	saved := cachedProps.Swap(nil)
	defer func() { client = old; cachedProps.Store(saved) }()
	calls := 0
	client = &http.Client{Transport: fixtureTransport(func(r *http.Request) (*http.Response, error) {
		calls++
		if r.Method != "GET" || r.URL.String() != douyuPropsURL {
			t.Error("external destination changed")
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(good))}, nil
	})}
	for _, primaryFirst := range []bool{false, true} {
		gifts := douyuCatalog{}
		primary := douyuUpdate{true, douyuCatalog{"1582": {Name: "房间赠礼"}}}
		if primaryFirst {
			gifts.merge(primary)
		}
		gifts.merge(douyuUpdate{false, douyuProps(t.Context(), "42")})
		if !primaryFirst {
			gifts.merge(primary)
		}
		if gifts["1582"].Name != "房间赠礼" || gifts["1582"].chatPic != "" || gifts["20462"].Name != "星星" {
			t.Fatal(gifts)
		}
	}
	if calls != 1 || cachedProps.Load().props["1582"].Name != "小怪兽" {
		t.Fatal("cache missed or overwritten")
	}
}

func TestDouyuCatalog(t *testing.T) {
	old := client
	defer func() { client = old }()
	var calls int
	body := `{"error":0,"data":{"giftList":[
		{"id":20002,"name":"办卡","priceInfo":{"price":600,"priceType":"YUCHI"},"picUrlPrefix":"https://untrusted.invalid","basicInfo":{"chatPic":"/2018/11/29/42669592fba5a9c067614dee8feea7de.gif"}},
		{"id":"20006","name":" 赞 ","priceInfo":{"price":"10","priceType":"YUWAN"},"picUrlPrefix":"https://gfs-op.douyucdn.cn/dygift","basicInfo":{"chatPic":"/2018/11/29/42669592fba5a9c067614dee8feea7de.gif"}},
		{"id":"9","name":"测试","priceInfo":{"price":75,"priceType":"IGNORE"},"basicInfo":"bad"},
		{"id":13,"name":"abc\nxyz"},{"id":8,"name":" "},{"id":"99","priceInfo":"bad"},{"id":-7,"name":"异常"}
	]}}`
	client = &http.Client{Transport: fixtureTransport(func(r *http.Request) (*http.Response, error) {
		calls++
		if r.Method != http.MethodGet || r.URL.String() != "https://gift.douyucdn.cn/api/gift/v3/web/list?rid=42" || r.Header.Get("Cookie") != "" || r.Header.Get("Authorization") != "" {
			t.Error("unexpected catalog request")
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body))}, nil
	})}
	if douyuGifts(t.Context(), "42&user=1") != nil || calls != 0 {
		t.Fatal("invalid room reached the network")
	}
	gifts := douyuGifts(t.Context(), "42")
	if len(gifts) != 3 || calls != 1 {
		t.Fatal(gifts)
	}
	for _, tc := range []struct{ id, count, hits, name, units string }{
		{"20002", "2", "7", "送出 办卡", "2 个 · 7 连击 · 标价 600 YUCHI/个"},
		{"20006", "", "0", "送出 赞", "1 个 · 标价 10 YUWAN/个"},
		{"9", "1", "-3", "送出 测试", "1 个"},
		{"11", "12", "999999999999", "礼物 #11", "12 个"},
		{"0", "1", "", "", ""}, {"-1", "1", "", "", ""}, {"20002", "4294967296", "", "", ""},
		{"20002", "-2", "", "", ""}, {"20002", "0", "", "", ""},
	} {
		var got chat.Event
		gifts.event("42", map[string]string{"type": "dgb", "gfid": tc.id, "gfcnt": tc.count, "hits": tc.hits}, func(e chat.Event) { got = e })
		if got.Text != tc.name || got.SourceUnits != tc.units || got.Amount != nil || (tc.name == "") != (got.Kind == "") {
			t.Errorf("%+v: %+v", tc, got)
		}
		if tc.id == "20006" {
			b := chat.NewBuffer()
			got.Protocol = "web"
			b.Publish(got)
			icons := b.RecentIcons("douyu", "42", "web", 24)
			if len(icons) != 1 || icons[0].Code != got.Text || icons[0].File != "/2018/11/29/42669592fba5a9c067614dee8feea7de.gif" {
				t.Fatal("missing gift image", icons)
			}
			if len(b.RecentIcons("douyu", "43", "web", 24)) != 0 || len(b.RecentIcons("douyu", "42", "browser", 24)) != 0 {
				t.Fatal("crossed room or source")
			}
		} else if got.Icons != nil {
			t.Fatal("unexpected picture", got.Icons)
		}
	}
	for _, body = range []string{`{"error":1,"data":{"giftList":[{"id":1,"name":"x"}]}}`, `{"data":{"giftList":[{"id":1,"name":"x"}]}}`, `{"error":0,"data":{"giftList":[{"id":1,"name":"x"},{"id":1,"name":"other"}]}}`} {
		if douyuGifts(t.Context(), "42") != nil {
			t.Fatal("accepted failed or ambiguous response")
		}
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
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	var stopped bool
	slowCatalog := func(ctx context.Context, room string) douyuCatalog {
		if room != "42" {
			t.Error("noncanonical catalog room")
		}
		<-ctx.Done()
		stopped = true
		return nil
	}
	err := douyuSession(ctx, "ws"+strings.TrimPrefix(srv.URL, "http"), "00042", 10*time.Millisecond, func(e chat.Event) { events = append(events, e) }, func(s, _ string) {
		if s == "CONNECTED" {
			connected++
		}
	}, slowCatalog)
	if !stopped || ctx.Err() != nil || !errors.Is(err, chat.ErrEnded) || connected != 1 || len(events) != 2 {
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
	for _, room := range []string{"", "0", "abc", "1/rid@=2", "-1", "0042", "12345678901234", "18446744073709551616"} {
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
		if err := (douyuCatalog{}).event("42", fields, func(e chat.Event) { events = append(events, e) }); err != nil {
			t.Fatal(err)
		}
	}
	if len(events) != 4 || events[0].AuthorName != "斗/鱼" || events[0].SourceUnits != "3 份" || events[1].Kind != "gift_notice" || events[2].Kind != "join" || events[3].Kind != "stream_start" {
		t.Fatal(events)
	}
}

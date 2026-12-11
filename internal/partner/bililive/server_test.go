package bililive

import (
	"context"
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/partner"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/platform/bilisign"
)

type transport func(*http.Request) (*http.Response, error)

func (t transport) RoundTrip(r *http.Request) (*http.Response, error) { return t(r) }

const push = "rtmps://test.bilivideo.com/live/fixtureBroadcast?secret=abc%20xyz"
const grant = "https://live.bilibili.com/test?grant=fixture"

type fixture struct {
	s                     *Server
	client                *Client
	server                *httptest.Server
	now                   time.Time
	cfg                   Config
	uuid, state           string
	starts, ends, refresh atomic.Int32
	block, release        chan struct{}
	failStart             bool
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	f := &fixture{now: time.Now().Truncate(time.Second)}
	mux := http.NewServeMux()
	f.server = httptest.NewTLSServer(partner.Private(mux))
	t.Cleanup(f.server.Close)
	f.cfg = Config{Origin: f.server.URL, ClientID: "client", Secret: "test-secret", Business: "test-biz", Area: 7, PairKey: partner.Key(), Approved: true}
	var err error
	f.s, err = NewServer(f.cfg, transport(func(r *http.Request) (*http.Response, error) {
		data := ""
		var b []byte
		if r.Body != nil {
			b, _ = io.ReadAll(r.Body)
		}
		if r.URL.Host == "member.bilibili.com" {
			if !bilisign.Verify(r.Header, b, "client", "test-secret", f.now) || r.Header.Get("Access-Token") == "" {
				t.Error("missing signature")
			}
		}
		q := r.URL.Query()
		switch r.URL.Scheme + "://" + r.URL.Host + r.URL.Path {
		case oauthBase + "token":
			if r.Method != "POST" || q.Get("code") != "fixture-code" || q.Get("grant_type") != "authorization_code" || q.Get("client_secret") != "test-secret" || q.Get("client_id") != "client" {
				t.Error("token exchange")
			}
			data = fmt.Sprintf(`{"access_token":"original","refresh_token":"refresh1","expires_in":%d,"scopes":["USER_INFO","LIVE_ROOM_DATA"]}`, f.now.Unix()+180)
		case oauthBase + "refresh_token":
			if q.Get("refresh_token") != "refresh1" || q.Get("grant_type") != "refresh_token" {
				t.Error("refresh exchange")
			}
			f.refresh.Add(1)
			data = fmt.Sprintf(`{"access_token":"new","refresh_token":"refresh2","expires_in":%d}`, f.now.Unix()+600)
		case userURL:
			data = `{"openid":"fixture-id","name":"Example"}`
		case liveBase + "grantUrl":
			f.uuid = q.Get("third_live_uuid")
			if q.Get("live_area_id") != "7" || q.Get("open_id") != "fixture-id" || q.Get("biz_code") != "test-biz" || f.uuid == "" || r.Method != "GET" {
				t.Error("grant request")
			}
			data = `{"grant_url":"` + grant + `"}`
		case liveBase + "startLive":
			if f.starts.Add(1) != 1 || r.Method != "POST" || string(b) != `{"biz_code":"test-biz","live_token":"once","open_id":"fixture-id"}` {
				t.Error("unexpected live request")
			}
			if f.block != nil {
				close(f.block)
				<-f.release
			}
			if f.failStart {
				return nil, errors.New("lost upstream response")
			}
			data = `{"live_key":"stop-only","push_url":"` + push + `","start_time":42}`
		case liveBase + "endLive":
			f.ends.Add(1)
			if r.Method != "POST" || string(b) != `{"biz_code":"test-biz","live_key":"stop-only","open_id":"fixture-id","third_live_uuid":"`+f.uuid+`"}` || f.refresh.Load() == 1 && r.Header.Get("Access-Token") != "new" {
				t.Error("wrong end request")
			}
			data = `{"open_id":"fixture-id","end_time":99}`
		default:
			t.Error("unexpected upstream endpoint")
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"code":0,"data":` + data + "}"))}, nil
	}))
	if err != nil {
		t.Fatal(err)
	}
	f.s.api.now = func() time.Time { return f.now }
	f.s.Register(mux)
	f.client, err = NewClient(f.server.URL, f.server.Client().Transport)
	if err != nil {
		t.Fatal(err)
	}
	return f
}

func (f *fixture) req(t *testing.T, method, path, body string, sign func(*http.Request)) (int, string) {
	t.Helper()
	r, _ := http.NewRequest(method, f.server.URL+path, strings.NewReader(body))
	if sign != nil {
		sign(r)
	}
	res, err := f.server.Client().Do(r)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	if res.Header.Get("Cache-Control") != "no-store" || res.Header.Get("Referrer-Policy") != "no-referrer" {
		t.Error("unsafe callback caching")
	}
	return res.StatusCode, string(b)
}

func (f *fixture) begin(t *testing.T) {
	t.Helper()
	ctx := t.Context()
	v, err := f.client.Begin(ctx, f.cfg.PairKey, func(link string) error {
		u, _ := url.Parse(link)
		if !strings.HasPrefix(link, browserURL+"?") || u.Query().Get("gourl") != f.server.URL+"/bili/oauth" || u.Query().Get("client_id") != "client" {
			t.Error("wrong authorization target")
		}
		f.state = u.Query().Get("state")
		return nil
	})
	if err != nil || v.Stage != Authorizing || f.state == "" || f.state == f.client.key {
		t.Fatal("authorization start failed", err)
	}
	if code, _ := f.req(t, "GET", "/bili/oauth?code=fixture-code&state=fake", "", nil); code != 403 {
		t.Error("wrong OAuth state accepted")
	}
	path := "/bili/oauth?code=fixture-code&state=" + f.state
	if code, body := f.req(t, "GET", path, "", nil); code != 200 || strings.Contains(body, "fixture") {
		t.Fatal("bad OAuth response", code)
	}
	if code, _ := f.req(t, "GET", path, "", nil); code != 403 {
		t.Error("replayed code accepted")
	}
	v, err = f.client.Status(ctx)
	if err != nil || v.Stage != Scanning || v.GrantURL != grant || v.Account != "Example" || v.Area != 7 {
		t.Fatal("scan state", err)
	}
}

func (f *fixture) confirm(t *testing.T, uuid string, age time.Duration, token string) int {
	t.Helper()
	body := fmt.Sprintf(`{"act":"live_token","biz_code":"test-biz","open_id":"fixture-id","third_live_uuid":"%s","live_token":"%s","expire_in":60}`, uuid, token)
	code, _ := f.req(t, "POST", "/bili/grant", body, func(r *http.Request) {
		bilisign.Sign(r, []byte(body), "client", "test-secret", "2.0", f.now.Add(-age), "reply")
	})
	return code
}

func TestPartnerBroadcast(t *testing.T) {
	f := newFixture(t)
	ctx := t.Context()
	if _, err := f.client.Begin(ctx, partner.Key(), func(string) error { return nil }); !errors.Is(err, partner.ErrRejected) {
		t.Fatal("wrong pairing key accepted")
	}
	f.begin(t)
	if v, _ := f.client.Start(ctx); v.Stage != Scanning || f.starts.Load() != 0 {
		t.Fatal("premature start")
	}
	if code, _ := f.req(t, "POST", "/bili/grant", "{}", nil); code != 403 {
		t.Fatal("unsigned grant")
	}
	if f.confirm(t, "wrong", 0, "once") != 403 || f.confirm(t, f.uuid, 11*time.Minute, "once") != 403 || f.confirm(t, f.uuid, time.Minute, "once") != 410 {
		t.Fatal("bad grant accepted")
	}
	if f.confirm(t, f.uuid, 0, "once") != 200 || f.confirm(t, f.uuid, 0, "replace") != 200 {
		t.Fatal("grant delivery")
	}
	if v, err := f.client.Status(ctx); err != nil || v.GrantURL != "" || v.Stage != Ready || f.starts.Load() != 0 {
		t.Fatal("not ready", err)
	}
	v, err := f.client.Start(ctx)
	if err != nil || v.Stage != Live || v.PushURL != push {
		t.Fatal("start", err)
	}
	if v, err = f.client.Status(ctx); err != nil || v.PushURL != "" || v.Stage != Live {
		t.Fatal("excess disclosure", err)
	}
	if v, err = f.client.Start(ctx); err != nil || v.Stage != Live || f.starts.Load() != 1 {
		t.Fatal("double start", err)
	}
	f.now = f.now.Add(140 * time.Second)
	if err = f.client.End(ctx); err != nil || f.ends.Load() != 1 || f.refresh.Load() != 1 {
		t.Fatal("end", err)
	}
	if f.s.current != nil {
		t.Fatal("live data retained")
	}
}

func TestEndOverlappingStart(t *testing.T) {
	f := newFixture(t)
	f.begin(t)
	if f.confirm(t, f.uuid, 0, "once") != 200 {
		t.Fatal("grant")
	}
	f.block = make(chan struct{})
	f.release = make(chan struct{})
	copyClient := *f.client
	done := make(chan error, 1)
	go func() { _, err := copyClient.Start(t.Context()); done <- err }()
	select {
	case <-f.block:
	case <-time.After(3 * time.Second):
		close(f.release)
		t.Fatal("not started")
	}
	go func() { time.Sleep(30 * time.Millisecond); close(f.release) }()
	if err := f.client.End(t.Context()); err != nil || f.ends.Load() != 1 {
		t.Fatal("end lost", err)
	}
	if err := <-done; err != nil {
		t.Fatalf("start failed: %v", err)
	}
}

func TestLostAndRevoked(t *testing.T) {
	f := newFixture(t)
	f.begin(t)
	if f.confirm(t, f.uuid, 0, "once") != 200 {
		t.Fatal("grant")
	}
	f.failStart = true
	for range 2 {
		if v, err := f.client.Start(t.Context()); err != nil || v.Stage != Unknown {
			t.Fatal("ambiguous response", err)
		}
	}
	if f.starts.Load() != 1 || f.client.End(t.Context()) == nil {
		t.Fatal("claimed to end unknown show")
	}
	f.client.Forget(t.Context())
	f.begin(t)
	if code, b := f.req(t, "POST", "/bili/events", `{"event":"verify_webhooks","content":{"data":435}}`, nil); code != 200 || strings.TrimSpace(b) != `{"data":435}` {
		t.Fatal("verification")
	}
	body := fmt.Sprintf(`{"event":"deauthorize","content":{"openid":"fixture-id","client_id":"client"},"timestamp":"%s"}`, f.now.In(time.FixedZone("UTC+8", 8*3600)).Format(time.DateTime))
	if code, _ := f.req(t, "POST", "/bili/events", body, nil); code != 403 {
		t.Fatal("unsigned revocation")
	}
	if code, _ := f.req(t, "POST", "/bili/events", body, func(r *http.Request) {
		sum := sha1.Sum([]byte("test-secret" + body))
		r.Header.Set("X-Bilibili-Signature", hex.EncodeToString(sum[:]))
	}); code != 200 {
		t.Fatal("deauthorize")
	}
	if _, err := f.client.Status(t.Context()); !errors.Is(err, partner.ErrExpired) {
		t.Fatal("revocation not applied")
	}
}

func TestScopesAndTimeout(t *testing.T) {
	f := newFixture(t)
	f.begin(t)
	f.now = f.now.Add(11 * time.Minute)
	f.s.Cleanup()
	if _, err := f.client.Status(t.Context()); !errors.Is(err, partner.ErrExpired) {
		t.Fatal("expired session")
	}
	f.s.api.client = partner.HTTP(transport(func(r *http.Request) (*http.Response, error) {
		var res struct {
			Code int    `json:"code"`
			Data tokens `json:"data"`
		}
		res.Data = tokens{"secret", "refresh", time.Now().Unix() + 6000, []string{"USER_INFO"}}
		b, _ := json.Marshal(res)
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(string(b)))}, nil
	}), time.Second)
	if _, err := f.s.api.exchange(context.Background(), "code", ""); !errors.Is(err, errDenied) {
		t.Fatal("missing scopes")
	}
}

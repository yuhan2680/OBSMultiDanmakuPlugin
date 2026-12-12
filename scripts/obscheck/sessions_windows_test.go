//go:build windows && obscheck

package obscheck

import (
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/app"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/config"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/livecheck"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/localui"
)

func (p *platformPeers) launch(link string) error {
	if p == nil {
		return errors.New("browser disabled in OBS test")
	}
	select {
	case p.browser <- link:
		return nil
	default:
		return errors.New("unexpected additional browser prompt")
	}
}

// Exercise both real HTTP callback handlers with two pending grants. Never
// open the authorization page or send the simulated codes off the machine.
func (p *platformPeers) authorize(t *testing.T, ui string) int {
	callbackPort := 0
	t.Helper()
	issued := map[string]url.Values{}
	for range 2 {
		select {
		case link := <-p.browser:
			u, err := url.Parse(link)
			if err != nil || u.Scheme != "https" {
				t.Fatal("invalid authorization URL")
			}
			id := map[string]string{"accounts.google.com": "youtube", "id.twitch.tv": "twitch"}[u.Host]
			q := u.Query()
			if id == "" || issued[id] != nil || q.Get("state") == "" || q.Get("code_challenge_method") != "S256" || q.Get("code_challenge") == "" ||
				q.Get("client_id") != "fixture-"+id || q.Get("response_type") != "code" {
				t.Fatal("invalid PKCE request")
			}
			issued[id] = q
		case <-time.After(8 * time.Second):
			t.Fatal("missing browser request")
		}
	}
	if issued["youtube"].Get("state") == issued["twitch"].Get("state") {
		t.Fatal("OAuth state reused across platforms")
	}
	p.mu.Lock()
	for id, q := range issued {
		p.grants[id] = q
	}
	p.mu.Unlock()
	client := &http.Client{Timeout: 4 * time.Second, Transport: &http.Transport{}, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	defer client.CloseIdleConnections()
	for _, id := range []string{"twitch", "youtube"} {
		q := issued[id]
		u, err := url.Parse(q.Get("redirect_uri"))
		if err != nil || u.Scheme != "http" || u.Port() == "" || u.User != nil || u.RawQuery != "" {
			t.Fatal("invalid local redirect")
		}
		if id == "twitch" {
			if u.Hostname() != "localhost" || u.Path != "/oauth/twitch" || "127.0.0.1:"+u.Port() != ui {
				t.Fatal("incorrect Twitch callback")
			}
		} else if u.Hostname() != "127.0.0.1" || u.Path != "" {
			t.Fatal("incorrect Google callback")
		}
		if id == "youtube" {
			callbackPort, _ = strconv.Atoi(u.Port())
		}
		host := u.Host
		u.Host = "127.0.0.1:" + u.Port()
		send := func(state string, status int, extra ...string) {
			t.Helper()
			u.RawQuery = url.Values{"state": {state}, "code": {"code-" + id}}.Encode()
			for _, q := range extra {
				u.RawQuery += "&" + q
			}
			req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, u.String(), nil)
			if err != nil {
				t.Fatal("invalid callback request")
			}
			req.Host = host
			res, err := client.Do(req)
			if err != nil {
				t.Fatal(id, "local callback failed")
			}
			res.Body.Close()
			if res.StatusCode != status {
				t.Fatalf("%s callback status %d, want %d", id, res.StatusCode, status)
			}
		}
		if id == "twitch" {
			send(issued["youtube"].Get("state"), 400)
		} else {
			send(issued["twitch"].Get("state"), 400)
		}
		send(q.Get("state"), 400, "code=other")
		send(q.Get("state"), 400, "error=access_denied")
		send(q.Get("state"), 400, "state=other")
		send(q.Get("state"), 200)
		if id == "twitch" {
			send(q.Get("state"), 400)
		}
	}
	return callbackPort
}

func (p *platformPeers) connect(t *testing.T, controller *app.App, s *config.Store, ui string) {
	t.Helper()
	cfg := s.Settings()
	for i := range cfg.Targets {
		row := &cfg.Targets[i]
		row.Mode = "official"
		switch row.ID {
		case "youtube", "twitch":
			if s.Has(row.ID+"/streamKey") || row.Enabled {
				t.Fatal("fixture must fetch the stream keys before enabling")
			}
			row.ClientID = "fixture-" + row.ID
			row.Room = map[string]string{"youtube": "aaaaaaaaaaa", "twitch": "owner"}[row.ID]
		case "bilibili":
			row.AppID, row.Approved, row.Room = "321", true, "12345"
		}
	}
	if err := s.Update(&cfg, map[string]string{
		"youtube/clientSecret": "mock-client",
		"bilibili/accessKey":   "local-access", "bilibili/accessSecret": "local-secret", "bilibili/identityCode": "local-identity",
	}, true); err != nil {
		t.Fatal(err)
	}
	profile := s.Profiles().Active
	if err := controller.Chat(profile, "bilibili", "connect", true); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"youtube", "twitch"} {
		if err := controller.BeginSetup(profile, id, true, true, true); err != nil {
			t.Fatal(err)
		}
	}
	port := p.authorize(t, ui)
	if recorded := controller.Check.CallbackPorts(); len(recorded) != 1 || recorded[0] != port {
		t.Fatal("wrong temporary port recorded")
	}
	deadline := time.Now().Add(12 * time.Second)
	for {
		states := controller.Status()["chats"].(map[string]app.State)
		r := controller.Check.Snapshot()
		ready := r.Chat.Active && r.Chat.TotalMS > 0
		for _, id := range config.IDs {
			if states[id].State == "ACTION_REQUIRED" || states[id].State == "RETRY_WAIT" {
				t.Fatalf("%s connection failed: %s", id, states[id].Detail)
			}
			ready = ready && r.Channels[id].OfficialEvents >= 1 && states[id].State == "CONNECTED"
		}
		if ready {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("did not receive all three mock chats: %v", states)
		}
		time.Sleep(20 * time.Millisecond)
	}
	for _, id := range []string{"youtube", "twitch"} {
		key, err := s.Get(id + "/streamKey")
		if err != nil || key != "local-fixture-"+id || !s.Temporary(id+"/streamKey") || !s.Temporary(id+"/token") || s.Settings().Get(id).Enabled {
			t.Fatal(id, "wrong owner, key lifetime, or implicit activation")
		}
	}
	events, _, stop := controller.Events.Subscribe()
	defer stop()
	var seen = map[string]bool{}
	for _, e := range events {
		if e.Text == "fixture-comment" && e.Protocol == "official" && e.Kind == "text" {
			seen[e.Platform] = true
		}
	}
	if !seen["youtube"] || !seen["twitch"] || !seen["bilibili"] {
		t.Fatal("missing chat in console buffer", seen)
	}
	probe, err := net.Listen("tcp4", "127.0.0.1:"+strconv.Itoa(port))
	if err != nil {
		t.Fatal("Google callback listener not released")
	}
	probe.Close()
	t.Log("local platform simulation: two PKCE callbacks and key reads, three official chat adapters, five Twitch subscriptions")
}

func (p *platformPeers) verifyClosed(t *testing.T, r livecheck.Report, media bool) {
	t.Helper()
	retired := time.Now().Add(2 * time.Second)
	for p.sockets.Load() != 0 && time.Now().Before(retired) {
		time.Sleep(10 * time.Millisecond)
	}
	if p.sockets.Load() != 0 || p.projectEnds.Load() != 1 || r.Project.Starts != 1 || r.Project.EndConfirmed != 1 || r.Project.EndUnconfirmed != 0 || r.Project.StartUnconfirmed != 0 {
		t.Fatalf("session cleanup: sockets=%d project=%+v", p.sockets.Load(), r.Project)
	}
	if media && (r.Project.Heartbeats < 1 || p.streams.Load() < 2) {
		t.Fatal("no project heartbeat or gRPC continuation")
	}
	if media {
		yt, tw := p.ytRenewals.Load(), p.twRenewals.Load()
		t.Logf("local token refresh: YouTube=%d Twitch=%d", yt, tw)
		if yt < 2 || tw < 1 || !p.ytRefused.Load() {
			t.Fatal("short-lived grant was not renewed")
		}
	}
	for _, id := range []string{"twitch", "youtube"} {
		ch := r.Channels[id]
		expected, rotated := int(p.ytRenewals.Load()), 0
		if id == "twitch" {
			expected = int(p.twRenewals.Load())
			rotated = expected
		}
		if ch.Renewals != expected || ch.Rotations != rotated || ch.FailedRenewals != 0 {
			t.Fatalf("%s: report did not match the token issuer: saved=%d rotated=%d failures=%d", id, ch.Renewals, ch.Rotations, ch.FailedRenewals)
		}
		if ch.Grants != 1 || ch.IngestReads != 1 {
			t.Fatal("unexpected grant/key counters for", id)
		}
	}
	if r.Channels["twitch"].OfficialEvents != 1 || r.Channels["bilibili"].OfficialEvents != 1 {
		t.Fatal("missing or duplicate delivery")
	}
	body, err := json.Marshal(r)
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range []string{"mock-", "fixture-", "local-", "session-1", "aaaaaaaaaaa", "fixture-comment"} {
		if strings.Contains(string(body), s) {
			t.Fatal("fixture identity or credential in report")
		}
	}
	t.Logf("local chat sessions closed: three chats %dms, simultaneous with media %dms, gRPC pages %d, Bilibili heartbeats %d, end confirmed once", r.Chat.TotalMS, r.Combined.TotalMS, p.streams.Load(), r.Project.Heartbeats)
}

// Fast regression for the callback and session lifecycle without requiring
// OBS, an account, a real stream, or access to the public network.
func TestLocalPlatformSessions(t *testing.T) {
	peers := newPlatformPeers(t, false)
	l, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	settings, err := config.OpenLiveCheck(t.TempDir(), freePort(t))
	if err != nil {
		t.Fatal(err)
	}
	controller := app.NewAtPort(settings, peers.launch, l.Addr().(*net.TCPAddr).Port)
	closeController := sync.OnceFunc(controller.Close)
	defer closeController()
	server := http.Server{Handler: localui.New(controller, l.Addr().String(), func() {})}
	go server.Serve(l)
	defer server.Close()
	peers.connect(t, controller, settings, l.Addr().String())
	// This path tests explicit revocation. The OBS test keeps all three
	// sessions connected until shutdown to test cancellation separately.
	for _, id := range []string{"twitch", "youtube"} {
		if err := controller.Chat(settings.Profiles().Active, id, "revoke", true); err != nil {
			t.Fatal(err)
		}
	}
	deadline := time.Now().Add(6 * time.Second)
	for _, id := range []string{"twitch", "youtube"} {
		for controller.Check.Snapshot().Channels[id].Revocations != 1 {
			if time.Now().After(deadline) {
				t.Fatal(id, "did not revoke")
			}
			time.Sleep(20 * time.Millisecond)
		}
		for _, name := range []string{"token", "streamKey", "ingestURL"} {
			if settings.Has(id + "/" + name) {
				t.Fatal("revoked data still present", id, name)
			}
		}
		if settings.Settings().Get(id).IngestAccess {
			t.Fatal(id, "ingest permission survived revocation")
		}
	}
	if controller.Status()["chats"].(map[string]app.State)["bilibili"].State != "CONNECTED" {
		t.Fatal("unrelated chat lost during OAuth revocation")
	}
	stop := time.Now()
	server.Close()
	closeController()
	if time.Since(stop) > 10*time.Second {
		t.Fatal("three-chat cleanup exceeded ten seconds")
	}
	r := controller.Check.Snapshot()
	if r.Combined.TotalMS != 0 || r.Media.TotalMS != 0 || r.Media.Active {
		t.Fatal("chat-only session claimed media")
	}
	peers.verifyClosed(t, r, false)
}

package app

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/chat"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/config"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/platform/oauth"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/platform/twitch"
)

type setupTransport func(*http.Request) (*http.Response, error)

func (f setupTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func setupApp(t *testing.T, id string, open func(string) error) (*App, string) {
	t.Helper()
	store, err := config.Open(t.TempDir(), false)
	if err != nil {
		t.Fatal(err)
	}
	settings := store.Settings()
	for i := range settings.Targets {
		if settings.Targets[i].ID == id {
			settings.Targets[i].ClientID = "fixture-client"
		}
	}
	if err = store.Update(&settings, nil, true); err != nil {
		t.Fatal(err)
	}
	a := NewAtPort(store, open, 23892)
	t.Cleanup(a.Close)
	return a, store.Profiles().Active
}

func waitSetup(t *testing.T, a *App, id, stage string) SetupStatus {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		status := a.Status()["setups"].(map[string]SetupStatus)[id]
		if status.Stage == stage {
			return status
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatalf("setup did not reach %s; state %v", stage, a.Status()["setups"])
	return SetupStatus{}
}

func TestBrowserSetupPKCEFetchAndChat(t *testing.T) {
	links := make(chan string, 2)
	a, profile := setupApp(t, "twitch", func(link string) error { links <- link; return nil })
	var challenge string
	const key = "synthetic-stream-key"
	const access = "synthetic-access-token"
	var tokens int
	old := oauth.HTTP
	oauth.HTTP = &http.Client{Transport: setupTransport(func(r *http.Request) (*http.Response, error) {
		var body string
		switch r.URL.Host + r.URL.Path {
		case "id.twitch.tv/oauth2/token":
			tokens++
			if err := r.ParseForm(); err != nil {
				t.Error(err)
			}
			sum := sha256.Sum256([]byte(r.Form.Get("code_verifier")))
			if challenge != base64.RawURLEncoding.EncodeToString(sum[:]) || r.Form.Get("code") != "fixture-code" || r.Form.Get("client_secret") != "" {
				t.Error("wrong public PKCE exchange")
			}
			body = fmt.Sprintf(`{"access_token":%q,"token_type":"Bearer","refresh_token":"synthetic-refresh","expires_in":3600}`, access)
		case "id.twitch.tv/oauth2/validate":
			if r.Header.Get("Authorization") != "Bearer "+access {
				t.Error("missing bearer")
			}
			body = `{"user_id":"123","client_id":"fixture-client","scopes":["channel:read:stream_key","user:read:chat"]}`
		case "api.twitch.tv/helix/users":
			body = `{"data":[{"id":"123","login":"owner"}]}`
		case "ingest.twitch.tv/ingests":
			if r.Header.Get("Authorization") != "" {
				t.Error("bearer reached public discovery")
			}
			body = `{"ingests":[{"availability":1,"url_template_secure":"rtmps://fixture.live-video.net/app/{stream_key}"}]}`
		case "api.twitch.tv/helix/streams/key":
			if r.URL.Query().Get("broadcaster_id") != "123" {
				t.Error("incorrect key owner")
			}
			body = fmt.Sprintf(`{"data":[{"stream_key":%q}]}`, key)
		default:
			return nil, fmt.Errorf("unhandled fixture request")
		}
		return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": {"application/json"}}, Body: io.NopCloser(strings.NewReader(body))}, nil
	})}
	defer func() { oauth.HTTP = old }()
	provider := setupProviders["twitch"]
	reconnections := make(chan struct{}, 3)
	provider.source = func(config.Target) (source, bool) {
		return source{run: func(ctx context.Context, c chat.Config, _ func(chat.Event), state func(string, string)) error {
			stored, _ := a.store.Get("twitch/streamKey")
			if stored != key || !c.IngestAccess {
				t.Error("connected before the granted key was stored")
			}
			state("CONNECTED", "")
			reconnections <- struct{}{}
			<-ctx.Done()
			return ctx.Err()
		}}, true
	}
	if err := a.beginSetup(profile, "twitch", nil, true, true, true, provider); err != nil {
		t.Fatal(err)
	}
	var link string
	select {
	case link = <-links:
	case <-time.After(2 * time.Second):
		t.Fatal("browser was not opened asynchronously")
	}
	u, _ := url.Parse(link)
	q := u.Query()
	challenge = q.Get("code_challenge")
	if u.Host != "id.twitch.tv" || q.Get("redirect_uri") != "http://localhost:23892/oauth/twitch" || challenge == "" || q.Get("code_challenge_method") != "S256" || !strings.Contains(q.Get("scope"), "channel:read:stream_key") {
		t.Fatal("incorrect fixed callback, scope or challenge")
	}
	cb := chat.Callback{State: q.Get("state"), Code: "fixture-code"}
	if a.Callback("youtube", cb) || a.Callback("twitch", chat.Callback{State: "wrong", Code: "wrong"}) || !a.Callback("twitch", cb) || a.Callback("twitch", cb) {
		t.Fatal("accepted an invalid or replayed callback")
	}
	if !waitSetup(t, a, "twitch", "done").IngestSaved || a.store.Settings().Get("twitch").Enabled || !a.store.Temporary("twitch/streamKey") {
		t.Fatal("incorrect setup result or output activation")
	}
	public, _ := json.Marshal([]any{a.Form(), a.Status(), a.Diagnostics()})
	if strings.Contains(string(public), key) || strings.Contains(string(public), access) {
		t.Fatal("credentials in public status")
	}
	<-reconnections
	// The settings dialog saves its permission checkbox before beginning a
	// new setup. Both directions must preserve the current grant and chat.
	for _, enable := range []bool{false, true} {
		form := a.Form()
		for i := range form.Targets {
			if form.Targets[i].ID == "twitch" {
				form.Targets[i].IngestAccess = enable
			}
		}
		if err := a.Configure(form); err != nil {
			t.Fatal(err)
		}
		stored, _ := a.store.Get("twitch/token")
		if !strings.Contains(stored, access) || a.Status()["chats"].(map[string]State)["twitch"].State != "CONNECTED" {
			t.Fatal("saving the stream-key permission discarded the grant or active chat")
		}
	}
	// The old chat returns after both a successful and failed ingest-only request.
	if err := a.beginSetup(profile, "twitch", nil, true, false, true, provider); err != nil {
		t.Fatal(err)
	}
	waitSetup(t, a, "twitch", "done")
	if tokens != 1 || len(links) != 0 {
		t.Fatal("existing credentials were not reused")
	}
	select {
	case <-reconnections:
	case <-time.After(time.Second):
		t.Fatal("successful ingest-only setup disconnected chat")
	}
	provider.ingest = func(context.Context, chat.Config) (string, string, string, error) { return "", "", "", chat.ErrAction }
	if err := a.beginSetup(profile, "twitch", nil, true, false, true, provider); err != nil {
		t.Fatal(err)
	}
	if waitSetup(t, a, "twitch", "error").IngestSaved {
		t.Fatal("failed request claims it stored a key")
	}
	select {
	case <-reconnections:
	case <-time.After(time.Second):
		t.Fatal("failed ingest-only setup disconnected chat")
	}
	if err := a.Chat(profile, "twitch", "disconnect", true); err != nil {
		t.Fatal(err)
	}
}

func TestConfigureRejectsStaleRoomSnapshot(t *testing.T) {
	a, _ := setupApp(t, "twitch", nil)
	stale := a.Form()
	fresh := a.Form()
	for i := range fresh.Targets {
		if fresh.Targets[i].ID == "twitch" {
			fresh.Targets[i].Room = "second_tab"
		}
	}
	if err := a.Configure(fresh); err != nil {
		t.Fatal(err)
	}
	stale.Port++
	if err := a.Configure(stale); err == nil || a.store.Settings().Get("twitch").Room != "second_tab" || a.store.Settings().Port == stale.Port {
		t.Fatal("stale settings overwrote another tab's room")
	}
	fresh = a.Form()
	delete(fresh.ExpectedRooms, "youtube")
	if err := a.Configure(fresh); err == nil {
		t.Fatal("accepted partial room preconditions")
	}
	fresh.ExpectedRooms = nil
	if err := a.Configure(fresh); err != nil {
		t.Fatal("legacy form was rejected", err)
	}
}

func TestConfigureWithdrawingIngestCancelsLateKey(t *testing.T) {
	a, profile := setupApp(t, "youtube", nil)
	if err := a.store.Update(nil, map[string]string{"youtube/token": "fixture"}, true); err != nil {
		t.Fatal(err)
	}
	update := func(enabled bool) {
		t.Helper()
		f := a.Form()
		for i := range f.Targets {
			if f.Targets[i].ID == "youtube" {
				f.Targets[i].IngestAccess = enabled
			}
		}
		if err := a.Configure(f); err != nil {
			t.Fatal(err)
		}
	}
	update(true)
	fetching := make(chan struct{})
	provider := setupProviders["youtube"]
	provider.ingest = func(ctx context.Context, _ chat.Config) (string, string, string, error) {
		close(fetching)
		<-ctx.Done()
		return "rtmps://a.rtmps.youtube.com/live2", "late-key", "aaaaaaaaaaa", nil
	}
	if err := a.beginSetup(profile, "youtube", nil, true, false, true, provider); err != nil {
		t.Fatal(err)
	}
	<-fetching
	update(false)
	status := waitSetup(t, a, "youtube", "error")
	if status.IngestSaved || a.store.Has("youtube/streamKey") || a.store.Settings().Get("youtube").IngestAccess || !a.store.Has("youtube/token") {
		t.Fatal("late key re-enabled withdrawn permission or discarded the chat grant")
	}
}

func TestSetupScopeUpgradeAndRoomBinding(t *testing.T) {
	a, profile := setupApp(t, "twitch", func(string) error { return nil })
	if err := a.BeginRoomSetup(profile, "twitch", "stale", true, false, true); err == nil {
		t.Fatal("stale room accepted")
	}
	if got := a.Status()["rooms"].(map[string]string)["twitch"]; got != "" {
		t.Fatal("unexpected room")
	}
	if err := a.store.Update(nil, map[string]string{"twitch/token": "old-read-only"}, true); err != nil {
		t.Fatal(err)
	}
	provider := setupProviders["twitch"]
	var authorizations, fetches atomic.Int32
	provider.authorize = func(_ context.Context, c chat.Config, _ string, _ func(string) error, _ <-chan chat.Callback) error {
		authorizations.Add(1)
		if !c.IngestAccess || c.Secret("token") != "old-read-only" {
			t.Error("unexpected scope change")
		}
		return c.Save("token", "upgraded")
	}
	provider.ingest = func(_ context.Context, c chat.Config) (string, string, string, error) {
		fetches.Add(1)
		if c.Secret("token") != "upgraded" {
			return "", "", "", twitch.ErrMissingScope
		}
		return "rtmps://fixture.live-video.net/app", "synthetic-key", "", nil
	}
	empty := ""
	if err := a.beginSetup(profile, "twitch", &empty, true, false, true, provider); err != nil {
		t.Fatal(err)
	}
	if !waitSetup(t, a, "twitch", "done").IngestSaved || fetches.Load() != 2 || authorizations.Load() != 1 {
		t.Fatal("scope was not upgraded once before retry")
	}
	if state := a.Status()["chats"].(map[string]State)["twitch"].State; state != "DISCONNECTED" {
		t.Fatal("ingest-only created a chat")
	}
}

func TestSetupDeniedOrReplacedCannotWrite(t *testing.T) {
	links := make(chan string, 1)
	a, profile := setupApp(t, "twitch", func(link string) error { links <- link; return nil })
	if err := a.BeginSetup(profile, "twitch", true, true, true); err != nil {
		t.Fatal(err)
	}
	u, _ := url.Parse(<-links)
	cb := chat.Callback{State: u.Query().Get("state")}
	if !a.Callback("twitch", cb) || waitSetup(t, a, "twitch", "error").IngestSaved || a.store.Has("twitch/token") || a.store.Has("twitch/streamKey") {
		t.Fatal("denial was not terminal")
	}
	if err := a.BeginSetup(profile, "twitch", true, true, true); err != nil {
		t.Fatal(err)
	}
	u, _ = url.Parse(<-links)
	cb.State = u.Query().Get("state")
	if err := a.Session(false); err != nil || a.Callback("twitch", cb) {
		t.Fatal("stopped setup retained its callback")
	}
	if _, ok := a.Status()["setups"].(map[string]SetupStatus)["twitch"]; ok {
		t.Fatal("stale stopped task in status")
	}
}

func TestSwitchWhileSetupCommitting(t *testing.T) {
	a, profile := setupApp(t, "youtube", nil)
	if err := a.store.Update(nil, map[string]string{"youtube/token": "fixture-only"}, true); err != nil {
		t.Fatal(err)
	}
	next, err := a.CreateProfile("alternate", nil)
	if err != nil {
		t.Fatal(err)
	}
	fetching := make(chan struct{})
	provider := setupProviders["youtube"]
	provider.ingest = func(ctx context.Context, c chat.Config) (string, string, string, error) {
		close(fetching)
		<-ctx.Done()
		// Even if a provider returns a late successful reply, the old worker
		// must not wait behind the profile switch that is joining it.
		return "rtmps://a.rtmps.youtube.com/live2", "fixture-key", "aaaaaaaaaaa", nil
	}
	if err = a.beginSetup(profile, "youtube", nil, true, false, true, provider); err != nil {
		t.Fatal(err)
	}
	<-fetching
	switched := make(chan error, 1)
	go func() { switched <- a.SelectProfile(next.ID) }()
	select {
	case err = <-switched:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(time.Second):
		t.Fatal("profile switch deadlocked waiting for setup commit")
	}
	if a.store.Has("youtube/streamKey") || a.store.Has("youtube/token") || len(a.Status()["setups"].(map[string]SetupStatus)) != 0 {
		t.Fatal("state or credentials crossed profiles")
	}
	if err = a.SelectProfile(profile); err != nil || a.store.Has("youtube/streamKey") {
		t.Fatal("late canceled reply reached its old profile")
	}
}

package app

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/chat"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/media"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/platform/oauth"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/platform/twitch"
)

func TestReplacingGrantCannotReuseOldChannelOnFailedFetch(t *testing.T) {
	for _, mode := range []string{"denied", "cancel", "new grant", "client changed", "token refresh"} {
		t.Run(mode, func(t *testing.T) {
			a, profile := setupApp(t, "twitch", func(string) error { return nil })
			if err := a.store.Update(nil, map[string]string{"twitch/token": "previous"}, true); err != nil {
				t.Fatal(err)
			}
			if err := a.saveSetupIngest(t.Context(), profile, "twitch", "rtmps://example.live-video.net/app", "previous-key", "oldroom", true); err != nil {
				t.Fatal(err)
			}
			if err := a.Target("twitch", true); err != nil {
				t.Fatal(err)
			}
			stale := a.Form()
			if mode == "token refresh" {
				c := a.credentials(t.Context(), a.store.Settings().Get("twitch"), true)
				if err := c.Save("token", "refreshed"); err != nil {
					t.Fatal(err)
				}
				if len(a.store.OAuthIngestFields("twitch")) != 2 || !a.store.Has("twitch/streamKey") || !a.store.Settings().Get("twitch").Enabled {
					t.Fatal("normal refresh dropped current destination")
				}
				if a.Form().Revision != stale.Revision || a.Configure(stale) != nil {
					t.Fatal("a routine refresh invalidated an open form")
				}
				return
			}
			staged := make(chan struct{})
			provider := setupProviders["twitch"]
			provider.ingest = func(_ context.Context, c chat.Config) (string, string, string, error) {
				if c.Secret("token") == "previous" {
					return "", "", "", twitch.ErrMissingScope
				}
				return "", "", "", errors.New("new channel is offline")
			}
			provider.authorize = func(ctx context.Context, c chat.Config, _ string, _ func(string) error, _ <-chan chat.Callback) error {
				if err := c.Save("token", "replacement"); err != nil {
					return err
				}
				close(staged)
				switch mode {
				case "denied":
					return chat.ErrAction
				case "cancel", "client changed":
					<-ctx.Done()
				}
				return nil
			}
			if err := a.beginSetup(profile, "twitch", nil, true, false, true, provider); err != nil {
				t.Fatal(err)
			}
			select {
			case <-staged:
			case <-time.After(2 * time.Second):
				t.Fatal("no grant")
			}
			switch mode {
			case "cancel":
				if err := a.Chat(profile, "twitch", "disconnect", true); err != nil {
					t.Fatal(err)
				}
			case "client changed":
				f := a.Form()
				f.SessionOnly = true
				for i := range f.Targets {
					if f.Targets[i].ID == "twitch" {
						f.Targets[i].ClientID = "new-app"
					}
				}
				if err := a.Configure(f); err != nil {
					t.Fatal(err)
				}
			default:
				waitSetup(t, a, "twitch", "error")
			}
			keep := mode == "cancel" || mode == "denied"
			token, _ := a.store.Get("twitch/token")
			if keep && token != "previous" || mode == "new grant" && token != "replacement" || mode == "client changed" && token != "" {
				t.Fatal("wrong token committed")
			}
			if a.store.Has("twitch/streamKey") != keep || a.store.Has("twitch/ingestURL") != keep || a.store.Settings().Get("twitch").Enabled != keep {
				t.Fatal("unexpected destination reuse")
			}
			if !keep && a.Configure(stale) == nil {
				t.Fatal("stale form could re-enable an old destination")
			}
		})
	}
}

func TestStaleWindowCannotReplaceCredentialsOrArmChangedOutput(t *testing.T) {
	a, profile := setupApp(t, "twitch", nil)
	if err := a.adoptIngest(a.store.Settings().Get("twitch"), "rtmps://example.live-video.net/app", "first", true); err != nil {
		t.Fatal(err)
	}
	if err := a.Target("twitch", true); err != nil {
		t.Fatal(err)
	}
	stale := a.Form()
	if err := a.adoptIngest(a.store.Settings().Get("twitch"), "rtmps://example.live-video.net/app", "second", true); err != nil {
		t.Fatal(err)
	}
	fresh := a.Form()
	if fresh.Revision == "" || stale.Revision == fresh.Revision {
		t.Fatal("configuration revision did not change")
	}
	for i, target := range stale.Targets {
		changed := target.SecretRevision != fresh.Targets[i].SecretRevision
		if changed != (target.ID == "twitch") {
			t.Fatal("unexpected field generation", target.ID)
		}
	}
	revision := stale.Revision
	reject := func(err error) {
		t.Helper()
		if err == nil || !strings.Contains(err.Error(), "设置已更新") {
			t.Fatal("did not reject a stale action", err)
		}
	}
	reject(a.Configure(stale))
	reject(a.ChatAt(profile, revision, "twitch", "revoke", true))
	reject(a.ChatAt(profile, revision, "twitch", "begin", true))
	reject(a.BeginRoomSetupAt(profile, revision, "twitch", "", true, true, true))
	reject(a.FetchIngestAt(t.Context(), profile, revision, "twitch", "", true))
	reject(a.ClearSecretsAt(profile, revision, "twitch"))
	reject(a.TargetAt(profile, revision, "twitch", true))
	reject(a.SessionAt(profile, revision, true))
	key, changed, err := a.RotateAt(profile, revision, true)
	reject(err)
	if key != "" || changed != "" || a.store.Revision() != fresh.Revision || !a.store.Settings().Get("twitch").Enabled {
		t.Fatal("stale action modified settings")
	}
	if val, err := a.store.Get("twitch/streamKey"); err != nil || val != "second" {
		t.Fatal("active credential changed")
	}
	if a.TargetAt("different", revision, "twitch", false) == nil || a.TargetAt(profile, revision, "twitch", false) != nil || a.SessionAt(profile, revision, false) != nil {
		t.Fatal("stop should work for the same profile")
	}
	key, changed, err = a.RotateAt(profile, a.store.Revision(), true)
	if err != nil || key == "" || changed == "" || changed != a.Form().OBSRevision || changed != a.store.Revision() {
		t.Fatal("wrong key acknowledgement")
	}
}

func TestRevokeTwitchRefreshRemainsSessionOnly(t *testing.T) {
	a, profile := setupApp(t, "twitch", nil)
	const expired = `{"access_token":"old","refresh_token":"refresh","expiry":"2001-01-01T00:00:00Z"}`
	if err := a.store.Update(nil, map[string]string{"twitch/token": expired}, true); err != nil {
		t.Fatal(err)
	}
	original := oauth.HTTP
	defer func() {
		a.stopJob("twitch")
		oauth.HTTP = original
	}()
	revoked := make(chan bool, 1)
	oauth.HTTP = &http.Client{Transport: setupTransport(func(r *http.Request) (*http.Response, error) {
		reply := func(code int, body string) *http.Response {
			return &http.Response{StatusCode: code, Header: http.Header{"Content-Type": {"application/json"}}, Body: io.NopCloser(strings.NewReader(body))}
		}
		if r.URL.Host != "id.twitch.tv" || r.ParseForm() != nil || r.Form.Get("client_id") != "fixture-client" {
			t.Error("unexpected request")
		}
		if r.URL.Path == "/oauth2/token" && r.Form.Get("refresh_token") == "refresh" {
			return reply(200, `{"access_token":"renewed","refresh_token":"updated","expires_in":3600}`), nil
		}
		revoked <- r.URL.Path == "/oauth2/revoke" && r.Form.Get("token") == "renewed" && a.store.Temporary("twitch/token")
		return reply(503, ""), nil
	})}
	if err := a.Chat(profile, "twitch", "revoke", false); err != nil {
		t.Fatal(err)
	}
	select {
	case ok := <-revoked:
		if !ok {
			t.Fatal("token was not refreshed in memory for revocation")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("missing revoke request")
	}
}

func TestRevokeClearsOnlyFetchedValuesAndBlocksRefetch(t *testing.T) {
	for _, tt := range []struct {
		label                      string
		manualURL, manualKey, fail bool
	}{
		{"automatic", false, false, false}, {"manual key", false, true, false}, {"manual URL", true, false, false},
		{"fully manual", true, true, false}, {"provider unavailable", false, false, true},
	} {
		t.Run(tt.label, func(t *testing.T) {
			a, profile := setupApp(t, "youtube", nil)
			const autoURL = "rtmps://a.rtmps.youtube.com/live2"
			const autoKey = "fixture-auto-key"
			const manualURL = "rtmps://b.rtmps.youtube.com/live2"
			const manualKey = "fixture-manual-key"
			const secret = `{"access_token":"secret-access","refresh_token":"secret-refresh"}`
			if err := a.store.Update(nil, map[string]string{"youtube/token": secret, "twitch/token": "protected"}, true); err != nil {
				t.Fatal(err)
			}
			if err := a.saveSetupIngest(t.Context(), profile, "youtube", autoURL, autoKey, "abcdefghijk", true); err != nil {
				t.Fatal(err)
			}
			if err := a.adoptIngest(a.store.Settings().Get("twitch"), "rtmps://example.live-video.net/app", "protected-twitch", true); err != nil {
				t.Fatal(err)
			}
			form := a.Form()
			form.SessionOnly = true
			for i := range form.Targets {
				x := &form.Targets[i]
				if x.ID == "youtube" {
					if len(x.OAuthIngest) != 2 {
						t.Fatal("missing origin in settings")
					}
					x.Secrets = map[string]string{}
					if tt.manualURL {
						x.Secrets["ingestURL"] = manualURL
					}
					if tt.manualKey {
						x.Secrets["streamKey"] = manualKey
					}
					// A client-supplied origin must be ignored.
					x.OAuthIngest = nil
				}
			}
			if err := a.Configure(form); err != nil {
				t.Fatal(err)
			}
			if err := a.Target("youtube", true); err != nil {
				t.Fatal(err)
			}
			if err := a.Target("twitch", true); err != nil {
				t.Fatal(err)
			}
			for _, source := range []string{"youtube", "twitch"} {
				a.Events.Publish(chat.Event{Platform: source, Kind: "text", Text: "message"})
			}
			started := make(chan struct{})
			finish := make(chan struct{})
			old := oauth.HTTP
			oauth.HTTP = &http.Client{Transport: setupTransport(func(r *http.Request) (*http.Response, error) {
				if r.URL.Host != "oauth2.googleapis.com" || r.URL.Path != "/revoke" || r.ParseForm() != nil || r.Form.Get("token") != "secret-refresh" {
					t.Error("wrong revocation request")
				}
				close(started)
				select {
				case <-r.Context().Done():
					return nil, r.Context().Err()
				case <-finish:
				}
				code := 200
				if tt.fail {
					code = 503
				}
				return &http.Response{StatusCode: code, Body: io.NopCloser(strings.NewReader("secret-access"))}, nil
			})}
			defer func() { a.stopJob("youtube"); oauth.HTTP = old }()
			if err := a.Chat(profile, "youtube", "revoke", false); err != nil {
				t.Fatal(err)
			}
			select {
			case <-started:
			case <-time.After(2 * time.Second):
				t.Fatal("no revoke request")
			}
			if err := a.FetchIngest(t.Context(), profile, "youtube", "", true); err == nil || !strings.Contains(err.Error(), "等待当前授权") {
				t.Fatal("fetch during revoke")
			}
			if len(a.Events.Snapshot("youtube")) != 0 || len(a.Events.Snapshot("twitch")) != 1 {
				t.Fatal("wrong history cleared")
			}
			if len(a.store.OAuthIngestFields("youtube")) != 0 || len(a.store.OAuthIngestFields("twitch")) != 2 {
				t.Fatal("wrong provenance cleared")
			}
			target := a.store.Settings().Get("youtube")
			keep := tt.manualURL && tt.manualKey
			if target.Enabled != keep || target.IngestAccess || !a.store.Settings().Get("twitch").Enabled {
				t.Fatal("unexpected target state")
			}
			if a.store.Has("youtube/ingestURL") != tt.manualURL || a.store.Has("youtube/streamKey") != tt.manualKey || !a.store.Has("twitch/token") {
				t.Fatal("wrong credential removed")
			}
			for key, want := range map[string]string{"youtube/streamKey": manualKey, "youtube/ingestURL": manualURL, "twitch/streamKey": "protected-twitch"} {
				if a.store.Has(key) {
					if got, err := a.store.Get(key); err != nil || got != want {
						t.Fatal("manual or unrelated value changed")
					}
				}
			}
			status := a.Status()["outputs"].(map[string]media.TargetStatus)
			if (status["youtube"].State == "DISABLED") == keep || status["twitch"].State == "DISABLED" {
				t.Fatal("wrong engine target stopped")
			}
			close(finish)
			done := time.Now().Add(2 * time.Second)
			for {
				a.mu.Lock()
				pending := a.jobs["youtube"] != nil
				state := a.states["youtube"]
				a.mu.Unlock()
				if !pending {
					if tt.fail != (state.State == "ACTION_REQUIRED") || a.store.Has("youtube/token") != tt.fail {
						t.Fatalf("status=%+v", state)
					}
					if !tt.fail && state.Detail != "授权已撤销" {
						t.Fatal(state)
					}
					break
				}
				if time.Now().After(done) {
					t.Fatal("timeout")
				}
				time.Sleep(time.Millisecond)
			}
			report, _ := json.Marshal([]any{a.Form(), a.Status()})
			for _, v := range []string{"secret-access", "secret-refresh", autoKey, manualKey, "protected-twitch"} {
				if strings.Contains(string(report), v) {
					t.Fatal("credential leak")
				}
			}
		})
	}
}

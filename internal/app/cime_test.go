package app

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"
)

type ciFixture struct {
	*fakeTwitGrant
	calls, revoke int
	reject        bool
}

func (g *ciFixture) Ingest(ctx context.Context) (string, string, error) {
	g.calls++
	return "", "private-cime-key", nil
}
func (g *ciFixture) Revoke(ctx context.Context, secret string) error {
	g.revoke++
	if secret != "private-cime-secret" || g.reject {
		return errors.New("provider rejected")
	}
	return nil
}

func TestCiMeOutputAndRevoke(t *testing.T) {
	a := testTwit(t, &fakeTwitGrant{expires: time.Now().Add(time.Hour)})
	choice := &ProtocolChoice{Revision: a.store.Revision(), Platform: ciID, Room: "chan", Expected: "web", Mode: "official"}
	r, err := a.ConnectSelectedRoom(t.Context(), "default", "https://ci.me/@chan/live", true, false, choice)
	if err != nil || r.Next != "credentials" {
		t.Fatal(r, err)
	}
	if err = a.SetProtocol("default", ProtocolEdit{Revision: a.store.Revision(), Platform: ciID, Room: "chan", Expected: "official", Mode: "official", Account: "fixture", Credential: "private-cime-secret", SessionOnly: true}); err != nil {
		t.Fatal(err)
	}
	grant := &ciFixture{fakeTwitGrant: &fakeTwitGrant{expires: time.Now().Add(time.Hour)}}
	a.op.Lock()
	err = a.authorizeCreator(ciID, "default", "chan", "fixture", func(context.Context, *job) (creatorIdentity, error) { return grant, nil })
	a.op.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	waitForTwit(t, func() bool { return len(a.Events.Snapshot(ciID)) == 1 })
	state := func() CreatorStatus { return a.Status()[ciID].(CreatorStatus) }
	run := func(action, server string) error {
		return a.CreatorAction(t.Context(), ciID, "default", "", CreatorCommand{Action: action, Room: "chan", Revision: state().Revision, Server: server})
	}
	const server = "rtmps://ingest.ci.me/live"
	stale := CreatorCommand{Action: "revoke", Room: "chan", Revision: state().Revision}
	for _, wrong := range []string{"", "rtmps://example.invalid/app", "rtmps://ingest.ci.me/live/accidental-key"} {
		if err := run("fetch", wrong); err == nil || grant.calls != 0 {
			t.Fatal("fetched a key before checking server")
		}
	}
	if err := run("fetch", server); err != nil || grant.calls != 1 || !state().Ready || state().Plain || state().Enabled || state().PublicServer != "rtmps://ingest.ci.me" {
		t.Fatal("key fetch enabled output or lost server", err, state())
	}
	if err := a.CreatorAction(t.Context(), ciID, "default", "", stale); err == nil || grant.revoke != 0 {
		t.Fatal("accepted a stale revoke command")
	}
	if err := run("start", ""); err != nil || !state().Enabled {
		t.Fatal("start", err)
	}
	if err := run("revoke", ""); err == nil || grant.revoke != 0 {
		t.Fatal("revoked while publishing")
	}
	for _, data := range []any{a.Status(), a.Diagnostics(), a.store.Settings()} {
		raw, err := json.Marshal(data)
		if err != nil || strings.Contains(string(raw), "private-cime") {
			t.Fatal("published secret")
		}
	}
	if err := run("stop", ""); err != nil || state().Enabled {
		t.Fatal("stop", err)
	}
	if err := run("fetch", "rtmp://ingest.ci.me/live"); err != nil || !state().Plain {
		t.Fatal("missing unsafe transport warning")
	}
	if err := run("start", ""); err == nil || state().Enabled {
		t.Fatal("sent without plaintext consent")
	}
	grant.reject = true
	if err := run("revoke", ""); err == nil || !state().Ready || grant.revoke != 1 {
		t.Fatal("failed remote revoke misreported as success")
	}
	grant.reject = false
	if err := run("revoke", ""); err != nil || grant.revoke != 2 || state() != (CreatorStatus{}) || len(a.Events.Snapshot(ciID)) != 0 {
		t.Fatal("revoke", err, state())
	}
	if _, ok := a.engine.Status().Targets[ciID]; ok {
		t.Error("target survived revocation")
	}
	if len(a.Events.Snapshot(twitID)) != 1 {
		t.Error("unrelated grant disturbed")
	}
}

package app

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"
)

type vkFixture struct {
	*fakeTwitGrant
	withKey bool
	calls   int
}

func (g *vkFixture) CanReadKey() bool { return g.withKey }
func (g *vkFixture) Ingest(ctx context.Context) (string, string, error) {
	g.calls++
	return "rtmp://ingest.live.vkvideo.ru/private-path", "private-key", nil
}

func TestVKCreatorConsentAndRoomIsolation(t *testing.T) {
	a := testTwit(t, nil)
	room, err := a.ConnectRoom(t.Context(), "default", "https://vkplay.live/Chan", true)
	if err != nil || room.Next != "credentials" || room.Room.Room != "chan" {
		t.Fatal(room, err)
	}
	edit := ProtocolEdit{Revision: a.store.Revision(), Platform: vkID, Room: "chan", Expected: "official", Mode: "official", Account: "fixture", SessionOnly: true}
	for _, bad := range []string{"private-client-secret", "access-token"} {
		edit.Credential = bad
		if a.SetProtocol("default", edit) == nil || a.store.Has("vklive/account") || a.store.Has("vklive/credential") {
			t.Fatal("accepted a secret")
		}
	}
	edit.Credential = ""
	if err = a.SetProtocol("default", edit); err != nil || a.store.Has("vklive/credential") || !a.extraReady(a.store.Settings())[vkID] {
		t.Fatal("client ID alone must be enough", err)
	}
	state := func() CreatorStatus { return a.Status()[vkID].(CreatorStatus) }
	run := func(action string, plain bool) error {
		return a.CreatorAction(t.Context(), vkID, "default", "", CreatorCommand{Action: action, Room: "chan", Revision: state().Revision, AllowPlain: plain})
	}
	for _, withKey := range []bool{false, true} {
		grant := &vkFixture{fakeTwitGrant: &fakeTwitGrant{expires: time.Now().Add(time.Hour)}, withKey: withKey}
		a.op.Lock()
		err = a.authorizeCreator(vkID, "default", "chan", "fixture", func(context.Context, *job) (creatorIdentity, error) { return grant, nil })
		a.op.Unlock()
		if err != nil {
			t.Fatal(err)
		}
		waitForTwit(t, func() bool { return len(a.Events.Snapshot(vkID)) == 1 })
		if state().CanReadKey != withKey {
			t.Fatal("incorrect privilege")
		}
		if !withKey {
			if run("fetch", false) == nil || grant.calls != 0 || run("start", true) == nil {
				t.Fatal("chat-only grant accessed stream key")
			}
		} else {
			if err = run("fetch", false); err != nil || grant.calls != 1 || state().PublicServer != "rtmp://ingest.live.vkvideo.ru" || !state().Plain || state().Enabled || !state().Ready {
				t.Fatal("fetch", err, state())
			}
			if run("start", false) == nil || run("start", true) != nil || !state().Enabled {
				t.Fatal("missing plaintext consent")
			}
			if _, err = a.ConnectRoom(t.Context(), "default", "https://live.vkvideo.ru/other", true); err == nil {
				t.Fatal("retargeted an active output")
			}
			b, err := json.Marshal(a.Status())
			if err != nil || strings.Contains(string(b), "private-") {
				t.Fatal("exposed ingest path or key")
			}
			if err = run("stop", false); err != nil {
				t.Fatal(err)
			}
		}
		if err = run("forget", false); err != nil || state().Revision != "" || len(a.Events.Snapshot(vkID)) != 0 {
			t.Fatal("forgot grant", err)
		}
	}
}

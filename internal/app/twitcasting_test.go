package app

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/chat"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/config"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/media"
)

type fakeTwitGrant struct {
	ready       chan struct{}
	wait        chan struct{}
	expires     time.Time
	readError   chan error
	ingestError error
}

func (g *fakeTwitGrant) ExpiresAt() time.Time { return g.expires }
func (g *fakeTwitGrant) Ingest(ctx context.Context) (string, string, error) {
	if g.ready != nil {
		close(g.ready)
		select {
		case <-ctx.Done():
			return "", "", ctx.Err()
		case <-g.wait:
		}
	}
	if g.ingestError != nil {
		return "", "", g.ingestError
	}
	return "rtmp://rtmp02.twitcasting.tv/publish_tool/chan?user=chan&key=private-signature", "private-stream", nil
}
func (g *fakeTwitGrant) Read(ctx context.Context, c chat.Config, emit func(chat.Event), report func(string, string)) error {
	if c.Room != "chan" || c.ClientID != "fixture" {
		return chat.ErrAction
	}
	report("CONNECTED", "")
	emit(chat.Event{RoomID: c.Room, Kind: "gift", EventID: "g1", Text: "test"})
	select {
	case err := <-g.readError:
		return err
	case <-ctx.Done():
		return ctx.Err()
	}
}

func testTwit(t *testing.T, grant *fakeTwitGrant) *App {
	t.Helper()
	store, err := config.Open(t.TempDir(), false)
	if err != nil {
		t.Fatal(err)
	}
	a := New(store, func(string) error { return nil })
	t.Cleanup(a.Close)
	if _, err = a.ConnectRoom(t.Context(), "default", "https://twitcasting.tv/chan", true); err != nil {
		t.Fatal(err)
	}
	if err = a.SetProtocol("default", ProtocolEdit{Revision: a.store.Revision(), Platform: twitID, Room: "chan", Expected: "browser", Mode: "official", Account: "fixture", Credential: "private-credential", SessionOnly: true}); err != nil {
		t.Fatal(err)
	}
	if grant != nil {
		a.op.Lock()
		err = a.authorizeCreator(twitID, "default", "chan", "fixture", func(context.Context, *job) (creatorIdentity, error) { return grant, nil })
		a.op.Unlock()
		if err != nil {
			t.Fatal(err)
		}
		waitForTwit(t, func() bool { return len(a.Events.Snapshot(twitID)) == 1 })
	}
	return a
}

func waitForTwit(t *testing.T, ready func() bool) {
	t.Helper()
	until := time.Now().Add(4 * time.Second)
	for !ready() {
		if time.Now().After(until) {
			t.Fatal("TwitCasting state timeout")
		}
		time.Sleep(time.Millisecond)
	}
}

func TestTwitCreatorTemporaryTarget(t *testing.T) {
	g := &fakeTwitGrant{expires: time.Now().Add(time.Hour)}
	a := testTwit(t, g)
	status := func() CreatorStatus { return a.Status()[twitID].(CreatorStatus) }
	command := func(action string, plain bool) error {
		return a.CreatorAction(t.Context(), twitID, "default", "", CreatorCommand{Action: action, Room: "chan", Revision: status().Revision, AllowPlain: plain})
	}
	started := status()
	if started.Ready || started.Enabled || started.Revision == "" || started.Expires == 0 || a.Events.Snapshot(twitID)[0].Protocol != "official" {
		t.Fatal("grant enabled a target or lost provenance")
	}
	if command("start", true) == nil {
		t.Fatal("started without a key")
	}
	if err := command("fetch", false); err != nil {
		t.Fatal(err)
	}
	if !status().Ready || status().Enabled || !status().Plain {
		t.Fatal("did not preserve separate ingest consent")
	}
	if command("start", false) == nil {
		t.Fatal("enabled cleartext output without acknowledgement")
	}
	for _, cmd := range []CreatorCommand{
		{Action: "start", Room: "chan", Revision: started.Revision, AllowPlain: true},
		{Action: "start", Room: "other", Revision: status().Revision, AllowPlain: true},
		{Action: "forget", Room: "chan", Revision: ""},
	} {
		if a.CreatorAction(t.Context(), twitID, "default", "", cmd) == nil {
			t.Fatal("stale or foreign command accepted")
		}
	}
	if err := command("start", true); err != nil {
		t.Fatal(err)
	}
	check := a.Status()["outputs"].(map[string]media.TargetStatus)[twitID]
	if !status().Enabled || !check.PlainRTMP || check.State != "WAITING_FOR_INPUT" || command("fetch", false) != errCreatorStop {
		t.Fatal("wrong live target", check)
	}
	if err := a.SetProtocol("default", ProtocolEdit{Revision: a.store.Revision(), Platform: twitID, Room: "chan", Expected: "official", Mode: "browser"}); err != errCreatorStop {
		t.Fatal("changed live protocol")
	}
	if _, err := a.ConnectRoom(t.Context(), "default", "https://twitcasting.tv/other", true); err != errCreatorStop {
		t.Fatal("moved live room")
	}
	if err := a.ExtraAction("default", twitID, "chan", "remove"); err != errCreatorStop {
		t.Fatal("removed live room")
	}
	if err := a.ExtraAction("default", twitID, "chan", "disconnect"); err != nil || !status().Enabled {
		t.Fatal("disconnect chat stopped output")
	}
	if err := a.ExtraAction("default", twitID, "chan", "connect"); err != nil {
		t.Fatal(err)
	}
	waitForTwit(t, func() bool { return a.Status()["chats"].(map[string]State)[twitID].State == "CONNECTED" })
	raw, _ := json.Marshal([]any{a.Form(), a.Status(), a.Destinations(), a.ExportSettings(), a.Diagnostics()})
	if strings.Contains(string(raw), "private-") || strings.Contains(string(raw), "rtmp02.twitcasting.tv") {
		t.Fatal("signed or private settings exported")
	}
	if err := command("stop", false); err != nil || status().Enabled {
		t.Fatal("could not stop", err)
	}
	if err := command("start", true); err != nil {
		t.Fatal(err)
	}
	if err := command("forget", false); err != nil {
		t.Fatal(err)
	}
	if _, exists := a.Status()["outputs"].(map[string]media.TargetStatus)[twitID]; exists || status().Ready || status().Revision != "" || len(a.Events.Snapshot(twitID)) > 0 || !a.store.Has(twitID+"/account") {
		t.Fatal("forget failed or removed Basic app")
	}
}

func TestTwitDiscardLateFetch(t *testing.T) {
	g := &fakeTwitGrant{expires: time.Now().Add(time.Hour), ready: make(chan struct{}), wait: make(chan struct{})}
	a := testTwit(t, g)
	rev := a.Status()[twitID].(CreatorStatus).Revision
	done := make(chan error, 1)
	go func() {
		done <- a.CreatorAction(t.Context(), twitID, "default", "", CreatorCommand{Action: "fetch", Room: "chan", Revision: rev})
	}()
	select {
	case <-g.ready:
	case <-time.After(3 * time.Second):
		t.Fatal("no ingest request")
	}
	if err := a.CreatorAction(t.Context(), twitID, "default", "", CreatorCommand{Action: "forget", Room: "chan", Revision: rev}); err != nil {
		t.Fatal(err)
	}
	close(g.wait)
	if !errors.Is(<-done, errCreatorChanged) || a.Status()[twitID].(CreatorStatus).Ready {
		t.Fatal("stale response re-enabled output")
	}
}

func TestTwitGrantExpiresOrClearsOnRoomChange(t *testing.T) {
	for _, step := range []string{"expire", "change", "credentials", "profile"} {
		t.Run(step, func(t *testing.T) {
			ttl := time.Hour
			if step == "expire" {
				ttl = 400 * time.Millisecond
			}
			a := testTwit(t, &fakeTwitGrant{expires: time.Now().Add(ttl)})
			var err error
			switch step {
			case "change":
				_, err = a.ConnectSelectedRoom(t.Context(), "default", "https://twitcasting.tv/different", true, false, &ProtocolChoice{Revision: a.store.Revision(), Platform: twitID, Room: "different", Expected: "official", Mode: "browser"})
			case "credentials":
				err = a.SetProtocol("default", ProtocolEdit{Revision: a.store.Revision(), Platform: twitID, Room: "chan", Expected: "official", Mode: "official", Clear: true})
			case "profile":
				p, e := a.CreateProfile("test", nil)
				if e != nil {
					t.Fatal(e)
				}
				err = a.SelectProfile(p.ID)
			}
			if err != nil {
				t.Fatal(err)
			}
			waitForTwit(t, func() bool { return a.Status()[twitID].(CreatorStatus).Revision == "" })
		})
	}
}

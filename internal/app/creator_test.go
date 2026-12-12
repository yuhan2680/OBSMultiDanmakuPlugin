package app

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/chat"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/media"
)

const creatorRoom = "0123456789abcdef0123456789abcdef"

type chzzkFixture struct{ exp time.Time }

func (f chzzkFixture) ExpiresAt() time.Time { return f.exp }
func (f chzzkFixture) Ingest(context.Context) (string, string, error) {
	return media.ChzzkServer, "private-chzzk-key", nil
}
func (f chzzkFixture) Read(ctx context.Context, c chat.Config, emit func(chat.Event), report func(string, string)) error {
	if c.Room != creatorRoom || c.ClientID != "chzzk-fixture" {
		return chat.ErrAction
	}
	report("CONNECTED", "")
	emit(chat.Event{RoomID: c.Room, EventID: "g1", Kind: "gift", Text: "creator"})
	<-ctx.Done()
	return ctx.Err()
}
func TestCreatorRejectedTokenStopsOnlyMatchingSession(t *testing.T) {
	for _, scenario := range []string{"chat", "fetch", "reconnect", "late fetch"} {
		t.Run(scenario, func(t *testing.T) {
			g := &fakeTwitGrant{expires: time.Now().Add(time.Hour), readError: make(chan error, 1)}
			if scenario == "fetch" || scenario == "late fetch" {
				g.ingestError = chat.ErrCreatorInvalid
			}
			if scenario == "late fetch" {
				g.ready, g.wait = make(chan struct{}), make(chan struct{})
			}
			a := testTwit(t, g)
			status := func() CreatorStatus { return a.Status()[twitID].(CreatorStatus) }
			action := func(name string) error {
				return a.CreatorAction(t.Context(), twitID, "default", "", CreatorCommand{Action: name, Room: "chan", Revision: status().Revision, AllowPlain: true})
			}
			switch scenario {
			case "chat", "reconnect":
				if action("fetch") != nil || action("start") != nil || !status().Enabled {
					t.Fatal("output not armed")
				}
				if scenario == "reconnect" {
					if err := a.ExtraAction("default", twitID, "chan", "connect"); err != nil {
						t.Fatal(err)
					}
				}
				g.readError <- chat.ErrCreatorInvalid
			case "fetch":
				if !errors.Is(action("fetch"), chat.ErrCreatorInvalid) {
					t.Fatal("invalid grant hidden")
				}
			case "late fetch":
				done := make(chan error, 1)
				go func() { done <- action("fetch") }()
				select {
				case <-g.ready:
				case <-time.After(4 * time.Second):
					t.Fatal("no ingest request")
				}
				if err := action("forget"); err != nil {
					t.Fatal(err)
				}
				replacement := &fakeTwitGrant{expires: time.Now().Add(time.Hour)}
				a.op.Lock()
				err := a.authorizeCreator(twitID, "default", "chan", "fixture", func(context.Context, *job) (creatorIdentity, error) { return replacement, nil })
				a.op.Unlock()
				if err != nil {
					t.Fatal(err)
				}
				waitForTwit(t, func() bool { return status().Revision != "" })
				close(g.wait)
				if !errors.Is(<-done, chat.ErrCreatorInvalid) {
					t.Fatal("missing grant error")
				}
				if action("fetch") != nil || action("start") != nil || !status().Enabled {
					t.Fatal("stale rejection cleared current authorization")
				}
				return
			}
			waitForTwit(t, func() bool {
				return status().Revision == "" && a.Status()["chats"].(map[string]State)[twitID].State == "ACTION_REQUIRED"
			})
			if _, ok := a.engine.Status().Targets[twitID]; ok || len(a.Events.Snapshot(twitID)) > 0 {
				t.Fatal("revoked output retained")
			}
		})
	}
}

func TestCreatorPlatformsStaySeparate(t *testing.T) {
	a := testTwit(t, &fakeTwitGrant{expires: time.Now().Add(time.Hour)})
	choice := &ProtocolChoice{Revision: a.store.Revision(), Platform: czID, Room: creatorRoom, Expected: "web", Mode: "official"}
	connected, err := a.ConnectSelectedRoom(t.Context(), "default", "https://chzzk.naver.com/live/"+creatorRoom, true, false, choice)
	if err != nil || connected.Next != "credentials" {
		t.Fatal(connected, err)
	}
	if err := a.SetProtocol("default", ProtocolEdit{Revision: a.store.Revision(), Platform: czID, Room: creatorRoom, Expected: "official", Mode: "official", Account: "chzzk-fixture", Credential: "private-cz-app", SessionOnly: true}); err != nil {
		t.Fatal(err)
	}
	a.op.Lock()
	err = a.authorizeCreator(czID, "default", creatorRoom, "chzzk-fixture", func(context.Context, *job) (creatorIdentity, error) {
		return chzzkFixture{time.Now().Add(time.Hour)}, nil
	})
	a.op.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	waitForTwit(t, func() bool { return len(a.Events.Snapshot(czID)) == 1 })
	status := func(p string) CreatorStatus { return a.Status()[p].(CreatorStatus) }
	run := func(p, action string, allowPlain bool) error {
		room := "chan"
		if p == czID {
			room = creatorRoom
		}
		return a.CreatorAction(t.Context(), p, "default", "", CreatorCommand{Action: action, Room: room, Revision: status(p).Revision, AllowPlain: allowPlain})
	}
	for _, platform := range []string{twitID, czID} {
		if err := run(platform, "fetch", false); err != nil {
			t.Fatal(err)
		}
		if !status(platform).Ready || !status(platform).Plain || status(platform).Enabled {
			t.Fatal("unconfirmed enable")
		}
		if run(platform, "start", false) == nil {
			t.Fatal("plaintext not confirmed")
		}
		if err := run(platform, "start", true); err != nil {
			t.Fatal(err)
		}
	}
	if status(twitID).Room != "chan" || status(czID).Room != creatorRoom || status(twitID).PublicServer != "" || status(czID).PublicServer != media.ChzzkServer {
		t.Fatal("wrong server exposure")
	}
	if len(a.Events.Snapshot(twitID)) != 1 || a.Events.Snapshot(czID)[0].Protocol != "official" {
		t.Fatal("overlap")
	}
	for _, v := range []any{a.Status(), a.Diagnostics(), a.ExportSettings()} {
		raw, err := json.Marshal(v)
		if err != nil || strings.Contains(string(raw), "private-") {
			t.Fatal("creator info leaked")
		}
	}
	if err := a.CreatorAction(t.Context(), czID, "default", "", CreatorCommand{Action: "forget", Room: creatorRoom, Revision: status(twitID).Revision}); !errors.Is(err, errCreatorChanged) {
		t.Fatal("foreign revision")
	}
	if err := a.CreatorAction(t.Context(), "twitch", "default", "", CreatorCommand{Action: "forget", Room: "chan", Revision: status(twitID).Revision}); !errors.Is(err, errCreatorChanged) {
		t.Fatal("foreign platform")
	}
	if err := a.SetProtocol("default", ProtocolEdit{Revision: a.store.Revision(), Platform: czID, Room: creatorRoom, Expected: "official", Mode: "browser"}); !errors.Is(err, errCreatorStop) {
		t.Fatal("changed active stream", err)
	}
	if err := run(czID, "forget", false); err != nil {
		t.Fatal(err)
	}
	if status(czID).Ready || !status(twitID).Enabled || len(a.Events.Snapshot(czID)) > 0 || len(a.Events.Snapshot(twitID)) != 1 {
		t.Fatal("revocation affected wrong creator")
	}
	if _, ok := a.engine.Status().Targets[czID]; ok {
		t.Fatal("cleared target still active")
	}
}

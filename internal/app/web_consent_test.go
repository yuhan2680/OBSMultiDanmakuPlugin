package app

import (
	"context"
	"testing"
	"time"

	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/chat"
)

func TestWebConsentIsPerConnection(t *testing.T) {
	for _, test := range []struct{ id, base string }{{"huya", "https://www.huya.com/"}, {"kuaishou", "https://live.kuaishou.com/u/"}, {"twitcasting", "https://twitcasting.tv/"}} {
		t.Run(test.id, func(t *testing.T) { checkWebConsent(t, test.id, test.base) })
	}
}
func checkWebConsent(t *testing.T, id, base string) {
	a := newLocalFixture(t)
	original := sources[id]["web"]
	defer func() { sources[id]["web"] = original }()
	opened := make(chan chat.Config, 4)
	closed := make(chan struct{}, 4)
	sources[id]["web"] = source{run: func(ctx context.Context, c chat.Config, emit func(chat.Event), report func(string, string)) error {
		opened <- c
		report("CONNECTED", "")
		defer func() { closed <- struct{}{} }()
		<-ctx.Done()
		return ctx.Err()
	}}
	link := base + "alice"
	const profile = "default"
	if err := a.store.Update(nil, map[string]string{id + "/account": "https://app.example.org", id + "/credential": "unused-fixture"}, true); err != nil {
		t.Fatal(err)
	}
	old := a.store.Revision()
	choice := ProtocolChoice{Revision: a.store.Revision(), Platform: id, Room: "alice", Expected: "browser", Mode: "web"}
	r, err := a.ConnectSelectedRoom(t.Context(), profile, link, true, false, &choice)
	if err != nil || r.Next != "desktop" || a.store.Settings().ExtraMode(id) != "web" {
		t.Fatal(r, err)
	}
	current := a.store.Revision()
	if a.ConfirmWeb(profile, current, "kick", "alice", true) == nil {
		t.Fatal("grant crossed platforms")
	}
	for _, tc := range []struct {
		profile, rev, room string
		ok                 bool
	}{
		{"stale", current, "alice", true}, {"", current, "alice", true}, {profile, "", "alice", true}, {profile, old, "alice", true},
		{profile, current, "bob", true}, {profile, current, "alice", false},
	} {
		if a.ConfirmWeb(tc.profile, tc.rev, id, tc.room, tc.ok) == nil {
			t.Fatal("unexpected permission", tc)
		}
	}
	if err := a.ExtraAction(profile, id, "alice", "connect"); err != nil || len(opened) > 0 {
		t.Fatal("implicit connection", err)
	}
	if err := a.ConfirmWeb(profile, current, id, "alice", true); err != nil {
		t.Fatal(err)
	}
	select {
	case cfg := <-opened:
		if cfg.Room != "alice" || cfg.Mode != "web" || !cfg.DirectReadApproved || cfg.Secret != nil || cfg.OptionalSecret != nil || cfg.ClientID != "" || cfg.Save != nil || current != a.store.Revision() {
			t.Fatal("wrong binding or credential access")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("not started")
	}
	if err = a.ExtraAction(profile, id, "alice", "disconnect"); err != nil || len(closed) != 1 {
		t.Fatal("could not disconnect", err)
	}
	if r, err = a.ConnectRoom(t.Context(), profile, link, true); err != nil || r.Next != "desktop" || len(opened) != 0 {
		t.Fatal("reused consent on reconnect", r, err)
	}
	if r, err = a.ConnectRoom(t.Context(), profile, base+"bob", true); err != nil || r.Next != "desktop" || a.ConfirmWeb(profile, current, id, "alice", true) == nil || len(opened) != 0 {
		t.Fatal("reused consent after room change", r, err)
	}
	if err = a.SetProtocol(profile, ProtocolEdit{Revision: a.store.Revision(), Platform: id, Room: "bob", Expected: "web", Mode: "browser"}); err != nil {
		t.Fatal(err)
	}
	if a.ConfirmWeb(profile, a.store.Revision(), id, "bob", true) == nil {
		t.Fatal("wrong protocol accepted")
	}
}

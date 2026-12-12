package app

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/chat"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/config"
)

func TestViewerDropNeverReusesConsent(t *testing.T) {
	for _, id := range []string{"huya", "kuaishou", "twitcasting", "live17", "rumble", "picarto", "owncast"} {
		t.Run(id, func(t *testing.T) {
			a := &App{Events: chat.NewBuffer()}
			ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
			defer cancel()
			var calls int
			var state, detail string
			job := source{run: func(context.Context, chat.Config, func(chat.Event), func(string, string)) error {
				calls++
				return errors.New("temporary connection error")
			}}
			a.runChat(ctx, config.Target{ID: id, Mode: "web"}, chat.Config{Mode: "web", DirectReadApproved: true}, job, func(s, d string) {
				state, detail = s, d
				if s == "RETRY_WAIT" {
					cancel()
				}
			})
			if state != "ACTION_REQUIRED" || detail == "" || calls != 1 {
				t.Fatal(id, state, detail, calls)
			}
		})
	}
}

func TestWebConsentIsPerConnection(t *testing.T) {
	for _, test := range []struct{ id, base string }{{"owncast", "https://"}, {"huya", "https://www.huya.com/"}, {"kuaishou", "https://live.kuaishou.com/u/"}, {"live17", "https://17.live/en/live/"}, {"twitcasting", "https://twitcasting.tv/"}, {"rumble", "https://rumble.com/chat/popup/"}, {"picarto", "https://picarto.tv/"}} {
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
	room, other, initial := "alice", "bob", "browser"
	if id == "picarto" {
		initial = "official"
	}
	if id == "rumble" {
		room, other, initial = "36", "37", "official"
	}
	if id == "live17" {
		room, other = "123", "124"
	}
	suffix := ""
	if id == "owncast" {
		room, other, initial, suffix = "one.example.org", "two.example.org", "official", "/embed/chat/readonly"
	}
	link := base + room + suffix
	const profile = "default"
	err := a.store.Update(nil, map[string]string{id + "/account": "https://app.example.org", id + "/credential": "unused-fixture"}, true)
	if id == "live17" || id == "owncast" {
		if err == nil {
			t.Fatal("guest service cannot store credentials")
		}
	} else if err != nil {
		t.Fatal(err)
	}
	old := a.store.Revision()
	choice := ProtocolChoice{Revision: a.store.Revision(), Platform: id, Room: room, Expected: initial, Mode: "web"}
	r, err := a.ConnectSelectedRoom(t.Context(), profile, link, true, false, &choice)
	if err != nil || r.Next != "desktop" || a.store.Settings().ExtraMode(id) != "web" {
		t.Fatal(r, err)
	}
	current := a.store.Revision()
	if a.ConfirmWeb(profile, current, "kick", room, true) == nil {
		t.Fatal("grant crossed platforms")
	}
	for _, tc := range []struct {
		profile, rev, room string
		ok                 bool
	}{
		{"stale", current, room, true}, {"", current, room, true}, {profile, "", room, true}, {profile, old, room, true},
		{profile, current, other, true}, {profile, current, room, false},
	} {
		if a.ConfirmWeb(tc.profile, tc.rev, id, tc.room, tc.ok) == nil {
			t.Fatal("unexpected permission", tc)
		}
	}
	if err := a.ExtraAction(profile, id, room, "connect"); err != nil || len(opened) > 0 {
		t.Fatal("implicit connection", err)
	}
	if err := a.ConfirmWeb(profile, current, id, room, true); err != nil {
		t.Fatal(err)
	}
	select {
	case cfg := <-opened:
		if cfg.Room != room || cfg.Mode != "web" || !cfg.DirectReadApproved || cfg.Secret != nil || cfg.OptionalSecret != nil || cfg.ClientID != "" || cfg.Save != nil || current != a.store.Revision() {
			t.Fatal("wrong binding or credential access")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("not started")
	}
	if err = a.ExtraAction(profile, id, room, "disconnect"); err != nil || len(closed) != 1 {
		t.Fatal("could not disconnect", err)
	}
	if r, err = a.ConnectRoom(t.Context(), profile, link, true); err != nil || r.Next != "desktop" || len(opened) != 0 {
		t.Fatal("reused consent on reconnect", r, err)
	}
	if r, err = a.ConnectRoom(t.Context(), profile, base+other+suffix, true); err != nil || r.Next != "desktop" || a.ConfirmWeb(profile, current, id, room, true) == nil || len(opened) != 0 {
		t.Fatal("reused consent after room change", r, err)
	}
	if err = a.SetProtocol(profile, ProtocolEdit{Revision: a.store.Revision(), Platform: id, Room: other, Expected: "web", Mode: "browser"}); err != nil {
		t.Fatal(err)
	}
	if a.ConfirmWeb(profile, a.store.Revision(), id, other, true) == nil {
		t.Fatal("wrong protocol accepted")
	}
}

package app

import (
	"context"
	"testing"
	"time"

	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/chat"
)

func TestOBS17UsesOneConfirmedDock(t *testing.T) {
	app := newLocalFixture(t)
	original := sources["live17"]["obs17"]
	defer func() { sources["live17"]["obs17"] = original }()
	opened := make(chan chat.Config, 3)
	ended := make(chan struct{}, 3)
	sources["live17"]["obs17"] = source{run: func(ctx context.Context, c chat.Config, emit func(chat.Event), report func(string, string)) error {
		opened <- c
		defer func() { ended <- struct{}{} }()
		report("CONNECTED", "")
		<-ctx.Done()
		return ctx.Err()
	}}
	const link = "https://17.live/ja/live/123"
	ports := chat.DockPorts{HTTP: 53043, Socket: 53044}
	old := app.store.Revision()
	choice := ProtocolChoice{Revision: app.store.Revision(), Platform: "live17", Room: "123", Expected: "browser", Mode: "obs17"}
	r, err := app.ConnectSelectedRoom(t.Context(), "default", link, true, false, &choice)
	if err != nil || r.Next != "desktop" {
		t.Fatal(r, err)
	}
	current := app.store.Revision()
	if app.ExtraAction("default", "live17", "123", "connect") != nil || len(opened) > 0 {
		t.Fatal("implicit connection")
	}
	for _, tc := range []struct {
		profile, rev, room string
		ports              chat.DockPorts
	}{
		{"stale", current, "123", ports}, {"default", old, "123", ports}, {"default", "", "123", ports}, {"default", current, "321", ports},
		{"default", current, "123", chat.DockPorts{HTTP: 50000, Socket: 50000}}, {"default", current, "123", chat.DockPorts{HTTP: 80, Socket: 50000}},
	} {
		if err := app.ConfirmOBS17(tc.profile, tc.rev, tc.room, tc.ports); err == nil {
			t.Fatal("accepted stale or malformed confirmation", tc)
		}
	}
	if err := app.ConfirmOBS17("default", current, "123", ports); err != nil {
		t.Fatal(err)
	}
	select {
	case c := <-opened:
		if c.Room != "123" || c.Mode != "obs17" || c.Dock != ports || c.Secret != nil || c.OptionalSecret != nil || c.ClientID != "" || app.store.Revision() != current {
			t.Fatal("wrong room, persisted ports or unexpected credential access")
		}
	case <-time.After(time.Second):
		t.Fatal("no local reader")
	}
	r, err = app.ConnectRoom(t.Context(), "default", "https://17.live/en/live/456", true)
	if err != nil || r.Next != "desktop" || len(opened) != 0 || len(ended) != 1 || app.ConfirmOBS17("default", current, "123", ports) == nil {
		t.Fatal("old local state reused", r, err)
	}
	if err := app.SetProtocol("default", ProtocolEdit{Revision: app.store.Revision(), Platform: "live17", Room: "456", Expected: "obs17", Mode: "browser"}); err != nil {
		t.Fatal(err)
	}
	if err := app.ConfirmOBS17("default", app.store.Revision(), "456", ports); err == nil {
		t.Fatal("accepted confirmation after mode change")
	}
}

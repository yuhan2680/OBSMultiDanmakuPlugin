package app

import (
	"context"
	"testing"
	"time"

	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/chat"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/config"
)

func TestTwitchRoomChoiceRequiresFreshConsent(t *testing.T) {
	store, err := config.Open(t.TempDir(), false)
	if err != nil {
		t.Fatal(err)
	}
	cfg := store.Settings()
	cfg.Targets[2].Room = "first"
	cfg.Targets[2].ClientID = "fixture-client"
	cfg.Targets[2].IngestAccess = true
	if err := store.Update(&cfg, map[string]string{
		"twitch/token": "fixture-grant", "twitch/streamKey": "fixture-manual",
	}, true); err != nil {
		t.Fatal(err)
	}
	// Keep a running, authorized chat open throughout rejected changes.
	active, stopped := make(chan struct{}), make(chan struct{})
	original := sources["twitch"]["official"]
	defer func() { sources["twitch"]["official"] = original }()
	sources["twitch"]["official"] = source{run: func(ctx context.Context, c chat.Config, emit func(chat.Event), report func(string, string)) error {
		report("CONNECTED", "")
		close(active)
		defer close(stopped)
		<-ctx.Done()
		return ctx.Err()
	}}
	a := New(store, nil)
	defer a.Close()
	if _, err := a.ConnectRoom(t.Context(), "default", "twitch.tv/first", true); err != nil {
		t.Fatal(err)
	}
	select {
	case <-active:
	case <-time.After(2 * time.Second):
		t.Fatal("initial chat did not start")
	}
	connect := func(c ProtocolChoice, web bool) (RoomConnection, error) {
		return a.ConnectSelectedRoom(t.Context(), "default", "https://twitch.tv/Second", true, web, &c)
	}
	rev := store.Revision()
	valid := ProtocolChoice{Platform: "twitch", Room: "second", Mode: "irc", Expected: "official", Revision: rev, Reauthorize: true}
	for _, change := range []func(*ProtocolChoice){
		func(c *ProtocolChoice) { c.Platform = "youtube" },
		func(c *ProtocolChoice) { c.Room = "first" },
		func(c *ProtocolChoice) { c.Mode = "web" },
		func(c *ProtocolChoice) { c.Mode = "" },
		func(c *ProtocolChoice) { c.Expected = "irc" },
		func(c *ProtocolChoice) { c.Revision = "" },
		func(c *ProtocolChoice) { c.Revision = "stale" },
		func(c *ProtocolChoice) { c.Reauthorize = false },
	} {
		bad := valid
		change(&bad)
		if _, err := connect(bad, false); err == nil {
			t.Fatal("unexpectedly accepted", bad)
		}
	}
	if _, err := connect(valid, true); err == nil {
		t.Fatal("accepted conflicting legacy mode")
	}
	if store.Revision() != rev || !store.Has("twitch/token") || store.Settings().Get("twitch").Room != "first" {
		t.Fatal("rejected preview modified current account or room")
	}
	select {
	case <-stopped:
		t.Fatal("rejected preview disconnected chat")
	default:
	}
	result, err := connect(valid, false)
	if err != nil || result.Next != "authorize" || store.Has("twitch/token") {
		t.Fatal("expected new grant", result, err)
	}
	select {
	case <-stopped:
	default:
		t.Fatal("previous chat is still running")
	}
	target := store.Settings().Get("twitch")
	key, err := store.Get("twitch/streamKey")
	if err != nil || key != "fixture-manual" || !target.IngestAccess || target.Enabled || target.Room != "second" || target.Mode != "irc" {
		t.Fatal("chat protocol change affected media or failed to bind new room")
	}
	if _, err := connect(valid, false); err == nil {
		t.Fatal("consent replay accepted")
	}
}

func TestRoomPreviewKeepsSelectedOfficialAndClearsRoomPermission(t *testing.T) {
	store, err := config.Open(t.TempDir(), false)
	if err != nil {
		t.Fatal(err)
	}
	cfg := store.Settings()
	cfg.Targets[1].Mode = "web"
	cfg.Targets[1].Room = "42"
	cfg.Targets[1].DirectReadApproved = true
	if err := store.Update(&cfg, map[string]string{"bilibili/webEndpoint": "wss://fixture.chat.bilibili.com/sub", "bilibili/webToken": "old-room"}, true); err != nil {
		t.Fatal(err)
	}
	a := New(store, nil)
	defer a.Close()
	mode := ProtocolChoice{Platform: "bilibili", Room: "123", Expected: "web", Mode: "official", Revision: store.Revision()}
	res, err := a.ConnectSelectedRoom(t.Context(), "default", "live.bilibili.com/123", true, false, &mode)
	if err != nil || res.Next != "configure" || store.Settings().Get("bilibili").Mode != "official" {
		t.Fatal("explicit official not respected", res, err)
	}
	if store.Settings().Get("bilibili").DirectReadApproved || store.Has("bilibili/webEndpoint") || store.Has("bilibili/webToken") {
		t.Fatal("migrated previous room permission")
	}
	res, err = a.ConnectRoom(t.Context(), "default", "live.bilibili.com/123", true)
	if err != nil || res.Next != "configure" || store.Settings().Get("bilibili").Mode != "official" {
		t.Fatal("saving an incomplete application implicitly switched protocol", res, err)
	}
	mode.Mode, mode.Expected, mode.Revision = "web", "official", store.Revision()
	res, err = a.ConnectSelectedRoom(t.Context(), "default", "live.bilibili.com/123", true, false, &mode)
	if err != nil || res.Next != "configure" || store.Settings().Get("bilibili").DirectReadApproved {
		t.Fatal("web mode skipped permission step", res, err)
	}
}

func TestRoomPreviewChangesDiscoveryOnlyWhenNeeded(t *testing.T) {
	store, err := config.Open(t.TempDir(), false)
	if err != nil {
		t.Fatal(err)
	}
	cfg := store.Settings()
	cfg.Targets[0].AutoLive = true
	cfg.Targets[2].AutoLive = true
	if err := store.Update(&cfg, nil, true); err != nil {
		t.Fatal(err)
	}
	original := sources["youtube"]["web"]
	defer func() { sources["youtube"]["web"] = original }()
	used := make(chan string, 1)
	sources["youtube"]["web"] = source{run: func(ctx context.Context, c chat.Config, emit func(chat.Event), report func(string, string)) error {
		used <- c.Room
		<-ctx.Done()
		return ctx.Err()
	}}
	a := New(store, nil)
	defer a.Close()
	choice := ProtocolChoice{Platform: "youtube", Room: "@example", Expected: "official", Mode: "official", Revision: store.Revision()}
	res, err := a.ConnectSelectedRoom(t.Context(), "default", "youtube.com/@example/live", true, false, &choice)
	if err != nil || res.Next != "choose-web" || store.Revision() != choice.Revision {
		t.Fatal("channel preview modified preferences", res, err)
	}
	choice.Mode = "web"
	res, err = a.ConnectSelectedRoom(t.Context(), "default", res.URL, true, false, &choice)
	if err != nil || res.Next != "connecting" || store.Settings().Get("youtube").AutoLive || !store.Settings().Get("twitch").AutoLive {
		t.Fatal("discovery preference change", res, err)
	}
	select {
	case got := <-used:
		if got != "@example" {
			t.Fatal("wrong channel", got)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("never opened selected YouTube web chat")
	}
	choice = ProtocolChoice{Platform: "twitch", Room: "guest", Expected: "official", Mode: "irc", Revision: store.Revision()}
	res, err = a.ConnectSelectedRoom(t.Context(), "default", "twitch.tv/guest", true, false, &choice)
	if err != nil || res.Next != "configure" || store.Settings().Get("twitch").AutoLive || store.Settings().Get("twitch").DirectReadApproved {
		t.Fatal("anonymous IRC requires a permission check and manual connection", res, err)
	}
}

package app

import (
	"context"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/chat"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/config"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/rooms"
	"testing"
	"time"
)

func TestExtraRoomLifecycle(t *testing.T) {
	for _, s := range rooms.Sites {
		if s.Supports("web") != (sources[s.ID]["web"].run != nil) || s.Browser != (s.DefaultMode() == "browser") || !s.Supports(s.DefaultMode()) {
			t.Fatal(s.ID)
		}
	}
	received := make(chan string, 2)
	real := sources["kick"]["web"]
	defer func() { sources["kick"]["web"] = real }()
	sources["kick"]["web"] = source{run: func(ctx context.Context, c chat.Config, emit func(chat.Event), report func(string, string)) error {
		if c.Secret != nil || c.Save != nil {
			t.Error("inherited account access")
		}
		report("CONNECTED", "")
		emit(chat.Event{RoomID: c.Room, EventID: "1", Text: "message"})
		received <- c.Room
		<-ctx.Done()
		return ctx.Err()
	}}
	store, err := config.Open(t.TempDir(), false)
	if err != nil {
		t.Fatal(err)
	}
	a := New(store, nil)
	defer a.Close()
	for _, room := range []string{"foo", "bar"} {
		result, err := a.ConnectRoom(t.Context(), "default", "https://kick.com/"+room, true)
		if err != nil || result.Next != "connecting" {
			t.Fatal(result, err)
		}
		select {
		case got := <-received:
			if got != room {
				t.Fatal(got)
			}
		case <-time.After(2 * time.Second):
			t.Fatal("timeout")
		}
		if list := a.Events.Snapshot("kick"); len(list) != 1 || list[0].RoomID != room {
			t.Fatal(list)
		}
		settings := store.Settings()
		settings.Extra["kick"] = "changed"
		if store.Settings().Extra["kick"] != room {
			t.Fatal("mutable settings")
		}
	}
	if err := a.Configure(a.Form()); err != nil || store.Settings().Extra["kick"] != "bar" {
		t.Fatal("lost room during unrelated edit", err)
	}
	if a.ExtraAction("default", "kick", "foo", "remove") == nil || a.ExtraAction("wrong", "kick", "bar", "remove") == nil {
		t.Fatal("accepted stale selection")
	}
	if err := a.ExtraAction("default", "kick", "bar", "remove"); err != nil || len(store.Settings().Extra) > 0 || len(a.Events.Snapshot("kick")) != 0 {
		t.Fatal(err)
	}
}

func TestVisibleBrowserInteractions(t *testing.T) {
	for _, kind := range []string{"like", "follow", "share", "super_sticker", "cheer"} {
		got, err := (BrowserEntry{Kind: kind, Author: "A", Text: "event", EventID: "1"}).event("showlive", "123", "session")
		if err != nil || got.Kind != kind || got.Protocol != "browser" || got.EventID == "" || got.EventID == "1" {
			t.Fatalf("missing %s", kind)
		}
	}
	for _, kind := range []string{"raid", "promotion", "arbitrary"} {
		if _, err := (BrowserEntry{Kind: kind, Text: "event"}).event("showlive", "123", "session"); err == nil {
			t.Fatal("accepted extra kind", kind)
		}
	}
}

func TestExtensionIsBoundToRoomProfileAndSession(t *testing.T) {
	store, err := config.Open(t.TempDir(), false)
	if err != nil {
		t.Fatal(err)
	}
	a := New(store, nil)
	defer a.Close()
	r, err := a.ConnectRoom(t.Context(), "default", "https://showlive.tw/2024/viewfile.php?id=123", true)
	if err != nil || r.Next != "browser" {
		t.Fatal(r, err)
	}
	key, err := a.BrowserChat("default", "showlive", "123", "", nil)
	if err != nil || key == "" {
		t.Fatal(err)
	}
	batch := []BrowserEntry{{Author: "Tester", Text: "<fixture>"}, {Text: " "}}
	for _, args := range [][4]string{{"other", "showlive", "123", key}, {"default", "showlive", "124", key}, {"default", "showlive", "123", ""}, {"default", "showlive", "123", "invalid"}, {"default", "kick", "123", key}} {
		if _, err := a.BrowserChat(args[0], args[1], args[2], args[3], batch); err == nil {
			t.Fatal("accepted invalid source")
		}
	}
	if _, err := a.BrowserChat("default", "showlive", "123", key, batch); err != nil {
		t.Fatal(err)
	}
	if list := a.Events.Snapshot("showlive"); len(list) != 1 || list[0].Text != "<fixture>" {
		t.Fatal(list)
	}
	p, err := a.CreateProfile("Next", nil)
	if err != nil {
		t.Fatal(err)
	}
	if err = a.SelectProfile(p.ID); err != nil {
		t.Fatal(err)
	}
	if len(a.Events.Snapshot("showlive")) > 0 {
		t.Fatal("cross profile history")
	}
	if err = a.SelectProfile("default"); err != nil {
		t.Fatal(err)
	}
	if _, err = a.BrowserChat("default", "showlive", "123", key, batch); err == nil {
		t.Fatal("accepted expired session")
	}
}

func TestYouTubeChannelRequiresWebChoice(t *testing.T) {
	store, err := config.Open(t.TempDir(), false)
	if err != nil {
		t.Fatal(err)
	}
	a := New(store, nil)
	defer a.Close()
	r, err := a.ConnectRoom(t.Context(), "default", "https://youtube.com/@example/live", true)
	if err != nil || r.Next != "choose-web" || store.Settings().Get("youtube").Mode == "web" {
		t.Fatal(r, err)
	}
}

func TestManualBiliRoomDropsWebCredentials(t *testing.T) {
	store, err := config.Open(t.TempDir(), false)
	if err != nil {
		t.Fatal(err)
	}
	if err = store.Update(nil, map[string]string{"bilibili/webEndpoint": "fixture", "bilibili/webToken": "fixture"}, true); err != nil {
		t.Fatal(err)
	}
	a := New(store, nil)
	defer a.Close()
	form := a.Form()
	for i := range form.Targets {
		if form.Targets[i].ID == "bilibili" {
			form.Targets[i].Room = "342"
		}
	}
	if err = a.Configure(form); err != nil || store.Has("bilibili/webToken") || store.Has("bilibili/webEndpoint") {
		t.Fatal("old credentials retained", err)
	}
}

package app

import (
	"context"
	"testing"
	"time"

	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/chat"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/config"
)

func TestRoomContinuationPreservesOutputAndBindsProfile(t *testing.T) {
	store, err := config.Open(t.TempDir(), false)
	if err != nil {
		t.Fatal(err)
	}
	a := New(store, nil)
	defer a.Close()
	ctx := context.Background()
	before := store.Settings()
	if _, err := a.ConnectRoom(ctx, "wrong-profile", "https://twitch.tv/example", true); err == nil {
		t.Fatal("accepted stale profile")
	}
	if store.Settings().Get("twitch") != before.Get("twitch") {
		t.Fatal("stale request mutated config")
	}
	r, err := a.ConnectRoom(ctx, "default", "https://twitch.tv/example?tracking=drop", true)
	if err != nil || r.Next != "configure" || r.Room.Room != "example" {
		t.Fatalf("%+v %v", r, err)
	}
	if store.Settings().Get("twitch").Enabled || store.Settings().Get("youtube") != before.Get("youtube") {
		t.Fatal("changed unrelated output")
	}
	s := store.Settings()
	s.Targets[2].ClientID = "fixture-client"
	if err := store.Update(&s, nil, true); err != nil {
		t.Fatal(err)
	}
	r, err = a.ConnectRoom(ctx, "default", "https://twitch.tv/example", true)
	if err != nil || r.Next != "authorize" {
		t.Fatalf("%+v %v", r, err)
	}
	a.mu.Lock()
	jobs := len(a.jobs)
	a.mu.Unlock()
	if jobs != 0 {
		t.Fatal("started unauthorized connection")
	}
	r, err = a.ConnectRoom(ctx, "default", "https://live.bilibili.com/123", true)
	if err != nil || r.Next != "configure" || store.Settings().Get("bilibili").Mode != "web" {
		t.Fatalf("%+v %v", r, err)
	}
	ctx, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := a.ConnectRoom(ctx, "default", "https://twitch.tv/cancelled", true); err == nil {
		t.Fatal("accepted cancelled request")
	}
	if store.Settings().Get("twitch").Room != "example" {
		t.Fatal("cancelled request changed room")
	}
}

func TestRoomConnectUsesNormalizedRoom(t *testing.T) {
	store, err := config.Open(t.TempDir(), false)
	if err != nil {
		t.Fatal(err)
	}
	s := store.Settings()
	s.Targets[2].ClientID = "fixture-client"
	if err = store.Update(&s, map[string]string{"twitch/token": "fixture-token"}, true); err != nil {
		t.Fatal(err)
	}
	old := sources["twitch"]["official"]
	defer func() { sources["twitch"]["official"] = old }()
	started := make(chan string, 1)
	sources["twitch"]["official"] = source{label: "fixture", run: func(ctx context.Context, c chat.Config, _ func(chat.Event), report func(string, string)) error {
		started <- c.Room
		report("CONNECTED", "")
		<-ctx.Done()
		return ctx.Err()
	}}
	a := New(store, nil)
	defer a.Close()
	r, err := a.ConnectRoom(context.Background(), "default", "https://www.twitch.tv/Fixture_Room?tracking=discard", true)
	if err != nil || r.Next != "connecting" {
		t.Fatalf("%+v %v", r, err)
	}
	select {
	case room := <-started:
		if room != "fixture_room" {
			t.Fatal("wrong connection room")
		}
	case <-time.After(time.Second):
		t.Fatal("connection did not start")
	}
	if store.Settings().Get("twitch").Enabled {
		t.Fatal("chat enabled media output")
	}
}

func TestChangingBilibiliRoomDropsRoomCredentials(t *testing.T) {
	store, err := config.Open(t.TempDir(), false)
	if err != nil {
		t.Fatal(err)
	}
	s := store.Settings()
	s.Targets[1].Room, s.Targets[1].Mode, s.Targets[1].DirectReadApproved = "123", "web", true
	if err = store.Update(&s, map[string]string{"bilibili/webEndpoint": "wss://fixture.chat.bilibili.com/sub", "bilibili/webToken": "fixture-old-room-token"}, true); err != nil {
		t.Fatal(err)
	}
	a := New(store, nil)
	defer a.Close()
	r, err := a.ConnectRoom(context.Background(), "default", "https://live.bilibili.com/456", true)
	if err != nil || r.Next != "configure" {
		t.Fatalf("%+v %v", r, err)
	}
	if store.Has("bilibili/webToken") || store.Has("bilibili/webEndpoint") || store.Settings().Get("bilibili").DirectReadApproved {
		t.Fatal("old room credentials or permission were retained")
	}
}

func TestPublicYouTubeStillRequiresAccountAuthorization(t *testing.T) {
	store, err := config.Open(t.TempDir(), false)
	if err != nil {
		t.Fatal(err)
	}
	s := store.Settings()
	s.Targets[0].ClientID, s.Targets[0].PublicAPIKey = "fixture-client", true
	if err = store.Update(&s, map[string]string{"youtube/apiKey": "fixture-key"}, true); err != nil {
		t.Fatal(err)
	}
	a := New(store, nil)
	defer a.Close()
	r, err := a.ConnectRoom(context.Background(), "default", "https://youtu.be/AbC_dEF-123", true)
	if err != nil || r.Next != "authorize" {
		t.Fatalf("%+v %v", r, err)
	}
}

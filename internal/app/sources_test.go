package app

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/chat"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/config"
)

func TestBilibiliOfficialAutoModeUsesOnlyItsAuthorizedProject(t *testing.T) {
	official, ok := sourceFor(config.Target{ID: "bilibili", Mode: "official"})
	if !ok || official.live != nil {
		t.Fatal("official mode must use project lifecycle events without polling the Web API")
	}
	var called bool
	official.run = func(context.Context, chat.Config, func(chat.Event), func(string, string)) error {
		called = true
		return chat.ErrEnded
	}
	if err := official.runWhileLive(t.Context(), chat.Config{}, nil, nil); !called || !errors.Is(err, chat.ErrEnded) {
		t.Fatal("official project did not control lifecycle", err)
	}
	web, ok := sourceFor(config.Target{ID: "bilibili", Mode: "web"})
	if !ok || web.live == nil {
		t.Fatal("missing authorized Web monitor")
	}
	if _, err := web.live(t.Context(), chat.Config{}); !errors.Is(err, chat.ErrAction) {
		t.Fatal("Web status read without service permission", err)
	}
}

func TestPrivateMixConfirmsOwnerAndLiveSourceInCurrentProfile(t *testing.T) {
	store, err := config.Open(t.TempDir(), false)
	if err != nil {
		t.Fatal(err)
	}
	a := New(store, nil)
	defer a.Close()
	channel, client := "UC"+strings.Repeat("y", 22), "fixture.apps.googleusercontent.com"
	f := a.Form()
	for i := range f.Targets {
		if f.Targets[i].ID == "youtube" {
			f.Targets[i].ClientID = client
		}
	}
	if err := a.Configure(f); err != nil {
		t.Fatal(err)
	}
	a.Events.BeginYouTubeSource(client, channel, "aaaaaaaaaaa", true)
	current := a.Events.MixCandidate()
	checks := 0
	verify := func(_ context.Context, c chat.Config, expected chat.MixCandidate) error {
		checks++
		if c.PublicAPIKey || c.ClientID != client || expected != current {
			t.Fatal("wrong Google identity")
		}
		return nil
	}
	for _, flags := range [][2]bool{{false, false}, {false, true}, {true, false}} {
		if err := a.confirmPrivateMix(t.Context(), f.ProfileID, current, flags[0], flags[1], verify); err == nil {
			t.Fatal("incomplete declaration accepted")
		}
	}
	if err := a.confirmPrivateMix(t.Context(), "other", current, true, true, verify); err == nil || checks != 0 {
		t.Fatal("foreign profile accessed verification")
	}
	if err := a.confirmPrivateMix(t.Context(), f.ProfileID, current, true, true, func(context.Context, chat.Config, chat.MixCandidate) error { return errors.New("Google refused") }); err == nil || a.Events.MixSession() != "" {
		t.Fatal("provider denial created permission")
	}
	if err := a.confirmPrivateMix(t.Context(), f.ProfileID, current, true, true, verify); err != nil || checks != 1 || a.Events.MixSession() == "" {
		t.Fatal("regular build required another permission", err)
	}
	a.Events.EndYouTubeMix(a.Events.MixSession())
	if err := a.confirmPrivateMix(t.Context(), f.ProfileID, current, true, true, func(context.Context, chat.Config, chat.MixCandidate) error {
		a.Events.BeginYouTubeSource(client, channel, "another", true)
		return nil
	}); err == nil || a.Events.MixSession() != "" {
		t.Fatal("changed source granted from obsolete verification")
	}
	current = a.Events.MixCandidate()
	if err := a.confirmPrivateMix(t.Context(), f.ProfileID, current, true, true, verify); err != nil {
		t.Fatal(err)
	}
	if err := a.ClearSecrets(f.ProfileID, "youtube"); err != nil || a.Events.MixSession() != "" || a.Events.MixCandidate().Connection != "" {
		t.Fatal("clearing OAuth preserved consent", err)
	}
	a.Events.BeginYouTubeSource(client, channel, "aaaaaaaaaaa", true)
	current = a.Events.MixCandidate()
	if err := a.confirmPrivateMix(t.Context(), f.ProfileID, current, true, true, verify); err != nil {
		t.Fatal(err)
	}
	portable := a.ExportSettings()
	profile, err := a.CreateProfile("imported", &portable)
	if err != nil {
		t.Fatal(err)
	}
	if err := a.SelectProfile(profile.ID); err != nil || a.Events.MixSession() != "" || a.Events.MixCandidate().Connection != "" {
		t.Fatal("imported profile inherited permission", err)
	}
}

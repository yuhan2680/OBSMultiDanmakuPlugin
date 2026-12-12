package app

import (
	"context"
	"strings"
	"testing"

	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/chat"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/config"
)

func TestProfileChangeClearsViewAndRejectsStaleWrites(t *testing.T) {
	s, err := config.Open(t.TempDir(), false)
	if err != nil {
		t.Fatal(err)
	}
	a := New(s, nil)
	defer a.Close()
	from := a.Form()
	if err := a.SendChat(t.Context(), from.ProfileID, "bilibili", "", "fixture", "", false); err == nil || err.Error() != "该平台当前授权的接收接口未提供发送能力" {
		t.Fatal("Bilibili's read-only sources offered a write path", err)
	}
	a.Events.Publish(chat.Event{Platform: "twitch", Text: "old room"})
	p, err := a.CreateProfile("Game night", nil)
	if err != nil {
		t.Fatal(err)
	}
	if err = a.SelectProfile(p.ID); err != nil {
		t.Fatal(err)
	}
	if retained := a.Events.Snapshot("twitch"); len(retained) != 0 {
		t.Fatal("old room visible in new profile")
	}
	if err = a.Configure(from); err == nil {
		t.Fatal("a form from the prior profile was accepted")
	}
	if err = a.SendChat(context.Background(), from.ProfileID, "twitch", "", "fixture", "", false); err == nil {
		t.Fatal("send accepted across profiles")
	}
	if a.Form().ProfileID != p.ID {
		t.Fatal("new form has stale profile")
	}
	if err = s.Update(nil, map[string]string{"twitch/token": "new profile credential"}, true); err != nil {
		t.Fatal(err)
	}
	for _, action := range []func() error{
		func() error { return a.ClearSecrets(from.ProfileID, "twitch") },
		func() error { return a.Chat(from.ProfileID, "twitch", "revoke", false) },
		func() error { return a.FetchIngest(t.Context(), from.ProfileID, "twitch", "", false) },
		func() error { _, err := a.Broadcasts(t.Context(), from.ProfileID); return err },
		func() error { _, err := a.ChatExport(from.ProfileID, from.Revision, "twitch"); return err },
	} {
		if err := action(); err == nil || !strings.Contains(err.Error(), "方案") {
			t.Fatal("old console action crossed profile", err)
		}
	}
	if !s.Has("twitch/token") {
		t.Fatal("stale clear erased new credential")
	}
}

func TestDraftCannotMoveToAnotherRoomOrAnAuthorizingAccount(t *testing.T) {
	store, err := config.Open(t.TempDir(), false)
	if err != nil {
		t.Fatal(err)
	}
	a := New(store, nil)
	defer a.Close()
	form := a.Form()
	for i, target := range form.Targets {
		if target.ID != "twitch" {
			continue
		}
		form.Targets[i].Room = "new_room"
		form.SessionOnly = true
		if err := a.Configure(form); err != nil {
			t.Fatal(err)
		}
		send := func(recipient string) error {
			return a.SendChat(t.Context(), form.ProfileID, "twitch", recipient, "fixture", "", false)
		}
		if err := send(target.Recipient); err == nil || !strings.Contains(err.Error(), "频道或授权") {
			t.Fatal("draft from prior channel accepted", err)
		}
		now := a.Form().Targets[i].Recipient
		a.mu.Lock()
		a.states["twitch"] = State{State: "AUTHORIZING"}
		a.mu.Unlock()
		if err := send(now); err == nil || !strings.Contains(err.Error(), "等待授权") {
			t.Fatal("could post while switching identity", err)
		}
		return
	}
	t.Fatal("no Twitch fixture target")
}

func TestPastedIngestReplacesOldKeyAndKeepsTemplate(t *testing.T) {
	s, err := config.Open(t.TempDir(), false)
	if err != nil {
		t.Fatal(err)
	}
	a := New(s, nil)
	defer a.Close()
	if err = s.Update(nil, map[string]string{"twitch/streamKey": "prior"}, true); err != nil {
		t.Fatal(err)
	}
	save := func(raw string) {
		form := a.Form()
		form.SessionOnly = true
		for i := range form.Targets {
			if form.Targets[i].ID == "twitch" {
				form.Targets[i].Secrets = map[string]string{"ingestURL": raw}
			}
		}
		if err := a.Configure(form); err != nil {
			t.Fatal(err)
		}
	}
	save(" rtmps://a.live-video.net/app/fresh?sig=a%2Bb ")
	save(" rtmps://b.live-video.net/app/{stream_key} ")
	if base, _ := s.Get("twitch/ingestURL"); base != "rtmps://b.live-video.net/app" {
		t.Fatal("template retained")
	}
	if key, _ := s.Get("twitch/streamKey"); key != "fresh?sig=a%2Bb" {
		t.Fatal("signed key changed")
	}
}

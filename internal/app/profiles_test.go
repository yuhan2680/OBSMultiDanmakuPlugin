package app

import (
	"context"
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
	if err := a.SendChat(t.Context(), from.ProfileID, "bilibili", "fixture", "", false); err == nil || err.Error() != "该平台当前授权的接收接口未提供发送能力" {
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
	if err = a.SendChat(context.Background(), from.ProfileID, "twitch", "fixture", "", false); err == nil {
		t.Fatal("send accepted across profiles")
	}
	if a.Form().ProfileID != p.ID {
		t.Fatal("new form has stale profile")
	}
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

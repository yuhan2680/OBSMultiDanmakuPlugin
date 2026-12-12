package app

import (
	"errors"
	"strings"
	"testing"

	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/chat"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/emotes"
)

func TestBiliIconsRequireApprovedModeAndSession(t *testing.T) {
	a := newLocalFixture(t)
	cache := a.EmoteCache()
	cfg := a.store.Settings()
	target := &cfg.Targets[1]
	if target.ID != "bilibili" {
		t.Fatal("unexpected default target")
	}
	save := func() {
		t.Helper()
		if err := a.store.Update(&cfg, nil, true); err != nil {
			t.Fatal(err)
		}
	}
	target.Room, target.Mode = "321", "official"
	save()
	publish := func(mode string) {
		e := chat.Event{Platform: "bilibili", Kind: "text", RoomID: "321", Protocol: mode, Text: "[笑]"}
		e.AddIcon(e.Text, strings.Repeat("f", 40)+".png")
		a.Events.Publish(e)
	}
	check := func(room string) {
		t.Helper()
		if _, err := a.BiliEmotes(t.Context(), cache, room); !errors.Is(err, emotes.ErrBiliIcons) {
			t.Fatal(room, err)
		}
	}
	publish("official")
	check("321")
	target.Approved = true
	save()
	check("322")
	target.Mode = "web"
	target.Approved = false
	target.DirectReadApproved = true
	save()
	check("321")
	publish("web")
	target.DirectReadApproved = false
	save()
	check("321")
	target.DirectReadApproved = true
	save()
	a.resetEmotes()
	check("321")
}

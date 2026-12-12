package app

import (
	"errors"
	"strings"
	"testing"

	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/chat"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/emotes"
)

func TestAcFunIconsRequireCurrentRoomAndDirectMode(t *testing.T) {
	a := newLocalFixture(t)
	cache := a.EmoteCache()
	cfg := a.store.Settings()
	cfg.Extra = map[string]string{"acfun": "123"}
	cfg.ExtraModes = map[string]string{"acfun": "browser"}
	save := func() {
		t.Helper()
		if err := a.store.Update(&cfg, nil, true); err != nil {
			t.Fatal(err)
		}
	}
	save()
	e := chat.Event{Platform: "acfun", RoomID: "123", Protocol: "web", Kind: "text", Text: "[笑]"}
	e.AddIcon(e.Text, "1587040894618third_party_s35465986.png")
	a.Events.Publish(e)
	check := func(room string) {
		t.Helper()
		if _, err := a.AcFunEmotes(t.Context(), cache, room); !errors.Is(err, emotes.ErrAcFunIcons) {
			t.Fatal("unexpected image access", room, err)
		}
	}
	check("123")
	cfg.ExtraModes["acfun"] = "web"
	save()
	check("124")
	a.resetEmotes()
	check("123")
	cache = a.EmoteCache()
	cfg.Extra["acfun"] = "124"
	save()
	check("124")
	check("123")
}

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

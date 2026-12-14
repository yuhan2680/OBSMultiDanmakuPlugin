package app

import (
	"errors"
	"strings"
	"testing"

	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/chat"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/emotes"
)

func TestChzzkImagesRequireSameProtocolAndRoom(t *testing.T) {
	a := newLocalFixture(t)
	cache := a.EmoteCache()
	const room = "0123456789abcdef0123456789abcdef"
	cfg := a.store.Settings()
	cfg.Extra = map[string]string{"chzzk": room}
	e := chat.Event{Platform: "chzzk", RoomID: room, Protocol: "web", Kind: "gift", Text: "{:hey:}"}
	e.AddIcon(e.Text, "d_45.gif")
	a.Events.Publish(e)
	check := func(mode, expected string) {
		t.Helper()
		cfg.ExtraModes = map[string]string{"chzzk": mode}
		if err := a.store.Update(&cfg, nil, true); err != nil {
			t.Fatal(err)
		}
		if _, err := a.ExtraEmotes(t.Context(), cache, "chzzk", expected); !errors.Is(err, emotes.ErrChzzkIcons) {
			t.Fatal("unbound images", mode, err)
		}
	}
	check("browser", room)
	check("official", room)
	check("web", strings.Repeat("a", 32))
	a.resetEmotes()
	check("web", room)
}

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
		if _, err := a.ExtraEmotes(t.Context(), cache, "acfun", room); !errors.Is(err, emotes.ErrAcFunIcons) {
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

func TestYouTubeIconsRequireCurrentWebVideo(t *testing.T) {
	a := newLocalFixture(t)
	cache := a.EmoteCache()
	const video = "Video-ABC_1"
	cfg := a.store.Settings()
	target := &cfg.Targets[0]
	if target.ID != "youtube" {
		t.Fatal("unexpected default target")
	}
	save := func(mode, room string) {
		t.Helper()
		target.Mode, target.Room = mode, room
		if err := a.store.Update(&cfg, nil, true); err != nil {
			t.Fatal(err)
		}
	}
	publish := func(room, mode string) {
		e := chat.Event{Platform: "youtube", Kind: "text", RoomID: room, Protocol: mode, Text: ":cat:"}
		e.AddIcon(e.Text, strings.Repeat("f", 72)+"=s48-c")
		a.Events.Publish(e)
	}
	check := func(room string) {
		t.Helper()
		if _, err := a.YouTubeEmotes(t.Context(), cache, room); !errors.Is(err, emotes.ErrYouTubeIcons) {
			t.Fatal(room, err)
		}
	}
	save("official", video)
	publish(video, "web")
	check(video)
	save("web", "Video-ABC_2")
	check(video)
	save("web", "@channel")
	check("invalid")
	publish("Video-ABC_2", "web")
	check(video)
	publish(video, "official")
	check(video)
	publish(video, "web")
	a.resetEmotes()
	check(video)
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
		gift := chat.Event{Platform: "bilibili", Kind: "gift", RoomID: "321", Protocol: mode, Text: "星 ×2"}
		gift.AddIcon("星", "open-live/"+strings.Repeat("f", 40)+".png")
		a.Events.Publish(gift)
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

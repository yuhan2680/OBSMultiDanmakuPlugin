package app

import (
	"context"
	"testing"

	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/chat"
)

func TestAcFunWidgetOnlyReceivesSelectedPage(t *testing.T) {
	a := newLocalFixture(t)
	const id = "acfun"
	original := sources[id]["web"]
	defer func() { sources[id]["web"] = original }()
	sources[id]["web"] = source{run: func(context.Context, chat.Config, func(chat.Event), func(string, string)) error {
		t.Error("unexpected full-room connection")
		return chat.ErrAction
	}}
	const widget = "https://live.acfun.cn/room/987?showAuthorclubOnly=true"
	choice := ProtocolChoice{Platform: id, Room: "987", Mode: "web", Expected: "web", Revision: a.store.Revision()}
	if _, err := a.ConnectSelectedRoom(t.Context(), "default", widget, true, false, &choice); err == nil || a.store.Settings().Extra[id] != "" {
		t.Fatal("accepted wrong mode")
	}
	r, err := a.ConnectRoom(t.Context(), "default", widget, true)
	if err != nil || r.Next != "browser" || r.URL != widget || a.store.Settings().Extra[id] != "987" || a.store.Settings().ExtraMode(id) != "browser" {
		t.Fatal(r, err)
	}
	key, err := a.BrowserChat("default", id, "987", "", nil)
	if err != nil || key == "" {
		t.Fatal("cannot pair", err)
	}
	r, err = a.ConnectRoom(t.Context(), "default", "https://live.acfun.cn/live/987", true)
	if err != nil || r.Next != "browser" || r.AcFunWidget() {
		t.Fatal("room link", r, err)
	}
	if _, err = a.BrowserChat("default", id, "987", key, []BrowserEntry{{Text: "late"}}); err == nil {
		t.Fatal("widget still connected")
	}
}

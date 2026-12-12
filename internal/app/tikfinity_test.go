package app

import (
	"context"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/chat"
	"testing"
	"time"
)

func TestTikFinityRequiresCurrentRoomConfirmation(t *testing.T) {
	a := newLocalFixture(t)
	previous := sources["tiktok"]["tikfinity"]
	defer func() { sources["tiktok"]["tikfinity"] = previous }()
	connected := make(chan string, 3)
	sources["tiktok"]["tikfinity"] = source{run: func(ctx context.Context, c chat.Config, _ func(chat.Event), _ func(string, string)) error {
		connected <- c.Room
		<-ctx.Done()
		return ctx.Err()
	}}
	const link = "https://www.tiktok.com/@demo/live"
	choice := &ProtocolChoice{Revision: a.store.Revision(), Platform: "tiktok", Room: "demo", Expected: "browser", Mode: "tikfinity"}
	opened, err := a.ConnectSelectedRoom(t.Context(), "default", link, true, false, choice)
	if err != nil || opened.Next != "desktop" {
		t.Fatal(opened, err)
	}
	action := func(room, op string) error { return a.ExtraAction("default", "tiktok", room, op) }
	if action("demo", "connect") != nil || action("demo", "disconnect") != nil || len(connected) != 0 {
		t.Fatal("unconfirmed desktop read")
	}
	if action("other", "confirm-tikfinity") == nil || action("demo", "confirm-tikfinity") != nil {
		t.Fatal("confirmation incorrect")
	}
	select {
	case got := <-connected:
		if got != "demo" {
			t.Fatal("wrong channel")
		}
	case <-time.After(time.Second):
		t.Fatal("no desktop connection")
	}
	opened, err = a.ConnectRoom(t.Context(), "default", "https://www.tiktok.com/@other/live", true)
	if err != nil || opened.Next != "desktop" || action("demo", "confirm-tikfinity") == nil {
		t.Fatal("confirmation reused for new channel")
	}
	change := ProtocolEdit{Revision: a.store.Revision(), Platform: "tiktok", Room: "other", Expected: "tikfinity", Mode: "browser"}
	if a.SetProtocol("default", change) != nil || action("other", "confirm-tikfinity") == nil || len(connected) != 0 {
		t.Fatal("protocol changed but accepted confirmation")
	}
}

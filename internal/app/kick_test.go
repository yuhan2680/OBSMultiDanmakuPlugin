package app

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/chat"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/config"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/media"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/platform/oauth"
)

const kickTestURL = "rtmps://private-id.global-contribute.live-video.net:443/app"

func kickTestApp(t *testing.T) *App {
	t.Helper()
	store, err := config.Open(t.TempDir(), false)
	if err != nil {
		t.Fatal(err)
	}
	a := New(store, func(string) error { return nil })
	t.Cleanup(a.Close)
	choice := ProtocolChoice{Revision: a.store.Revision(), Platform: kickID, Room: "example", Mode: "browser", Expected: "web"}
	if _, err := a.ConnectSelectedRoom(t.Context(), "default", "https://kick.com/example", true, false, &choice); err != nil {
		t.Fatal(err)
	}
	return a
}
func awaitKick(t *testing.T, a *App) KickStatus {
	t.Helper()
	until := time.Now().Add(3 * time.Second)
	for {
		status := a.Status()["kickOutput"].(KickStatus)
		if !status.Authorizing {
			return status
		}
		if time.Now().After(until) {
			t.Fatal("Kick lookup timed out")
		}
		time.Sleep(time.Millisecond)
	}
}
func startTestLookup(a *App, run func(context.Context, *oauth.CallbackReceiver) (string, string, error)) {
	a.op.Lock()
	defer a.op.Unlock()
	a.beginKick("default", "example", run)
}
func TestKickIconsCheckRoomAndCache(t *testing.T) {
	a := newLocalFixture(t)
	cfg := a.store.Settings()
	cfg.Extra = map[string]string{"kick": "studio"}
	cfg.ExtraModes = map[string]string{"kick": "web"}
	if err := a.store.Update(&cfg, nil, true); err != nil {
		t.Fatal(err)
	}
	cache := a.EmoteCache()
	check := func(room, want string) {
		t.Helper()
		result, err := a.KickEmotes(t.Context(), cache, room)
		if err == nil || len(result.Items) != 0 || !strings.Contains(err.Error(), want) {
			t.Fatal(room, err)
		}
	}
	check("other", "对应的 Kick 频道")
	for _, mode := range []string{"local", "browser", "official"} {
		a.Events.Publish(chat.Event{Platform: "kick", RoomID: "studio", Protocol: mode, Text: "[emote:123:Wave]", Kind: "text", Emotes: "Wave(123)"})
	}
	check("studio", "原生表情")
	a.resetEmotes()
	check("studio", "对应的 Kick 频道")
}

func TestKickOutputIndependentOfChat(t *testing.T) {
	a := kickTestApp(t)
	rev := a.store.Revision()
	a.Events.Publish(chat.Event{Platform: kickID, RoomID: "example", Kind: "text", Text: "keep"})
	startTestLookup(a, func(context.Context, *oauth.CallbackReceiver) (string, string, error) {
		return kickTestURL, "private-key", nil
	})
	s := awaitKick(t, a)
	if s.Enabled || !s.Ready || s.Revision == "" || s.Room != "example" || s.Error != "" {
		t.Fatal(s)
	}
	cmd := func(action, revision string) error {
		return a.KickAction("default", rev, KickCommand{Room: "example", Revision: revision, Action: action})
	}
	if !errors.Is(cmd("start", "stale"), errKickChanged) {
		t.Fatal("old window enabled transfer")
	}
	if err := cmd("start", s.Revision); err != nil {
		t.Fatal(err)
	}
	if !errors.Is(cmd("forget", s.Revision), errKickChanged) {
		t.Fatal("old remove accepted")
	}
	s = awaitKick(t, a)
	if !s.Enabled {
		t.Fatal("disabled")
	}
	out := a.Status()["outputs"].(map[string]media.TargetStatus)
	if _, ok := out[kickID]; !ok {
		t.Fatal("missing target")
	}
	for _, v := range []any{a.Status(), a.Diagnostics(), a.ExportSettings()} {
		raw, err := json.Marshal(v)
		if err != nil || strings.Contains(string(raw), "private-") {
			t.Fatal("key or server leaked")
		}
	}
	if rev != a.store.Revision() {
		t.Fatal("temporary output changed saved settings")
	}
	if err := a.ExtraAction("default", kickID, "example", "remove"); !errors.Is(err, errKickStop) {
		t.Fatal(err)
	}
	if _, err := a.ConnectRoom(t.Context(), "default", "https://kick.com/elsewhere", true); !errors.Is(err, errKickStop) {
		t.Fatal(err)
	}
	if err := a.ExtraAction("default", kickID, "example", "disconnect"); err != nil || !awaitKick(t, a).Enabled {
		t.Fatal("chat disconnect stopped publishing", err)
	}
	if err := a.SetProtocol("default", ProtocolEdit{Revision: a.store.Revision(), Platform: kickID, Room: "example", Expected: "browser", Mode: "official"}); err != nil || !awaitKick(t, a).Enabled {
		t.Fatal("chat transport changed output", err)
	}
	if err := cmd("stop", ""); err != nil {
		t.Fatal(err)
	}
	s = awaitKick(t, a)
	if s.Enabled || !s.Ready {
		t.Fatal(s)
	}
	if err := cmd("forget", s.Revision); err != nil {
		t.Fatal(err)
	}
	if _, ok := a.engine.Status().Targets[kickID]; ok || awaitKick(t, a) != (KickStatus{}) {
		t.Fatal("output survived forget")
	}
}

func TestKickAbortAndLateCompletion(t *testing.T) {
	for _, reason := range []string{"forget", "switch", "remove", "shutdown"} {
		t.Run(reason, func(t *testing.T) {
			a := kickTestApp(t)
			ready := make(chan struct{})
			startTestLookup(a, func(ctx context.Context, receiver *oauth.CallbackReceiver) (string, string, error) {
				close(ready)
				<-ctx.Done()
				return kickTestURL, "private-key", nil
			})
			<-ready
			s := a.Status()["kickOutput"].(KickStatus)
			if !s.Authorizing || s.Ready || s.Revision == "" {
				t.Fatal(s)
			}
			var err error
			switch reason {
			case "forget":
				err = a.KickAction("default", "", KickCommand{Room: "example", Revision: s.Revision, Action: "forget"})
			case "switch":
				p, e := a.CreateProfile("next", nil)
				if e != nil {
					t.Fatal(e)
				}
				err = a.SelectProfile(p.ID)
			case "remove":
				err = a.ExtraAction("default", kickID, "example", "remove")
			case "shutdown":
				a.Close()
			}
			if err != nil {
				t.Fatal(err)
			}
			a.kickWatch.Wait()
			if awaitKick(t, a) != (KickStatus{}) {
				t.Fatal("late lookup repopulated transfer")
			}
		})
	}
}

func TestKickRejectBadAppAndServer(t *testing.T) {
	a := kickTestApp(t)
	authorize := KickCommand{Action: "authorize", Room: "example", Client: "client", Secret: "private-secret"}
	if a.KickAction("default", "stale", authorize) == nil {
		t.Fatal("old settings authorized")
	}
	authorize.Secret = "line\nbreak"
	if a.KickAction("default", "", authorize) == nil {
		t.Fatal("invalid secret accepted")
	}
	startTestLookup(a, func(context.Context, *oauth.CallbackReceiver) (string, string, error) {
		return "rtmps://example.com/app", "private-key", nil
	})
	s := awaitKick(t, a)
	if s.Ready || s.Error == "" || strings.Contains(s.Error, "private") {
		t.Fatal(s)
	}
}

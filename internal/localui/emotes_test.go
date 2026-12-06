package localui

import (
	"bytes"
	"context"
	"image"
	"image/png"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/app"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/config"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/emotes"
)

func TestEmotesArePrivateToTheCurrentProfileAndSource(t *testing.T) {
	store, err := config.Open(t.TempDir(), false)
	if err != nil {
		t.Fatal(err)
	}
	a := app.New(store, nil)
	defer a.Close()
	s := New(a, "127.0.0.1:17863", func() {})
	previous := a.Form().ProfileID
	old := a.EmoteCache()
	var out bytes.Buffer
	if err := png.Encode(&out, image.NewRGBA(image.Rect(0, 0, 2, 2))); err != nil {
		t.Fatal(err)
	}
	items, err := old.Import("youtube", ":private:", out.Bytes())
	if err != nil || len(items) != 1 {
		t.Fatalf("fixture import: %v", err)
	}
	path := "/api/emotes/image/" + old.Session + "/youtube-local/" + items[0].ID
	read := func(path string) int {
		w := httptest.NewRecorder()
		if !s.emoteRead(w, path) {
			t.Fatal("missing emote route")
		}
		return w.Code
	}
	if read(path) != http.StatusOK || read(strings.Replace(path, "youtube-local", "twitch-local", 1)) != http.StatusNotFound {
		t.Fatal("source-scoped image path")
	}
	started := make(chan struct{})
	done := make(chan error, 1)
	go func() {
		_, err := old.Sync(t.Context(), "twitch", func(ctx context.Context) ([]emotes.Item, error) {
			close(started)
			<-ctx.Done()
			return nil, ctx.Err()
		})
		done <- err
	}()
	<-started
	p, err := a.CreateProfile("Other account", nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := a.SelectProfile(p.ID); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-done:
		if err == nil {
			t.Fatal("stale sync completed")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("profile switch did not cancel the old sync")
	}
	now := a.EmoteCache()
	if old.Session == now.Session || len(now.Items()) != 0 || len(old.Items()) != 0 || read(path) != http.StatusNotFound {
		t.Fatal("profile retained old emotes or URLs")
	}
	for _, route := range []string{"/api/emotes/clear", "/api/emotes/import", "/api/emotes/sync"} {
		req := httptest.NewRequest("POST", route, strings.NewReader("{}"))
		req.Header.Set("X-Emote-Session", old.Session)
		w := httptest.NewRecorder()
		if !s.emoteCommand(w, req, route) || w.Code != http.StatusConflict {
			t.Fatalf("accepted stale editor for %s", route)
		}
	}
	if _, err := old.Import("youtube", ":private:", out.Bytes()); err == nil {
		t.Fatal("retired cache accepted a late import")
	}
	if _, err := a.TwitchGlobalEmotes(t.Context(), old); err == nil {
		t.Fatal("old request gained access to new account")
	}
	if err := a.SelectProfile(previous); err != nil {
		t.Fatal(err)
	}
	if len(a.EmoteCache().Items()) != 0 || read(path) != http.StatusNotFound {
		t.Fatal("switching back revived private imports")
	}
	restored := a.EmoteCache()
	form := a.Form()
	form.SessionOnly = true
	for i := range form.Targets {
		if form.Targets[i].ID == "twitch" {
			form.Targets[i].Room = "another_room"
		}
	}
	if err := a.Configure(form); err != nil {
		t.Fatal(err)
	}
	if a.EmoteCache().Session == restored.Session {
		t.Fatal("room change kept an old emote epoch")
	}
}

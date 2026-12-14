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
	for _, channel := range []bool{true, false} {
		if _, err := a.TwitchEmotes(t.Context(), old, channel); err == nil {
			t.Fatal("old request gained access to new account")
		}
	}
	for _, payload := range []string{
		`{"confirm":true,"channel":true,"provider":"7tv","platform":"kick","reference":"01JH0VF0VXCK1WM83GC8WFMCDR"}`,
		`{"confirm":true,"channel":true,"provider":"twitch","platform":"twitch","reference":"other"}`,
		`{"confirm":true,"channel":true,"provider":"kick","platform":"kick","reference":"fixture"}`,
		`{"confirm":true,"channel":true,"provider":"bilibili","platform":"bilibili","reference":"123"}`,
		`{"confirm":true,"provider":"bilibili","platform":"bilibili"}`,
		`{"confirm":true,"channel":true,"provider":"bilibili","platform":"twitch","reference":"123","shareReference":true}`,
		`{"confirm":true,"provider":"acfun","platform":"acfun"}`,
		`{"confirm":true,"provider":"douyu","platform":"douyu"}`,
		`{"confirm":true,"channel":true,"provider":"douyu","platform":"douyu","reference":"42","shareReference":true}`,
		`{"confirm":true,"channel":true,"provider":"douyu","platform":"acfun","reference":"42","shareReference":true}`,
		`{"confirm":true,"channel":true,"provider":"acfun","platform":"acfun","reference":"123"}`,
		`{"confirm":true,"channel":true,"provider":"acfun","platform":"twitch","reference":"123","shareReference":true}`,
		`{"confirm":true,"channel":true,"provider":"acfun","platform":"acfun","reference":"123","shareReference":true}`,
		`{"confirm":true,"provider":"showroom","platform":"showroom"}`,
		`{"confirm":true,"channel":true,"provider":"showroom","platform":"showroom","reference":"123"}`,
		`{"confirm":true,"channel":true,"provider":"showroom","platform":"twitch","reference":"123","shareReference":true}`,
		`{"confirm":true,"channel":true,"provider":"showroom","platform":"showroom","reference":"123","shareReference":true}`,
		`{"confirm":true,"provider":"chzzk","platform":"chzzk"}`,
		`{"confirm":true,"channel":true,"provider":"chzzk","platform":"chzzk","reference":"0123456789abcdef0123456789abcdef"}`,
		`{"confirm":true,"channel":true,"provider":"chzzk","platform":"twitch","reference":"0123456789abcdef0123456789abcdef","shareReference":true}`,
		`{"confirm":true,"channel":true,"provider":"chzzk","platform":"chzzk","reference":"0123456789abcdef0123456789abcdef","shareReference":true}`,
		`{"confirm":true,"provider":"youtube","platform":"youtube"}`,
		`{"confirm":true,"channel":true,"provider":"youtube","platform":"youtube","reference":"Video-ABC_1"}`,
		`{"confirm":true,"channel":true,"provider":"youtube","platform":"twitch","reference":"Video-ABC_1","shareReference":true}`,
		`{"confirm":true,"channel":true,"provider":"youtube","platform":"youtube","reference":"Video-ABC_1","shareReference":true}`,
		`{"confirm":true,"provider":"kick","platform":"kick"}`,
		`{"confirm":true,"channel":true,"provider":"kick","platform":"youtube","reference":"fixture","shareReference":true}`,
		`{"confirm":true,"provider":"bttv","platform":"youtube","shareReference":true}`,
		`{"confirm":true,"provider":"ffz","platform":"twitch","reference":"other"}`,
	} {
		req := httptest.NewRequest("POST", "/api/emotes/sync", strings.NewReader(payload))
		req.Header.Set("X-Emote-Session", now.Session)
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		if !s.emoteCommand(w, req, "/api/emotes/sync") || w.Code != 400 {
			t.Fatalf("expected reference rejection, status %d", w.Code)
		}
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

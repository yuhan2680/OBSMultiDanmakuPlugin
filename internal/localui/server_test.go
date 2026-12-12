package localui

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/app"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/chat"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/config"
)

func TestConsoleSession(t *testing.T) {
	dir := t.TempDir()
	store, err := config.Open(dir, false)
	if err != nil {
		t.Fatal(err)
	}
	a := app.New(store, nil)
	defer a.Close()
	const host = "127.0.0.1:17863"
	const base = "http://" + host
	s := New(a, host, func() {})
	var cookie *http.Cookie
	exportRevision := ""
	req := func(method, path, payload, origin, csrf string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, base+path, strings.NewReader(payload))
		r.Header.Set("Origin", origin)
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("X-CSRF-Token", csrf)
		r.Header.Set("X-Profile-ID", "default")
		if path == "/api/chat/export" {
			r.Header.Set("X-Config-Revision", exportRevision)
		}
		if cookie != nil {
			r.AddCookie(cookie)
		}
		w := httptest.NewRecorder()
		s.ServeHTTP(w, r)
		return w
	}
	if req("GET", "/api/bili-live/qr", "", "", "").Code != 401 {
		t.Fatal("unauthorized qr")
	}
	if req("GET", "/api/status", "", "", "").Code != 401 {
		t.Fatal("status without session")
	}
	for _, path := range []string{"/api/diagnostics", "/api/profiles/export", "/api/chat/export", "/api/dock/ticket", "/api/obs/profile/write", "/api/rooms/resolve", "/api/rooms/connect", "/api/platform/setup", "/api/bili-live"} {
		if req("POST", path, "{}", base, "").Code != 401 {
			t.Fatal("unauthenticated access", path)
		}
	}
	_, token, _ := strings.Cut(s.BrowserURL(), "#token=")
	p := `{"token":"` + token + `"}`
	if req("POST", "/api/bootstrap", p, "http://other.invalid", "").Code != 403 {
		t.Fatal("accepted foreign origin")
	}
	w := req("POST", "/api/bootstrap", p, base, "")
	if w.Code != 200 {
		t.Fatal(w.Body)
	}
	cookie = w.Result().Cookies()[0]
	if !cookie.HttpOnly || cookie.SameSite != http.SameSiteStrictMode {
		t.Fatal("cookie flags")
	}
	var boot struct{ CSRF string }
	json.Unmarshal(w.Body.Bytes(), &boot)
	if req("POST", "/api/bootstrap", p, base, "").Code != 401 {
		t.Fatal("ticket reusable")
	}
	if req("POST", "/api/ingest/rotate", "{}", base, "").Code != 403 {
		t.Fatal("missing csrf")
	}
	for _, path := range []string{"/api/overlay/twitch", "/api/chat/export", "/api/platform/send", "/api/profiles/select", "/api/dock/ticket", "/api/rooms/resolve", "/api/rooms/connect", "/api/platform/setup", "/api/bili-live"} {
		if req("POST", path, "{}", base, "").Code != 403 {
			t.Fatal("accepted command without CSRF", path)
		}
	}
	a.Events.Publish(chat.Event{Platform: "twitch", EventID: "event-1", AuthorName: "=operator", Text: "private fixture"})
	a.Events.Publish(chat.Event{Platform: "youtube", EventID: "event-2", Text: "unrelated fixture"})
	if req("POST", "/api/chat/export", `{"platform":"twitch","format":"csv"}`, base, boot.CSRF).Code != 400 {
		t.Fatal("missing export consent")
	}
	for _, revision := range []string{"", "stale"} {
		exportRevision = revision
		w = req("POST", "/api/chat/export", `{"platform":"twitch","format":"csv","confirm":true}`, base, boot.CSRF)
		if w.Code < 400 || strings.Contains(w.Body.String(), "fixture") {
			t.Fatal("unconfirmed source revision exported")
		}
	}
	exportRevision = store.Revision()
	w = req("POST", "/api/chat/export", `{"platform":"twitch","format":"csv","confirm":true}`, base, boot.CSRF)
	if w.Code != 200 || !strings.Contains(w.Body.String(), "'=operator") || !strings.Contains(w.Body.String(), "private fixture") || strings.Contains(w.Body.String(), "unrelated fixture") {
		t.Fatal("export escaping or platform isolation")
	}
	w = req("POST", "/api/ingest/rotate", `{"sessionOnly":true}`, base, boot.CSRF)
	if w.Code != 200 {
		t.Fatal(w.Body)
	}
	var ingest struct{ Key string }
	json.Unmarshal(w.Body.Bytes(), &ingest)
	if len(ingest.Key) < 32 {
		t.Fatal("weak local key")
	}
	// Only generation discloses the new key, including across settings reloads.
	for _, path := range []string{"/api/config", "/api/status", "/api/diagnostics", "/api/profiles/export"} {
		w = req("GET", path, "", "", "")
		if w.Code != 200 || strings.Contains(w.Body.String(), ingest.Key) || strings.Contains(w.Body.String(), "private fixture") {
			t.Fatal(path)
		}
	}
	b, _ := os.ReadFile(filepath.Join(dir, "settings.json"))
	if strings.Contains(string(b), ingest.Key) {
		t.Fatal("credential on disk")
	}
	w = req("POST", "/api/session/start", `{"unknown":1}`, base, boot.CSRF)
	if w.Code != 400 {
		t.Fatal("accepted unknown command fields")
	}
	w = req("POST", "/api/chat/bilibili/connect", "{}", base, boot.CSRF)
	if w.Code != 400 {
		t.Fatal("missing Bilibili approval gate")
	}
	r := httptest.NewRequest("GET", "http://other.invalid/api/status", nil)
	r.AddCookie(cookie)
	w = httptest.NewRecorder()
	s.ServeHTTP(w, r)
	if w.Code != 403 {
		t.Fatal("accepted wrong Host")
	}
}

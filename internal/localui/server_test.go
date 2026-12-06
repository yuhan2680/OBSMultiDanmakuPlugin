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
	req := func(method, path, payload, origin, csrf string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, base+path, strings.NewReader(payload))
		r.Header.Set("Origin", origin)
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("X-CSRF-Token", csrf)
		if cookie != nil {
			r.AddCookie(cookie)
		}
		w := httptest.NewRecorder()
		s.ServeHTTP(w, r)
		return w
	}
	if req("GET", "/api/status", "", "", "").Code != 401 {
		t.Fatal("status without session")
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
	for _, path := range []string{"/api/config", "/api/status"} {
		w = req("GET", path, "", "", "")
		if w.Code != 200 || strings.Contains(w.Body.String(), ingest.Key) {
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

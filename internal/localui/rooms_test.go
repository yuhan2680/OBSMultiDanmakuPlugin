package localui

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/app"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/config"
)

func TestRoomRoutesRequireCurrentProfileAndReturnContinuation(t *testing.T) {
	store, err := config.Open(t.TempDir(), false)
	if err != nil {
		t.Fatal(err)
	}
	a := app.New(store, nil)
	defer a.Close()
	s := New(a, "127.0.0.1:17863", func() {})
	request := func(path, payload, profile string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(http.MethodPost, "http://"+s.host+path, strings.NewReader(payload))
		r.Header.Set("Origin", "http://"+s.host)
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("X-CSRF-Token", s.csrf)
		r.Header.Set("X-Profile-ID", profile)
		r.AddCookie(&http.Cookie{Name: s.cookieName, Value: s.session})
		w := httptest.NewRecorder()
		s.ServeHTTP(w, r)
		return w
	}
	for _, profile := range []string{"", "stale"} {
		if w := request("/api/rooms/connect", `{"link":"https://twitch.tv/example"}`, profile); w.Code != 400 {
			t.Fatal("accepted stale profile", w.Code)
		}
	}
	w := request("/api/rooms/connect", `{"link":"https://twitch.tv/Example?tracking=discard","sessionOnly":true}`, "default")
	var result map[string]any
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &result) != nil {
		t.Fatal(w.Code, w.Body)
	}
	if result["next"] != "configure" || result["platform"] != "twitch" || result["room"] != "example" || result["url"] != "https://www.twitch.tv/example" {
		t.Fatal(result)
	}
	if request("/api/rooms/resolve", `{"link":"https://127.0.0.1/private"}`, "default").Code != 400 {
		t.Fatal("accepted arbitrary address")
	}
	if request("/api/platform/setup", `{"platform":"bilibili","room":"","ingest":true}`, "default").Code != 400 {
		t.Fatal("claimed unsupported OAuth")
	}
	if request("/api/platform/setup", `{"platform":"twitch","room":"example","ingest":true}`, "default").Code != 400 {
		t.Fatal("started OAuth without client")
	}
}

func TestTwitchLocalhostCallbackDoesNotExposeConsole(t *testing.T) {
	store, err := config.Open(t.TempDir(), false)
	if err != nil {
		t.Fatal(err)
	}
	settings := store.Settings()
	settings.Targets[2].ClientID = "fixture-client"
	if err := store.Update(&settings, nil, true); err != nil {
		t.Fatal(err)
	}
	opened := make(chan string, 1)
	a := app.New(store, func(link string) error { opened <- link; return nil })
	defer a.Close()
	s := New(a, "127.0.0.1:17863", func() {})
	if err := a.Chat("default", "twitch", "begin", true); err != nil {
		t.Fatal(err)
	}
	var link string
	select {
	case link = <-opened:
	case <-time.After(time.Second):
		t.Fatal("no browser launch")
	}
	u, _ := url.Parse(link)
	state := u.Query().Get("state")
	check := func(method, host, path string, want int) {
		r := httptest.NewRequest(method, "http://"+host+path, nil)
		w := httptest.NewRecorder()
		s.ServeHTTP(w, r)
		if w.Code != want {
			t.Fatalf("%s %s %s: %d", method, host, path, w.Code)
		}
	}
	check("GET", "localhost:17863", "/api/config", 403)
	check("GET", "localhost:17863", "/", 403)
	check("POST", "localhost:17863", "/oauth/twitch?state="+state, 403)
	check("GET", "localhost:17864", "/oauth/twitch?state="+state, 403)
	check("GET", "other.invalid:17863", "/oauth/twitch?state="+state, 403)
	check("GET", "localhost:17863", "/oauth/twitch?state=wrong", 400)
	// A refusal carries the correct state without a code, and completes the
	// browser attempt without an outbound token exchange.
	check("GET", "localhost:17863", "/oauth/twitch?state="+state+"&error=access_denied", 200)
	check("GET", "localhost:17863", "/oauth/twitch?state="+state, 400)
}

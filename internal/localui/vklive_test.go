package localui

import (
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/app"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/config"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

func TestVKSingleUseCallbackWithoutConsoleCookie(t *testing.T) {
	st, err := config.Open(t.TempDir(), false)
	if err != nil {
		t.Fatal(err)
	}
	cfg := st.Settings()
	cfg.Extra = map[string]string{"vklive": "chan"}
	if err = st.Update(&cfg, map[string]string{"vklive/account": "client"}, true); err != nil {
		t.Fatal(err)
	}
	launch := make(chan string, 1)
	a := app.NewAtPort(st, func(link string) error { launch <- link; return nil }, 17863)
	defer a.Close()
	server := New(a, "127.0.0.1:17863", func() {})
	room, err := a.ConnectRoom(t.Context(), "default", "https://live.vkvideo.ru/chan", true)
	if err != nil || room.Next != "connecting" {
		t.Fatal(room, err)
	}
	var state string
	select {
	case link := <-launch:
		u, err := url.Parse(link)
		if err != nil || u.Query().Has("scope") || u.Query().Get("state") == "" {
			t.Fatal("auto-connect requested stream access")
		}
		state = u.Query().Get("state")
	case <-time.After(3 * time.Second):
		t.Fatal("no sign-in attempt")
	}
	const origin = "http://127.0.0.1:17863"
	const path = "/oauth/vklive"
	deny := "state=" + state + "&error=access_denied"
	check := func(source, site, header, query, body string, want int) {
		t.Helper()
		r := httptest.NewRequest("POST", origin+path+query, strings.NewReader(body))
		r.Header.Set("Origin", source)
		r.Header.Set("Sec-Fetch-Site", site)
		r.Header.Set("X-VK-Callback", header)
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		w := httptest.NewRecorder()
		server.ServeHTTP(w, r)
		if w.Code != want || strings.Contains(w.Body.String(), state) || strings.Contains(w.Body.String(), "private") || w.Header().Get("Set-Cookie") != "" || w.Header().Get("Cache-Control") != "no-store" {
			t.Fatal("fragment validation", w.Code)
		}
	}
	for _, source := range []string{"", "null", "http://localhost:17863", "https://other.invalid"} {
		check(source, "same-origin", "1", "", deny, 403)
	}
	check(origin, "cross-site", "1", "", deny, 403)
	check(origin, "same-origin", "", "", deny, 403)
	check(origin, "same-origin", "1", "?code=private", deny, 403)
	check(origin, "same-origin", "1", "", deny+"&access_token=private", 400)
	check(origin, "same-origin", "1", "", deny+"&state=x", 400)
	check(origin, "same-origin", "1", "", "state=x&error=denied", 400)
	check(origin, "same-origin", "1", "", deny+strings.Repeat("a", 16384), 400)
	check(origin, "same-origin", "1", "", deny, 204)
	check(origin, "same-origin", "1", "", deny, 400)
}

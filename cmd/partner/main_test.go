package main

import (
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/partner"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestSelectServices(t *testing.T) {
	vars := map[string]string{"PARTNER_ORIGIN": "https://example.org"}
	makeService := func(want bool) *http.ServeMux {
		t.Helper()
		m := http.NewServeMux()
		s, err := configure(m, func(k string) string { return vars[k] })
		if (err == nil) != want {
			t.Fatal("setup", err)
		}
		if want {
			s.cleanup(true)
		}
		return m
	}
	makeService(false)
	vars["KICK_CHANNEL"] = "channel"
	makeService(false)
	vars["KICK_CLIENT_ID"] = "app"
	vars["KICK_CLIENT_SECRET"] = "example"
	vars["KICK_PAIR_KEY"] = partner.Key()
	kickOnly := makeService(true)
	has := func(m *http.ServeMux, path string) bool {
		_, route := m.Handler(httptest.NewRequest("POST", path, nil))
		return route != ""
	}
	if !has(kickOnly, "/kick/events") || has(kickOnly, "/bili/begin") {
		t.Fatal("unexpected service")
	}
	vars["PARTNER_KEY"] = vars["KICK_PAIR_KEY"]
	vars["BILI_APPROVED"] = "true"
	vars["BILI_CLIENT_ID"] = "app"
	vars["BILI_CLIENT_SECRET"] = "example"
	vars["BILI_BIZ_CODE"] = "demo"
	vars["BILI_AREA_ID"] = "2"
	makeService(false)
	vars["PARTNER_KEY"] = partner.Key()
	both := makeService(true)
	if !has(both, "/kick/connect") || !has(both, "/bili/events") {
		t.Fatal("expected both services")
	}
	delete(vars, "KICK_CHANNEL")
	delete(vars, "KICK_CLIENT_ID")
	delete(vars, "KICK_CLIENT_SECRET")
	if has(makeService(true), "/kick/events") {
		t.Fatal("enabled unrelated service")
	}
}

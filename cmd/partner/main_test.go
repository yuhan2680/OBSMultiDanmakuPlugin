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
	vars["KICK_REWARDS"] = "on"
	makeService(false)
	vars["KICK_REWARDS"] = "true"
	makeService(true)
	delete(vars, "KICK_REWARDS")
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
	vars["DOUYIN_WEB_ROOM"] = "123456"
	vars["DOUYIN_ROOM_ID"] = "1234567890123456789"
	vars["DOUYIN_PUSH_SECRET"] = "callback"
	vars["DOUYIN_PAIR_KEY"] = partner.Key()
	makeService(false)
	vars["DOUYIN_APPROVED"] = "true"
	dy := makeService(true)
	if !has(dy, "/douyin/events") || has(dy, "/kuaishou/connect") {
		t.Fatal("unexpected interactive routing")
	}
	vars["KUAISHOU_APPROVED"] = "true"
	vars["KUAISHOU_WEB_ROOM"] = "channel"
	vars["KUAISHOU_ROOM_CODE"] = "bound"
	vars["KUAISHOU_AUTHOR_OPEN_ID"] = "approved"
	vars["KUAISHOU_APP_ID"] = "app"
	vars["KUAISHOU_APP_SECRET"] = "callback2"
	vars["KUAISHOU_PAIR_KEY"] = vars["DOUYIN_PAIR_KEY"]
	makeService(false)
	vars["KUAISHOU_PAIR_KEY"] = partner.Key()
	vars["HUYA_APP_ID"] = "app"
	makeService(false)
	vars["HUYA_WEB_ROOM"] = "channel"
	vars["HUYA_APPROVED"] = "true"
	vars["HUYA_PROFILE_ID"] = "broadcaster"
	vars["HUYA_EXT_UUID"] = "ext"
	vars["HUYA_ROOM_ID"] = "123456"
	vars["HUYA_APP_SECRET"] = "secret"
	vars["HUYA_PAIR_KEY"] = vars["KICK_PAIR_KEY"]
	makeService(false)
	vars["HUYA_PAIR_KEY"] = partner.Key()
	all := makeService(true)
	for _, path := range []string{"/kuaishou/connect", "/douyin/poll", "/kick/events", "/bili/begin", "/huya/events"} {
		if !has(all, path) {
			t.Error("missing isolated route", path)
		}
	}
	delete(vars, "KICK_CHANNEL")
	delete(vars, "KICK_CLIENT_ID")
	delete(vars, "KICK_CLIENT_SECRET")
	if has(makeService(true), "/kick/events") {
		t.Fatal("enabled unrelated service")
	}
}

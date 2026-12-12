package twitch

import (
	"encoding/json"
	"testing"

	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/chat"
)

func TestTwitchClear(t *testing.T) {
	for _, tc := range []struct {
		kind, extra, irc string
		scope            chat.ClearScope
		user             string
	}{
		{"channel.chat.clear", "", "@room-id=42 :tmi.twitch.tv CLEARCHAT #demo", chat.ClearRoom, ""},
		{"channel.chat.clear_user_messages", `,"target_user_id":"73"`, "@ban-duration=20;target-user-id=73 :tmi.twitch.tv CLEARCHAT #demo :abc", chat.ClearUser, "73"},
		{"channel.chat.clear_user_messages", "", "@room-id=42 :tmi.twitch.tv CLEARCHAT #demo :abc", 0, ""},
		{"channel.chat.clear", `,"target_user_id":"73"`, "@target-user-id= :tmi.twitch.tv CLEARCHAT #demo :abc", 0, ""},
	} {
		var m message
		raw := `{"metadata":{"message_id":"delivery","subscription_type":"` + tc.kind + `"},"payload":{"event":{"broadcaster_user_id":"42"` + tc.extra + `}}}`
		if err := json.Unmarshal([]byte(raw), &m); err != nil {
			t.Fatal(err)
		}
		irc, parsed := parseIRC(tc.irc)
		if !parsed {
			t.Fatal(tc.irc)
		}
		a, okA := m.event(user{ID: "42", Login: "demo"})
		b, okB := irc.event("demo")
		if okA != okB || okA != (tc.scope != 0) || (okA && (a != b || a.RoomID != "demo" || a.Clear != tc.scope || a.AuthorID != tc.user)) {
			t.Fatalf("inconsistent clearing %v %#v %v %#v", okA, a, okB, b)
		}
		if _, ok := m.event(user{ID: "other", Login: "demo"}); ok {
			t.Fatal("other owner")
		}
		if _, ok := irc.event("other"); ok {
			t.Fatal("other room")
		}
	}
	for _, invalid := range []string{
		"@ban-duration=20 :tmi.twitch.tv CLEARCHAT #demo",
		":abc!user@host CLEARCHAT #demo",
		":tmi.twitch.tv CLEARCHAT #demo abc",
	} {
		m, _ := parseIRC(invalid)
		if _, ok := m.event("demo"); ok {
			t.Fatal(invalid)
		}
	}
}

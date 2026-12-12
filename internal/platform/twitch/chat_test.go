package twitch

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/chat"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/platform/oauth"
)

func TestHelixValidationOwnChannelAndSubscription(t *testing.T) {
	var subscriptions []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer fixture" || r.Header.Get("Client-Id") != "app" {
			t.Error("credentials missing")
		}
		switch r.URL.Path {
		case "/validate":
			fmt.Fprint(w, `{"client_id":"app","user_id":"7","scopes":["user:read:chat"]}`)
		case "/users":
			fmt.Fprint(w, `{"data":[{"id":"7","login":"owner"}]}`)
		case "/chat/emotes":
			if r.Method != "GET" || r.URL.RawQuery != "broadcaster_id=7" {
				t.Error("wrong emote owner")
			}
			fmt.Fprint(w, `{"data":[{"id":"emotesv2_token","name":"ownerHello"}]}`)
		case "/eventsub/subscriptions":
			var s subscription
			err := json.NewDecoder(r.Body).Decode(&s)
			subscriptions = append(subscriptions, s.Type)
			if err != nil || r.Method != "POST" || s.Version != "1" || s.Condition.User != "7" || s.Condition.Broadcaster != "7" || s.Transport.Method != "websocket" || s.Transport.SessionID != "ws1" {
				t.Error("subscription mismatch")
			}
			w.WriteHeader(http.StatusAccepted)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	c := chat.Config{ClientID: "app", Secret: func(string) string { return `{"access_token":"fixture","token_type":"Bearer"}` }}
	a := api{clientID: c.ClientID, source: &oauth.Source{Ctx: t.Context(), Settings: c, Config: config(c)}, helix: srv.URL, validateURL: srv.URL + "/validate"}
	u, err := a.owner(t.Context(), "Owner")
	if err != nil {
		t.Fatal(err)
	}
	if err = a.subscribe(t.Context(), u.ID, "ws1"); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(subscriptions, []string{"channel.chat.message", "channel.chat.message_delete", "channel.chat.notification", "channel.chat.clear", "channel.chat.clear_user_messages"}) {
		t.Fatalf("subscriptions %v", subscriptions)
	}
	if _, err := a.owner(t.Context(), "other"); !errors.Is(err, chat.ErrAction) {
		t.Fatal("foreign channel accepted")
	}
	c.Room = "Owner"
	if got, err := a.channelEmotes(t.Context(), c); err != nil || len(got) != 1 || got[0].Name != "ownerHello" {
		t.Fatal("channel emotes", err)
	}
	c.Room = "other"
	if _, err := a.channelEmotes(t.Context(), c); !errors.Is(err, chat.ErrAction) {
		t.Fatal("foreign emote directory")
	}
	c.Room = "Owner"
	c.Mode = "irc"
	if _, err := a.channelEmotes(t.Context(), c); !errors.Is(err, ErrMissingScope) {
		t.Fatal("wrong chat grant", err)
	}
}

func TestEventSubMigrationAndRevocation(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 4*time.Second)
	defer cancel()
	initial := make(chan struct{})
	migrate := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := websocket.Accept(w, r, nil)
		if err != nil {
			return
		}
		defer conn.CloseNow()
		write := func(raw string) { _ = conn.Write(ctx, websocket.MessageText, []byte(raw)) }
		welcome := `{"metadata":{"message_type":"session_welcome"},"payload":{"session":{"id":"ws","keepalive_timeout_seconds":10}}}`
		revoke := `{"metadata":{"message_type":"revocation"},"payload":{"subscription":{"status":"authorization_revoked"}}}`
		msg := func(id string) string {
			return fmt.Sprintf(`{"metadata":{"message_id":"delivery-%[1]s","message_type":"notification","subscription_type":"channel.chat.message"},"payload":{"event":{"message_id":"%[1]s","broadcaster_user_id":"7","chatter_user_name":"雪","message":{"text":"こんにちは"}}}}`, id)
		}
		if r.URL.Path == "/next" {
			select {
			case <-ctx.Done():
				return
			case <-initial:
			}
			write(welcome)
			write(msg("one"))
			write(msg("two"))
			write(revoke)
			return
		}
		write(welcome)
		write(`{"metadata":{"message_type":"session_keepalive"}}`)
		write(`{"metadata":{"message_type":"session_reconnect"},"payload":{"session":{"reconnect_url":"wss://eventsub.wss.twitch.tv/ws?handoff=1"}}}`)
		select {
		case <-ctx.Done():
			return
		case <-migrate:
		}
		write(msg("one"))
		select {
		case <-ctx.Done():
			return
		case <-initial:
		}
		// The old server can close while the new server sends its welcome.
	}))
	defer server.Close()
	base := "ws" + strings.TrimPrefix(server.URL, "http")
	ws, err := open(ctx, base)
	if err != nil {
		t.Fatal(err)
	}
	var got []chat.Event
	err = events(ctx, ws, user{ID: "7", Login: "owner"}, func(ctx context.Context, u string) (socket, error) {
		if !validMigration(u) {
			return socket{}, errors.New("bad migration")
		}
		close(migrate)
		return open(ctx, base+"/next")
	}, func(e chat.Event) {
		got = append(got, e)
		if len(got) == 1 {
			close(initial)
		}
	})
	if !errors.Is(err, chat.ErrAction) {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0].EventID != "one" || got[1].EventID != "two" || got[1].AuthorName != "雪" {
		t.Fatalf("events %#v", got)
	}
	for _, u := range []string{"ws://eventsub.wss.twitch.tv", "wss://foo.twitch.tv.example.com", "wss://twitch.tv@host.example"} {
		if validMigration(u) {
			t.Fatalf("accepted migration %q", u)
		}
	}
}

func TestEventSubRichChat(t *testing.T) {
	for _, tt := range []struct{ subscription, fields, kind, units, related string }{
		{"channel.chat.message", `"message":{"text":"Nice Kappa", "fragments":[{"text":"Kappa","emote":{"id":"25"}}]},"badges":[{"set_id":"vip","id":"1"}],"cheer":{"bits":100},"reply":{"parent_message_id":"abc"}`, "cheer", "100 Bits", "abc"},
		{"channel.chat.notification", `"notice_type":"shared_chat_sub","system_message":"Alice subscribed.","message":{"text":"Hi"}`, "subscription", "", ""},
		{"channel.chat.message_delete", `"target_user_name":"Alice","target_user_id":"3"`, "deletion", "", "e1"},
	} {
		raw := fmt.Sprintf(`{"metadata":{"message_id":"delivery","subscription_type":%q},"payload":{"event":{"message_id":"e1","broadcaster_user_id":"7",%s}}}`, tt.subscription, tt.fields)
		var m message
		if err := json.Unmarshal([]byte(raw), &m); err != nil {
			t.Fatal(err)
		}
		ev, ok := m.event(user{ID: "7", Login: "owner"})
		if !ok || ev.Kind != tt.kind || ev.SourceUnits != tt.units || ev.RelatedID != tt.related {
			t.Fatalf("%s: %#v", tt.subscription, ev)
		}
		if tt.kind == "cheer" && (ev.Emotes != "Kappa (25)" || ev.Badges != "vip/1") {
			t.Fatal(ev)
		}
		if tt.kind == "deletion" && ev.EventID == ev.RelatedID {
			t.Fatal("deletion collides with message")
		}
		if _, ok := m.event(user{ID: "99", Login: "other"}); ok {
			t.Fatal("accepted foreign channel")
		}
	}
}

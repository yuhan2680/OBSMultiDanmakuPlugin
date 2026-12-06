package twitch

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/chat"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/platform/oauth"
)

func TestHelixValidationOwnChannelAndSubscription(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer fixture" || r.Header.Get("Client-Id") != "app" {
			t.Error("credentials missing")
		}
		switch r.URL.Path {
		case "/validate":
			fmt.Fprint(w, `{"client_id":"app","user_id":"7","scopes":["user:read:chat"]}`)
		case "/users":
			fmt.Fprint(w, `{"data":[{"id":"7","login":"owner"}]}`)
		case "/eventsub/subscriptions":
			var s subscription
			err := json.NewDecoder(r.Body).Decode(&s)
			if err != nil || r.Method != "POST" || s.Type != "channel.chat.message" || s.Version != "1" || s.Condition.User != "7" || s.Condition.Broadcaster != "7" || s.Transport.Method != "websocket" || s.Transport.SessionID != "ws1" {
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
	if _, err := a.owner(t.Context(), "other"); !errors.Is(err, chat.ErrAction) {
		t.Fatal("foreign channel accepted")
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

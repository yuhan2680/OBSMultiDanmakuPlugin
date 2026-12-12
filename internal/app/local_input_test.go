package app

import (
	"bytes"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/chat"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/config"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/rooms"
)

func openLocalPair(t *testing.T, a *App, id, room, mode string) LocalPair {
	t.Helper()
	r, err := rooms.Extra(id, room)
	if err != nil {
		t.Fatal(err)
	}
	choice := &ProtocolChoice{Revision: a.store.Revision(), Platform: id, Room: room, Expected: a.store.Settings().ExtraMode(id), Mode: mode}
	got, err := a.ConnectSelectedRoom(t.Context(), "default", r.URL, true, false, choice)
	if err != nil || got.Next != "connecting" {
		t.Fatal("connection failed", got, err)
	}
	for end := time.Now().Add(4 * time.Second); time.Now().Before(end); {
		if pair, err := a.LocalPair("default", id, room, mode); err == nil {
			return pair
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("timed out waiting for listener")
	return LocalPair{}
}

func postLocal(t *testing.T, address, body, origin string, expect int) {
	t.Helper()
	client := http.Client{Transport: &http.Transport{DisableKeepAlives: true}, Timeout: 3 * time.Second}
	req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, address, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	if origin != "" {
		req.Header.Set("Origin", origin)
	}
	res, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if res.StatusCode != expect {
		t.Fatalf("local post = %d, want %d", res.StatusCode, expect)
	}
}
func localHistory(t *testing.T, a *App, id string, n int) []chat.Event {
	t.Helper()
	for end := time.Now().Add(3 * time.Second); time.Now().Before(end); {
		events := a.Events.Snapshot(id)
		if len(events) >= n {
			return events
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("missing local events")
	return nil
}
func closedLocalPort(t *testing.T, raw string) {
	t.Helper()
	u, _ := url.Parse(raw)
	if u.Hostname() != "127.0.0.1" {
		t.Fatal("external listener")
	}
	// Windows may delay a refused dial. Rebinding provides a positive check.
	ln, err := net.Listen("tcp4", u.Host)
	if err != nil {
		t.Fatal("listener not released", err)
	}
	ln.Close()
}
func newLocalFixture(t *testing.T) *App {
	t.Helper()
	store, err := config.Open(t.TempDir(), false)
	if err != nil {
		t.Fatal(err)
	}
	a := New(store, nil)
	t.Cleanup(a.Close)
	return a
}

func TestNAirHTTPRelation(t *testing.T) {
	a := newLocalFixture(t)
	const room = "lv123456"
	pair := openLocalPair(t, a, "niconico", room, "nair")
	if _, err := a.LocalPair("other", "niconico", room, "nair"); err == nil {
		t.Fatal("foreign profile")
	}
	if _, err := a.LocalPair("default", "niconico", room, "local"); err == nil {
		t.Fatal("wrong pairing mode")
	}
	var key localBatch
	if json.Unmarshal([]byte(pair.Body), &key) != nil || len(key.Session) != 43 || strings.Contains(pair.URL, key.Session) || strings.Contains(pair.URL, "{userId}") {
		t.Fatal("invalid template")
	}
	for _, v := range []any{a.Status(), a.Form(), a.ExportSettings(), a.Diagnostics()} {
		data, _ := json.Marshal(v)
		if bytes.Contains(data, []byte(key.Session)) {
			t.Fatal("paired key exposed")
		}
	}
	message := "初見です + 直播 \"x\" & ? 3\\4\n🎵"
	build := func(kind, id, anon string) string {
		return strings.NewReplacer("{id}", id, "{type}", kind, "{isPremium}", "true", "{isOwner}", "false", "{isAnonymous}", anon, "{name}", url.QueryEscape("Alice"), "{comment}", url.QueryEscape(message)).Replace(pair.URL)
	}
	target := build("normal", "1", "true")
	postLocal(t, target, pair.Body, "https://web.example", 403)
	postLocal(t, target, strings.ReplaceAll(pair.Body, key.Session, "old"), "", 403)
	postLocal(t, target, strings.ReplaceAll(pair.Body, room, "lv456"), "", 403)
	postLocal(t, target+"&name=other", pair.Body, "", 400)
	postLocal(t, build("invisible", "0", "false"), pair.Body, "", 204)
	postLocal(t, target, pair.Body, "null", 204)
	postLocal(t, target, pair.Body, "null", 204)
	postLocal(t, build("gift", "", ""), pair.Body, "", 204)
	postLocal(t, build("operator", "3", "false"), pair.Body, "", 204)
	postLocal(t, build("nicoad", "4", "false"), pair.Body, "", 204)
	events := localHistory(t, a, "niconico", 4)
	if len(events) != 4 || events[0].Text != message || events[0].AuthorName != "匿名" || events[0].Badges != "Premium" ||
		events[1].Kind != "gift" || events[2].AuthorName != "Alice" || !strings.Contains(events[2].Badges, "配信者") || events[3].Kind != "promotion" {
		t.Fatalf("wrong N Air history: %#v", events)
	}
	for _, e := range events {
		if e.Protocol != "nair" || e.RoomID != room {
			t.Fatal("misattributed")
		}
	}
	if err := a.ExtraAction("default", "niconico", room, "disconnect"); err != nil {
		t.Fatal(err)
	}
	closedLocalPort(t, pair.URL)
	if _, err := a.LocalPair("default", "niconico", room, "nair"); err == nil {
		t.Fatal("stale setup")
	}
	next := openLocalPair(t, a, "niconico", room, "nair")
	nextURL := strings.Split(next.URL, "?")[0] + "?" + strings.Split(target, "?")[1]
	postLocal(t, nextURL, pair.Body, "", 403)
}

func TestLocalInputScope(t *testing.T) {
	a := newLocalFixture(t)
	for _, site := range rooms.Sites {
		t.Run(site.ID, func(t *testing.T) {
			pair := openLocalPair(t, a, site.ID, site.Example, "local")
			var batch localBatch
			if err := json.Unmarshal([]byte(pair.Body), &batch); err != nil {
				t.Fatal(err)
			}
			post := func(in localBatch, origin string, want int) {
				b, _ := json.Marshal(in)
				postLocal(t, pair.URL, string(b), origin, want)
			}
			msg := BrowserEntry{EventID: "a", Text: "live", Author: "Alice", Badges: "Gold", Emotes: ":hi:"}
			gift := BrowserEntry{EventID: "b", Kind: "gift", Text: "test", SourceUnits: "× 2", Amount: &chat.Money{Decimal: "12345678901234567.90", Currency: "TWD"}}
			batch.Events = []BrowserEntry{msg, gift}
			other := batch
			other.Platform = "twitch"
			post(other, "", 403)
			post(batch, "null", 403)
			invalid := batch
			invalid.Events = []BrowserEntry{{EventID: "forbidden", Text: "partial"}, {Kind: "redacted"}}
			post(invalid, "", 400)
			post(batch, "", 204)
			post(batch, "", 204)
			batch.Events = []BrowserEntry{{Kind: "deletion", RelatedID: "a"}}
			post(batch, "", 204)
			var es []chat.Event
			for end := time.Now().Add(3 * time.Second); time.Now().Before(end); {
				es = a.Events.Snapshot(site.ID)
				if len(es) > 0 && es[len(es)-1].Kind == "deletion" {
					break
				}
				time.Sleep(10 * time.Millisecond)
			}
			if len(es) != 2 || es[0].Kind != "gift" || es[0].Protocol != "local" || es[0].Amount == nil || es[0].Amount.Decimal != gift.Amount.Decimal || es[1].Kind != "deletion" {
				t.Fatalf("invalid events: %#v", es)
			}
			if err := a.ExtraAction("default", site.ID, site.Example, "remove"); err != nil {
				t.Fatal(err)
			}
			closedLocalPort(t, pair.URL)
		})
	}
}

func TestLocalInputLimits(t *testing.T) {
	key := localBatch{Session: config.Random(), Version: 1, Room: "channel", Platform: "kick"}
	sink := localInput{host: "127.0.0.1:9000", mode: "local", key: key, queue: make(chan []chat.Event, 1)}
	key.Events = []BrowserEntry{{Text: "test"}}
	content, _ := json.Marshal(key)
	attempt := func(b []byte, host, peer, method string, code int) {
		r := httptest.NewRequest(method, "/events", bytes.NewReader(b))
		r.RemoteAddr, r.Host = peer, host
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		sink.ServeHTTP(w, r)
		if w.Code != code {
			t.Errorf("want %d got %d", code, w.Code)
		}
	}
	local := "127.0.0.1:51234"
	attempt(content, "example.org", local, "POST", 403)
	attempt(content, sink.host, "192.0.2.1:9090", "POST", 403)
	attempt(content, sink.host, local, "GET", 405)
	attempt(bytes.Repeat([]byte{32}, 65537), sink.host, local, "POST", 413)
	attempt(append(content, []byte("{}")...), sink.host, local, "POST", 400)
	attempt(content, sink.host, local, "POST", 204)
	attempt(content, sink.host, local, "POST", 429)
}

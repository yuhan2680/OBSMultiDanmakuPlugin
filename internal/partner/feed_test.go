package partner

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/chat"
)

func feedFixture(t *testing.T) (*Feed, *httptest.Server, *atomic.Bool) {
	t.Helper()
	active := new(atomic.Bool)
	f := &Feed{Platform: "test", Room: "room", PairKey: Key(), Start: func(context.Context) error {
		if active.Swap(true) {
			t.Error("overlapping upstream")
		}
		return nil
	}, Stop: func(context.Context) error { active.Store(false); return nil }}
	mux := http.NewServeMux()
	f.Register(mux)
	svc := httptest.NewTLSServer(Private(mux))
	t.Cleanup(svc.Close)
	return f, svc, active
}

func TestFeedLifecycle(t *testing.T) {
	f, svc, active := feedFixture(t)
	base := svc.URL + "/test"
	post := func(action, key string, req, res any) error {
		return Post(t.Context(), svc.Client(), base+"/"+action, key, req, res)
	}
	var token hello
	if !errors.Is(post("connect", Key(), hello{Room: "room"}, &token), ErrRejected) || !errors.Is(post("connect", f.PairKey, hello{Room: "unrelated"}, &token), ErrRejected) || active.Load() {
		t.Fatal("opened wrong room")
	}
	if err := post("connect", f.PairKey, hello{Room: "room"}, &token); err != nil || !ValidKey(token.Session) || !active.Load() {
		t.Fatal("connect", err)
	}
	if err := post("connect", f.PairKey, hello{Room: "room"}, &hello{}); !errors.Is(err, ErrRejected) {
		t.Fatal("second reader")
	}
	if err := f.Cleanup(false); err != nil || !active.Load() {
		t.Fatal("premature cleanup")
	}
	send := func(id string) { f.Publish(chat.Event{Platform: "test", RoomID: "room", EventID: id, Text: "hello"}) }
	f.Publish(chat.Event{Platform: "test", RoomID: "unrelated", Text: "no"})
	f.Publish(chat.Event{Platform: "foreign", RoomID: "room", Text: "no"})
	send(strings.Repeat("X", maxEvent+1))
	for n := 0; n < maxQueue+3; n++ {
		send(fmt.Sprint(n))
	}
	if err := post("poll", f.PairKey, batch{}, &batch{}); !errors.Is(err, ErrExpired) {
		t.Fatal("pairing key used as session")
	}
	var page, again batch
	if err := post("poll", token.Session, batch{}, &page); err != nil || page.Skipped != 3 || len(page.Events) == 0 || page.Events[0].EventID != "3" {
		t.Fatal("missed overflow", err, page.Skipped, len(page.Events))
	}
	if err := post("poll", token.Session, batch{}, &again); err != nil || again.Cursor != page.Cursor || len(again.Events) != len(page.Events) {
		t.Fatal("lost response not replayable")
	}
	for page.Cursor != maxQueue+3 {
		var next batch
		if err := post("poll", token.Session, batch{Cursor: page.Cursor}, &next); err != nil || next.Cursor <= page.Cursor || next.Skipped != 0 {
			t.Fatal("bad cursor", err)
		}
		page = next
	}
	send("next")
	var last batch
	if err := post("poll", token.Session, batch{Cursor: page.Cursor}, &last); err != nil || len(last.Events) != 1 || last.Events[0].EventID != "next" {
		t.Fatal("ack", err)
	}
	f.mu.Lock()
	if len(f.buffer) != 1 {
		t.Error("retained acknowledged content")
	}
	f.lastPoll = time.Now().Add(-2 * lease)
	f.mu.Unlock()
	if f.Cleanup(false) != nil || active.Load() {
		t.Fatal("orphan cleanup")
	}
	if err := post("poll", token.Session, batch{}, &last); !errors.Is(err, ErrExpired) {
		t.Fatal("old session active")
	}
	if err := post("connect", f.PairKey, hello{Room: "room"}, &token); err != nil {
		t.Fatal(err)
	}
	send("new")
	var reset batch
	if err := post("poll", token.Session, batch{}, &reset); err != nil || len(reset.Events) != 1 || reset.Cursor != 1 || reset.Events[0].EventID != "new" {
		t.Fatal("mixed session")
	}
	if err := post("disconnect", token.Session, struct{}{}, &struct{}{}); err != nil || active.Load() {
		t.Fatal(err)
	}
}

func TestPassiveFeed(t *testing.T) {
	f, svc, active := feedFixture(t)
	f.Passive = true
	cfg := chat.Config{Room: "room", ClientID: svc.URL, Secret: func(k string) string { return f.PairKey }}
	for i := 0; i < 2; i++ {
		ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
		var states []string
		var ids []string
		err := receive(ctx, "test", cfg, func(e chat.Event) {
			ids = append(ids, e.EventID)
			if len(ids) == 2 {
				cancel()
			}
		}, func(state, detail string) {
			states = append(states, state)
			if detail == "" {
				t.Error("missing explanation")
			}
			if state == "CONNECTING" {
				for _, id := range []string{"one", "one", "two"} {
					f.Publish(chat.Event{Platform: "test", RoomID: "room", EventID: id, Text: "hello"})
				}
			}
		}, svc.Client().Transport)
		cancel()
		if !errors.Is(err, context.Canceled) || active.Load() || strings.Join(states, ",") != "CONNECTING,CONNECTED" || strings.Join(ids, ",") != "one,two" {
			t.Fatalf("pass %d: %v %v %v", i, err, states, ids)
		}
	}
}
func TestFeedDesktop(t *testing.T) {
	f, svc, active := feedFixture(t)
	ctx, cancel := context.WithTimeout(t.Context(), 4*time.Second)
	defer cancel()
	c := chat.Config{Room: "room", ClientID: svc.URL, Secret: func(k string) string {
		if k != "credential" {
			t.Fatal("unexpected secret")
		}
		return f.PairKey
	}}
	delivered := 0
	err := receive(ctx, "test", c, func(e chat.Event) {
		if e.EventID != "hello" || e.MixSession != "" {
			t.Error("wrong event")
		}
		delivered++
		cancel()
	}, func(state, detail string) {
		if state != "CONNECTED" || detail != "" {
			t.Error("unavailable")
		}
		f.Publish(chat.Event{Platform: "test", RoomID: "room", EventID: "hello", MixSession: "other", Text: "hi"})
		f.Publish(chat.Event{Platform: "test", RoomID: "room", EventID: "late"})
	}, svc.Client().Transport)
	if !errors.Is(err, context.Canceled) || delivered != 1 || active.Load() {
		t.Fatal(err, delivered, active.Load())
	}
	c.ClientID = "http://example.org"
	if err = receive(t.Context(), "test", c, nil, nil, nil); !errors.Is(err, chat.ErrAction) {
		t.Fatal("plaintext origin", err)
	}
}

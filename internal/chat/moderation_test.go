package chat

import (
	"encoding/json"
	"strconv"
	"testing"
	"time"
)

func TestRoomAndUserModeration(t *testing.T) {
	b := NewBuffer()
	_, stale, stop := b.Subscribe()
	defer stop()
	old := Event{Platform: "twitch", RoomID: "one", EventID: "first", AuthorID: "4", AuthorName: "remove-me",
		Text: "removed", Badges: "hidden", Emotes: "unlisted", RelatedID: "parent", Amount: &Money{Decimal: "5", Currency: "USD"}}
	b.Publish(old)
	received := b.ring[0].ReceivedAt
	for _, e := range []Event{
		{Platform: "twitch", RoomID: "one", AuthorID: "42", EventID: "second"},
		{Platform: "twitch", RoomID: "two", AuthorID: "4", EventID: "first"},
		{Platform: "kick", RoomID: "one", AuthorID: "4", EventID: "first"},
	} {
		b.Publish(e)
	}
	for _, e := range []Event{
		{Platform: "twitch", RoomID: "one", Clear: ClearUser},
		{Platform: "twitch", Clear: ClearRoom},
		{RoomID: "one", Clear: ClearRoom},
		{Platform: "twitch", RoomID: "one", Clear: 99},
	} {
		b.Publish(e)
	}
	if len(stale) != 4 {
		t.Fatal("invalid purge accepted")
	}
	var untrusted Event
	if json.Unmarshal([]byte(`{"platform":"twitch","roomID":"one","clear":1}`), &untrusted) != nil || untrusted.Clear != 0 {
		t.Fatal("JSON input can clear chat")
	}
	b.Publish(Event{Platform: "twitch", RoomID: "one", Clear: ClearUser, AuthorID: "4"})
	if _, ok := <-stale; ok {
		t.Fatal("queued older events delivered")
	}
	if b.ring[0] != (Event{Platform: "twitch", RoomID: "one", EventID: "first", Kind: "redacted", ReceivedAt: received}) {
		t.Fatal("removed data still present")
	}
	b.Publish(old)
	h, pending, unsubscribe := b.Subscribe()
	defer unsubscribe()
	if len(h) != 3 || h[0].AuthorID != "42" || h[1].RoomID != "two" || h[2].Platform != "kick" {
		t.Fatalf("wrong user scope: %+v", h)
	}
	next := old
	next.EventID = "new"
	b.Publish(next)
	b.Publish(Event{Platform: "twitch", RoomID: "one", Kind: "deletion", EventID: "delete", RelatedID: "absent"})
	b.Publish(Event{Platform: "twitch", RoomID: "one", Clear: ClearRoom})
	if _, ok := <-pending; ok {
		t.Fatal("stale delivery after clearing all")
	}
	b.Publish(old)
	b.Publish(next)
	b.Publish(Event{Platform: "twitch", RoomID: "one", EventID: "absent"})
	h, _, done := b.Subscribe()
	defer done()
	if len(h) != 2 || h[0].RoomID != "two" || h[1].Platform != "kick" {
		t.Fatal("wrong room scope")
	}
	for i := range Limit {
		b.Publish(Event{Platform: "kick", RoomID: "test", EventID: strconv.Itoa(i)})
	}
	if len(b.retracted) != 0 || len(b.seen) != Limit {
		t.Fatal("moderation identity leaked after ring rotation")
	}
}

func TestSilentItemRemoval(t *testing.T) {
	for _, first := range []bool{false, true} {
		b := NewBuffer()
		_, stale, stop := b.Subscribe()
		msg := Event{Platform: "youtube", RoomID: "video", EventID: "same-id", AuthorID: "private", Text: "withdrawn", Kind: "text"}
		removed := Event{Platform: "youtube", RoomID: "video", Clear: ClearItem, RelatedID: "same-id",
			EventID: "ignored", Text: "must not be retained", AuthorID: "private"}
		if !first {
			b.Publish(msg)
		}
		b.Publish(removed)
		if _, ok := <-stale; ok {
			t.Fatal("a queued event survived removal")
		}
		stop()
		count := b.size
		_, live, closeLive := b.Subscribe()
		for range 5 {
			b.Publish(msg)
			b.Publish(removed)
		}
		b.Publish(Event{Clear: ClearItem, Platform: "youtube", RoomID: "video"})
		b.Publish(Event{Clear: ClearItem, RelatedID: "other", RoomID: "video"})
		b.Expire(time.Now().Add(28 * 24 * time.Hour))
		if b.size != count || len(b.retracted) != 1 {
			t.Fatal("duplicate or expired tombstone", b.size, count)
		}
		for _, e := range b.ring[:count] {
			if e.Kind != "redacted" || e.AuthorID != "" || e.Text != "" || e.EventID == "ignored" || e.ReceivedAt.IsZero() {
				t.Fatal("retained original or private fields")
			}
		}
		select {
		case <-live:
			t.Fatal("duplicate removal disturbed the new reader")
		default:
		}
		closeLive()
		foreign := msg
		foreign.RoomID = "other"
		b.Publish(foreign)
		foreign.Platform, foreign.RoomID = "twitch", "video"
		b.Publish(foreign)
		h, _, done := b.Subscribe()
		done()
		if len(h) != 2 || h[0].RoomID != "other" || h[1].Platform != "twitch" {
			t.Fatal("removal escaped its room")
		}
		foreign.Platform = "bilibili"
		b.Publish(foreign)
		b.Expire(time.Now().Add(30 * 24 * time.Hour))
		if b.size != 1 || len(b.retracted) != 0 || len(b.seen) != 1 || len(b.Snapshot("bilibili")) != 1 {
			t.Fatal("expired tombstone retained")
		}
	}
}

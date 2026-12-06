package chat

import (
	"strconv"
	"testing"
)

func TestBufferIsolationAndBound(t *testing.T) {
	b := NewBuffer()
	_, slow, stop := b.Subscribe()
	defer stop()
	for i := range Limit + 10 {
		b.Publish(Event{Platform: "twitch", RoomID: "a", EventID: strconv.Itoa(i), Text: "你好"})
	}
	// A stalled browser is disconnected and can recover from the snapshot.
	for range slow {
	}
	b.Publish(Event{Platform: "twitch", RoomID: "a", EventID: "100", Text: "duplicate"})
	b.Publish(Event{Platform: "youtube", RoomID: "a", EventID: "100", Text: "independent"})
	h, _, unsub := b.Subscribe()
	defer unsub()
	if len(h) != Limit || h[0].EventID != "11" || h[Limit-1].Text != "independent" {
		t.Fatal("snapshot or scoped dedupe mismatch")
	}
	b.Clear("twitch")
	h, _, unsub = b.Subscribe()
	defer unsub()
	if len(h) != 1 || h[0].Platform != "youtube" {
		t.Fatal("clear crossed platform boundary")
	}
}
func TestRetractionIsScopedAndSuppressesReplay(t *testing.T) {
	b := NewBuffer()
	first := Event{Platform: "bilibili", RoomID: "R", EventID: "example", Kind: "super_chat", Text: "private-original", Amount: &Money{Decimal: "1.01", Currency: "CNY"}}
	b.Publish(first)
	other := first
	other.RoomID = "S"
	b.Publish(other)
	_, reader, unsubscribe := b.Subscribe()
	defer unsubscribe()
	b.Publish(Event{Platform: "bilibili", RoomID: "R", Kind: "deletion", RelatedID: "example", Text: "已撤回"})
	if _, ok := <-reader; ok {
		t.Fatal("client did not receive a fresh snapshot")
	}
	b.Publish(first)
	items, _, stop := b.Subscribe()
	defer stop()
	if len(items) != 2 || items[0].RoomID != "S" || items[0].Text != first.Text || items[1].Kind != "deletion" {
		t.Fatal(items)
	}
	b.Clear("bilibili")
	b.Publish(first)
	items, _, stop = b.Subscribe()
	defer stop()
	if len(items) != 1 || items[0].Text != first.Text {
		t.Fatal("clear retained stale tombstones")
	}
}

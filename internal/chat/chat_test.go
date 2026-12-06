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

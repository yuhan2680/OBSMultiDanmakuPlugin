package chat

import (
	"testing"
)

func TestGiftStreakKeepsIdentityAndTimestamps(t *testing.T) {
	b := NewBuffer()
	old := Event{Platform: "youtube", RoomID: "video", Protocol: "web", EventID: "A", AuthorID: "user", AuthorName: "Ada", Kind: "gift", Text: "gift", SourceUnits: "10 Jewels", GiftCombo: 1, Updated: true}
	b.Publish(old)
	h, ch, done := b.Subscribe()
	defer done()
	if len(h) != 1 || h[0].Updated {
		t.Fatal(h)
	}
	first := h[0]
	current := old
	current.GiftCombo, current.SourceUnits = 3, "20 Jewels · 连击 ×3"
	for _, change := range []func(*Event){
		func(e *Event) { e.Protocol = "official" },
		func(e *Event) { e.AuthorID = "another" },
		func(e *Event) { e.AuthorName = "another" },
		func(e *Event) { e.Text = "new message" },
		func(e *Event) { e.Kind = "text" },
		func(e *Event) { e.SourceUnits = "" },
		func(e *Event) { e.Amount = &Money{Decimal: "2", Currency: "JPY"} },
	} {
		other := current
		change(&other)
		b.Publish(other)
	}
	b.Publish(current)
	b.Publish(current)
	current.GiftCombo, current.SourceUnits = 2, "15 Jewels"
	b.Publish(current)
	if len(ch) != 1 {
		t.Fatalf("wanted one change, got %d", len(ch))
	}
	got := <-ch
	first.GiftCombo, first.SourceUnits, first.Updated = 3, "20 Jewels · 连击 ×3", true
	if got != first {
		t.Fatal("update altered other fields", got)
	}
	first.Updated = false
	h, _, stop := b.Subscribe()
	stop()
	if len(h) != 1 || h[0] != first {
		t.Fatal("snapshot retained a live hint or was reordered", h)
	}
	b.Publish(Event{Platform: old.Platform, RoomID: old.RoomID, Clear: ClearUser, AuthorID: old.AuthorID})
	current.GiftCombo = 5
	b.Publish(current)
	h, _, stop = b.Subscribe()
	stop()
	if len(h) > 0 {
		t.Fatal("streak resurrected after clear")
	}
}

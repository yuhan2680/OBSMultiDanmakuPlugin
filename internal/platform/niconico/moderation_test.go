package niconico

import (
	"bytes"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/chat"
)

func ssngFrame(origin uint64, id, stamp bool, update []byte) []byte {
	var meta []byte
	if id {
		meta = append(meta, data(1, []byte("operation"))...)
	}
	if stamp {
		meta = append(meta, data(2, num(1, 120))...)
	}
	if origin != 0 {
		meta = append(meta, data(3, data(1, num(1, origin)))...)
	}
	return append(data(1, meta), data(2, data(19, update))...)
}

func TestNicoModerationRequiresVerifiedUserRule(t *testing.T) {
	join := func(fields ...[]byte) []byte { return bytes.Join(fields, nil) }
	add := join(num(2, 66), num(4, 0), data(5, []byte("u1")))
	bad := [][]byte{
		ssngFrame(0, true, true, add), ssngFrame(98, true, true, add), ssngFrame(99, false, true, add), ssngFrame(99, true, false, add),
	}
	for _, update := range [][]byte{
		nil, {0xff}, num(1, 0), join(num(4, 0), data(5, []byte("u"))),
		join(num(2, 9), num(4, 0), data(3, num(1, 99))),
		join(num(2, 9), data(5, []byte("u1"))), join(add, num(1, 1)), join(add, num(1, 2)),
		join(add, num(4, 1)), join(add, num(4, 2)), join(add, data(4, []byte("0"))),
		join(add, data(5, []byte("u1\n"))), join(add, data(5, []byte(strings.Repeat("a", 129)))),
	} {
		bad = append(bad, ssngFrame(99, true, true, update))
	}
	for i, packet := range bad {
		if err := message(packet, "lv99", func(chat.Event) { t.Fatal("untrusted rule", i) }); err != nil {
			t.Fatal(i, err)
		}
	}
	for _, rule := range [][]byte{add, join(num(1, 0), add)} {
		events := 0
		if err := message(ssngFrame(99, true, true, rule), "lv99", func(e chat.Event) {
			events++
			if e.Clear != chat.ClearUserComments || e.AuthorID != "u1" || e.PublishedAt.Unix() != 120 || e.RoomID != "lv99" || e.Platform != "niconico" || e.Text != "" {
				t.Fatal("unexpected moderation")
			}
		}); err != nil || events != 1 {
			t.Fatal(events, err)
		}
	}
}

func TestNicoCommentBlockDoesNotDeleteGiftsOrLaterMessages(t *testing.T) {
	b := chat.NewBuffer()
	var cutoff commentCutoffs
	publish := func(e chat.Event) {
		e.Protocol = "web"
		if cutoff.accept(e) {
			b.Publish(e)
		}
	}
	base := chat.Event{Platform: "niconico", Protocol: "web", RoomID: "lv99", Kind: "text", Text: "body", AuthorID: "abc", PublishedAt: time.Unix(110, 0)}
	before := base
	before.EventID = "before"
	b.Publish(before)
	// Other rooms and other protocols own independent snapshots.
	for _, key := range []string{"other-room", "other-protocol", "other-user", "gift", "later", "undated"} {
		e := base
		e.EventID = key
		switch key {
		case "other-room":
			e.RoomID = "lv88"
		case "other-protocol":
			e.Protocol = "nair"
		case "other-user":
			e.AuthorID = "123"
		case "gift":
			e.Kind = "gift"
		case "later":
			e.PublishedAt = time.Unix(130, 0)
		case "undated":
			e.PublishedAt = time.Time{}
		}
		b.Publish(e)
	}
	_, pending, unsub := b.Subscribe()
	defer unsub()
	update := bytes.Join([][]byte{num(2, 404), num(4, 0), data(5, []byte("abc")), data(3, num(1, 123))}, nil)
	if err := message(ssngFrame(99, true, true, update), "lv99", publish); err != nil {
		t.Fatal(err)
	}
	select {
	case _, ok := <-pending:
		if ok {
			t.Fatal("block metadata escaped to subscriber")
		}
	default:
		t.Fatal("stale client did not refresh")
	}
	b.Publish(before)
	late := base
	late.EventID = "delayed"
	publish(late)
	late.Kind, late.EventID = "gift", "late-gift"
	publish(late)
	late.Kind, late.EventID, late.PublishedAt = "text", "after", time.Unix(160, 0)
	publish(late)
	snapshot, _, close := b.Subscribe()
	defer close()
	if len(snapshot) != 8 {
		t.Fatal("wrong retained messages", len(snapshot))
	}
	for _, e := range snapshot {
		if e.EventID == "before" || e.EventID == "delayed" || e.Clear != 0 || e.EventID == "operation" {
			t.Fatal("hidden data exposed")
		}
	}
}

func TestNicoOverlappingSegmentsBounded(t *testing.T) {
	var cutoffs commentCutoffs
	e := chat.Event{Clear: chat.ClearUserComments, PublishedAt: time.Unix(120, 0)}
	for i := 0; i < 1000; i++ {
		e.AuthorID = fmt.Sprint(i)
		if !cutoffs.accept(e) || cutoffs.accept(e) {
			t.Fatal(i)
		}
	}
	e.AuthorID = "0"
	if !cutoffs.accept(e) {
		t.Fatal("stale slot kept forever")
	}
}

package chat

import (
	"testing"
	"time"
)

func TestQuietStreamRetention(t *testing.T) {
	b := NewBuffer()
	_, queued, stop := b.Subscribe()
	defer stop()
	msg := Event{Platform: "twitch", RoomID: "same", EventID: "id", Kind: "text", Text: "old", PublishedAt: time.Now().Add(7 * 24 * time.Hour)}
	b.Publish(msg)
	b.Publish(Event{Platform: "twitch", RoomID: "same", EventID: "removed", Kind: "deletion", RelatedID: "prior"})
	for _, p := range []string{"youtube", "bilibili", "kick"} {
		msg.Platform = p
		b.Publish(msg)
	}
	start := b.ring[0].ReceivedAt
	b.Expire(start.Add(22 * time.Hour))
	if len(b.Snapshot("twitch")) != 2 || len(b.Snapshot("kick")) != 1 {
		t.Fatal("early removal")
	}
	b.Expire(start.Add(23*time.Hour + time.Minute))
	if _, ok := <-queued; ok {
		t.Fatal("an expired item was still queued")
	}
	if len(b.Snapshot("twitch")) != 0 || len(b.Snapshot("kick")) != 0 || len(b.Snapshot("youtube")) != 1 || len(b.Snapshot("bilibili")) != 1 ||
		len(b.seen) != 2 || len(b.retracted) != 0 {
		t.Fatal("incorrect scope or stale identities")
	}
	_, idle, closeIdle := b.Subscribe()
	defer closeIdle()
	b.Expire(start.Add(28 * 24 * time.Hour))
	select {
	case <-idle:
		t.Fatal("unrelated stream interrupted")
	default:
	}
	b.Expire(start.Add(30 * 24 * time.Hour))
	if len(b.Snapshot("youtube")) != 0 || len(b.Snapshot("bilibili")) != 1 {
		t.Fatal("retention conflict")
	}
}

func TestPicartoRetentionAcrossPlatforms(t *testing.T) {
	b := NewBuffer()
	b.Publish(Event{Platform: "twitch", RoomID: "r", EventID: "1", Kind: "text"})
	b.Publish(Event{Platform: "picarto", RoomID: "r", EventID: "1", Kind: "text"})
	deadline := b.ring[1].ReceivedAt.Add(5 * time.Minute)
	b.Expire(deadline.Add(-time.Nanosecond))
	if len(b.Snapshot("picarto")) != 1 {
		t.Fatal("room cleared early")
	}
	_, queued, stop := b.Subscribe()
	defer stop()
	b.Expire(deadline)
	if _, ok := <-queued; ok || len(b.Snapshot("picarto")) != 0 || len(b.Snapshot("twitch")) != 1 || len(b.seen) != 1 {
		t.Fatal("expired history, stale display or collateral removal")
	}
	b.Publish(Event{Platform: "picarto", RoomID: "r", EventID: "1", Kind: "text"})
	if b.nextExpiry.IsZero() || len(b.Snapshot("picarto")) != 1 {
		t.Fatal("retention not armed for a new session")
	}
}

func TestNoExpiredChatAfterResume(t *testing.T) {
	for _, export := range []bool{false, true} {
		b := NewBuffer()
		b.Publish(Event{Platform: "twitch", RoomID: "r", EventID: "old", Text: "expired", Kind: "text"})
		b.ring[0].ReceivedAt = time.Now().Add(-24 * time.Hour)
		b.nextExpiry = expiry(b.ring[0])
		b.Publish(Event{Platform: "twitch", RoomID: "r", EventID: "new", Text: "fresh", Kind: "text"})
		var rows []Event
		if export {
			rows = b.Snapshot("twitch")
		} else {
			history, _, stop := b.Subscribe()
			rows = history
			stop()
		}
		if len(rows) != 1 || rows[0].Text != "fresh" || len(b.seen) != 1 || b.ring[1].Text != "" {
			t.Fatal("retained expired body or event key")
		}
	}
}

func TestExpiredRoomForcesRedrawAfterGlobalEviction(t *testing.T) {
	for _, platform := range []string{"kick", "twitch", "picarto", "youtube"} {
		t.Run(platform, func(t *testing.T) {
			b := NewBuffer()
			b.Publish(Event{Platform: platform, RoomID: "quiet", Kind: "text", Text: "expires", EventID: "one"})
			deadline := b.nextExpiry
			h, ch, stop := b.Subscribe()
			defer stop()
			if deadline.IsZero() || len(h) != 1 {
				t.Fatal("missing first deadline or snapshot")
			}
			// A busy unrelated platform evicts the last message of an idle room.
			// A subscriber that reads every event can still be showing that room.
			for i := 0; i < Limit; i++ {
				b.Publish(Event{Platform: "bilibili", RoomID: "busy", Kind: "text", Text: "keep"})
				if _, ok := <-ch; !ok {
					t.Fatal("premature redraw")
				}
			}
			if len(b.Snapshot(platform)) > 0 {
				t.Fatal("fixture wasn't evicted")
			}
			b.Expire(deadline.Add(-time.Nanosecond))
			select {
			case <-ch:
				t.Fatal("early reset")
			default:
			}
			b.Expire(deadline)
			select {
			case _, open := <-ch:
				if open {
					t.Fatal("unexpected message")
				}
			default:
				t.Fatal("the old room could still be visible")
			}
			if !b.nextExpiry.IsZero() || len(b.Snapshot("bilibili")) != Limit {
				t.Fatal("incorrect rearm or collateral removal")
			}
		})
	}
}

func TestKickRetentionUsesLocalReceiptAcrossModes(t *testing.T) {
	for _, mode := range []string{"web", "official", "browser", "local"} {
		b := NewBuffer()
		b.Publish(Event{Platform: "kick", Protocol: mode, RoomID: "r", EventID: "x", Kind: "reward", Text: "expired", PublishedAt: time.Now().Add(72 * time.Hour)})
		if b.nextExpiry.Sub(b.ring[0].ReceivedAt) != 23*time.Hour {
			t.Fatal("wrong retention", mode)
		}
		b.ring[0].ReceivedAt = time.Now().Add(-24 * time.Hour)
		b.nextExpiry = expiry(b.ring[0])
		b.Publish(Event{Platform: "kick", Protocol: mode, RoomID: "r", EventID: "y", Kind: "reward", Text: "fresh"})
		if rows := b.Snapshot("kick"); len(rows) != 1 || rows[0].Text != "fresh" || b.ring[1].Text != "" || len(b.seen) != 1 {
			t.Fatal("expired or missing body", mode)
		}
		b.Clear("kick")
		if !b.nextExpiry.IsZero() {
			t.Fatal("deadline retained after explicit clear")
		}
	}
}

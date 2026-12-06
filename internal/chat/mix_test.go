package chat

import (
	"errors"
	"strings"
	"testing"
	"time"
)

func TestPrivateMixRequiresConsentForCurrentConnection(t *testing.T) {
	b := NewBuffer()
	client, channel, video := "fixture.apps.googleusercontent.com", "UC"+strings.Repeat("a", 22), "12345678901"
	for _, tc := range []struct {
		client, channel string
		oauth           bool
	}{{client, channel, false}, {"", channel, true}, {client, "invalid", true}} {
		if b.BeginYouTubeSource(tc.client, tc.channel, video, tc.oauth) != "" || b.MixSession() != "" {
			t.Fatal("ineligible source offered grouping")
		}
	}
	epoch := b.BeginYouTubeSource(client, channel, video, true)
	candidate := b.MixCandidate()
	if candidate.Connection != epoch || epoch == "" || b.MixSession() != "" {
		t.Fatal("connecting must not enable aggregation")
	}
	b.Publish(Event{Platform: "youtube", RoomID: video, Text: "before consent"})
	if b.Snapshot("youtube")[0].MixSession != "" {
		t.Fatal("ordinary OAuth activated mixed display")
	}
	until := time.Now().Add(time.Hour)
	wrong := candidate
	wrong.Channel = "UC" + strings.Repeat("b", 22)
	if _, err := b.GrantYouTubeMix(wrong, until); !errors.Is(err, ErrMixSource) {
		t.Fatal("wrong source accepted")
	}
	old, err := b.GrantYouTubeMix(candidate, until)
	if err != nil || old == "" {
		t.Fatal(err)
	}
	b.Publish(Event{Platform: "youtube", RoomID: video, Text: "private"})
	b.Publish(Event{Platform: "youtube", RoomID: "other", Text: "other video"})
	b.Publish(Event{Platform: "bilibili", RoomID: video, Text: "other platform"})
	history, updates, stop := b.Subscribe()
	defer stop()
	if len(history) != 3 || history[0].MixSession != old || history[1].MixSession != "" || history[2].MixSession != "" {
		t.Fatal("mixed event attribution")
	}
	if b.Snapshot("youtube")[0].MixSession != "" {
		t.Fatal("private session in export")
	}
	b.Publish(Event{Platform: "youtube", RoomID: video, Text: "queued"})
	b.EndYouTubeSource(epoch)
	if _, ok := <-updates; ok || b.MixSession() != "" || b.MixCandidate().Connection != "" || len(b.Snapshot("youtube")) != 0 || len(b.Snapshot("bilibili")) != 1 {
		t.Fatal("old connection retained private data")
	}
	b.BeginYouTubeSource(client, channel, video, true)
	if _, err := b.GrantYouTubeMix(candidate, until); !errors.Is(err, ErrMixSource) {
		t.Fatal("replayed consent on reconnect")
	}
	next, err := b.GrantYouTubeMix(b.MixCandidate(), until)
	if err != nil {
		t.Fatal(err)
	}
	b.EndYouTubeSource(epoch)
	b.EndYouTubeMix(old)
	if b.MixSession() != next || next == old {
		t.Fatal("stale revocation crossed connections")
	}
	b.EndYouTubeMix(next)
}

func TestPrivateViewExpiry(t *testing.T) {
	b := NewBuffer()
	b.BeginYouTubeSource("test.apps.googleusercontent.com", "UC"+strings.Repeat("y", 22), "video", true)
	candidate := b.MixCandidate()
	if _, err := b.GrantYouTubeMix(candidate, time.Now().Add(40*time.Millisecond)); err != nil {
		t.Fatal(err)
	}
	b.Publish(Event{Platform: "youtube", RoomID: "video", Text: "expires"})
	_, events, stop := b.Subscribe()
	defer stop()
	select {
	case _, ok := <-events:
		if ok || b.MixSession() != "" || len(b.Snapshot("youtube")) != 0 || b.MixCandidate() != candidate {
			t.Fatal("expired grant was retained or prevented fresh confirmation")
		}
	case <-time.After(time.Second):
		t.Fatal("quiet source did not expire")
	}
}
func TestRetainedYouTubeAge(t *testing.T) {
	b := NewBuffer()
	b.Publish(Event{Platform: "youtube", Text: "old"})
	b.Publish(Event{Platform: "bilibili", Text: "keep"})
	b.ExpireYouTube(time.Now().Add(30 * 24 * time.Hour))
	if len(b.Snapshot("youtube")) != 0 || len(b.Snapshot("bilibili")) != 1 {
		t.Fatal("incorrect retention")
	}
}

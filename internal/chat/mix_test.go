package chat

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestPrivateViewGrantAndSession(t *testing.T) {
	b := NewBuffer()
	channel := "UC" + strings.Repeat("x", 22)
	client := "1-test.apps.googleusercontent.com"
	g := privateViewGrant{Channel: channel, Client: client, OwnerAgreement: "test-license", YouTubePermission: "test-written-scope", Scope: privateViewScope, Expires: time.Now().Add(time.Hour)}
	marshal := func(g privateViewGrant) []byte {
		v, _ := json.Marshal(map[string]any{"version": 1, "grants": []privateViewGrant{g}})
		return v
	}
	grants, err := readGrants(marshal(g))
	if err != nil {
		t.Fatal(err)
	}
	if b.BeginYouTubeSource(client, channel, "v", true) != "" {
		t.Fatal("public build authorized mixing")
	}
	for _, test := range []struct {
		client, ch string
		oauth      bool
	}{{"other", channel, true}, {client, "different", true}, {client, channel, false}} {
		if b.beginSource(grants, test.client, test.ch, "v", test.oauth) != "" {
			t.Fatal("incorrect binding")
		}
	}
	g.YouTubePermission = ""
	if _, err := readGrants(marshal(g)); err == nil {
		t.Fatal("unreviewed grant accepted")
	}
	first := b.beginSource(grants, client, channel, "v", true)
	if first == "" || b.MixSession() != first {
		t.Fatal("reviewed session was not established")
	}
	b.Publish(Event{Platform: "youtube", RoomID: "v", Text: "private"})
	b.Publish(Event{Platform: "youtube", RoomID: "other", Text: "unapproved source", MixSession: first})
	b.Publish(Event{Platform: "bilibili", RoomID: "v", Text: "other platform", MixSession: first})
	s, updates, done := b.Subscribe()
	defer done()
	if len(s) != 3 || s[0].MixSession != first || s[1].MixSession != "" || s[2].MixSession != "" {
		t.Fatal("event scope escaped")
	}
	if b.Snapshot("youtube")[0].MixSession != "" {
		t.Fatal("session metadata in export")
	}
	b.Publish(Event{Platform: "youtube", RoomID: "v", Text: "queued"})
	b.EndYouTubeMix(first)
	if _, ok := <-updates; ok || b.MixSession() != "" || len(b.Snapshot("youtube")) != 0 || len(b.Snapshot("bilibili")) != 1 {
		t.Fatal("revocation retained data")
	}
	second := b.beginSource(grants, client, channel, "v", true)
	defer b.EndYouTubeMix(second)
	b.EndYouTubeMix(first)
	if second == first || b.MixSession() != second {
		t.Fatal("stale job changed the current session")
	}
}

func TestPrivateViewExpiry(t *testing.T) {
	b := NewBuffer()
	g := privateViewGrant{Channel: "UC" + strings.Repeat("y", 22), Client: "fixture", Expires: time.Now().Add(40 * time.Millisecond)}
	session := b.beginSource([]privateViewGrant{g}, g.Client, g.Channel, "v", true)
	if session == "" {
		t.Fatal("missing fixture session")
	}
	b.Publish(Event{Platform: "youtube", RoomID: "v", Text: "expires"})
	_, events, stop := b.Subscribe()
	defer stop()
	select {
	case _, ok := <-events:
		if ok || b.MixSession() != "" || len(b.Snapshot("youtube")) != 0 {
			t.Fatal("expiration failed")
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

package chat

import (
	"fmt"
	"strings"
	"testing"
)

func TestPositionedIconsIgnoreTruncatedRuns(t *testing.T) {
	for _, platform := range []string{"acfun", "chzzk", "youtube"} {
		b := NewBuffer()
		e := Event{Platform: platform, RoomID: "321", Protocol: "web", Kind: "text",
			Text: "🎵:ok:" + strings.Repeat("声", 2048) + ":ok:"}
		e.AddIconAt(":ok:", "visible", 2)
		e.AddIconAt(":ok:", "split-surrogate", 1)
		e.AddIconAt(":ok:", "cut", 2054)
		b.Publish(e)
		if v := b.RecentIcons(platform, e.RoomID, e.Protocol, 24); len(v) != 1 || v[0].File != "visible" {
			t.Fatal(platform, v)
		}
	}
}

func TestRecentIconsFollowCurrentRoom(t *testing.T) {
	b := NewBuffer()
	const platform, room, mode = "bilibili", "42", "official"
	list := func() []NativeIcon { return b.RecentIcons(platform, room, mode, 24) }
	e := Event{Platform: platform, RoomID: room, Protocol: mode, Kind: "text", Text: "[wave]"}
	for i := 0; i < 30; i++ {
		e.Icons = nil
		e.EventID = fmt.Sprint(i)
		e.AddIcon("[wave]", e.EventID)
		b.Publish(e)
		(*e.Icons)[0].File = "mutated"
	}
	if icons := list(); len(icons) != 24 || icons[0].File != "29" || icons[23].File != "6" {
		t.Fatal(icons)
	}
	b.Publish(Event{Platform: platform, RoomID: room, Kind: "deletion", Protocol: mode, RelatedID: "29"})
	if icons := list(); len(icons) != 24 || icons[0].File != "28" {
		t.Fatal("recalled icon offered for download", icons)
	}
	e.EventID = "other"
	e.Text = "different"
	b.Publish(e)
	if icons := list(); len(icons) != 24 || icons[0].File != "28" {
		t.Fatal("matched hidden code", icons)
	}
	b.Clear(platform)
	if len(list()) != 0 {
		t.Fatal("room clear retained icons")
	}
	for _, protocol := range []string{"local", "browser"} {
		e.Text = "[wave]"
		e.Protocol = protocol
		b.Publish(e)
		if len(b.RecentIcons(platform, room, protocol, 24)) != 0 {
			t.Fatal("external input requested an icon")
		}
		b.Clear(platform)
	}
	e.Icons = nil
	for i := 0; i < 16; i++ {
		e.AddIcon(fmt.Sprint(i), fmt.Sprint(i))
	}
	if len(*e.Icons) != 8 {
		t.Fatal("missing per-message cap")
	}
}

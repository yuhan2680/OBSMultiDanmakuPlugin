package twitch

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/chat"
)

func checkPositions(t *testing.T, mode string, e chat.Event, want ...chat.NativeIcon) {
	t.Helper()
	e.Protocol = mode
	b := chat.NewBuffer()
	b.Publish(e)
	stored, _, closeStream := b.Subscribe()
	defer closeStream()
	if exported := b.Snapshot("twitch"); len(exported) != 1 || exported[0].Icons != nil {
		t.Fatal("export should contain the original text without image positions")
	}
	if len(stored) != 1 {
		t.Fatal("unexpected event count", len(stored))
	}
	if len(want) == 0 {
		if stored[0].Icons != nil {
			t.Fatalf("unexpected positions: %+v", *stored[0].Icons)
		}
		return
	}
	if stored[0].Icons == nil || len(*stored[0].Icons) != len(want) {
		t.Fatal("missing positions", stored[0].Icons)
	}
	for i, item := range *stored[0].Icons {
		if item != want[i] {
			t.Fatalf("position %d: got %+v, want %+v", i, item, want[i])
		}
	}
	if got := b.RecentIcons("twitch", e.RoomID, mode, 24); len(got) != 0 {
		t.Fatal("catalog IDs were offered as download tokens", got)
	}
}

func TestEventSubEmotePositions(t *testing.T) {
	const body = `"message":{"text":"🌟中SameSame Same","fragments":[
		{"type":"text","text":"🌟中"},
		{"type":"emote","text":"Same","emote":{"id":"emotesv2_12"}},
		{"type":"emote","text":"Same","emote":{"id":"25"}},
		{"type":"text","text":" Same"}]}`
	first := chat.NativeIcon{ID: "emotesv2_12", Code: "Same", Offset: 3, Length: 4}
	second := chat.NativeIcon{ID: "25", Code: "Same", Offset: 7, Length: 4}
	e := noticeFixture(t, "channel.chat.message", body)
	checkPositions(t, "official", e, first, second)
	checkPositions(t, "web", e)
	action := strings.Replace(body, "🌟中SameSame Same", `\u0001ACTION 🌟中SameSame Same\u0001`, 1)
	me := noticeFixture(t, "channel.chat.message", action)
	if me.Text != e.Text {
		t.Fatal("CTCP wrapper leaked into chat", me.Text)
	}
	checkPositions(t, "official", me, first, second)
	n := noticeFixture(t, "channel.chat.notification", `"notice_type":"sub","system_message":"🎉 会员",`+body)
	if n.Text != "🎉 会员 🌟中SameSame Same" {
		t.Fatal(n.Text)
	}
	first.Offset += 6
	second.Offset += 6
	checkPositions(t, "official", n, first, second)
	for _, invalid := range []string{
		strings.Replace(body, "🌟中Same", "OtherSame", 1),
		strings.Replace(body, " Same\"", " Same!\"", 1),
		strings.ReplaceAll(body, `"type":"emote"`, `"type":"text"`),
		`"message":{"text":"Same","fragments":[{"text":"Same","emote":{"id":"a/b"}}]}`,
		`"chatter_is_anonymous":true,` + body,
	} {
		checkPositions(t, "official", noticeFixture(t, "channel.chat.message", invalid))
	}
}

func TestIRCEmotePositions(t *testing.T) {
	parse := func(line string) chat.Event {
		t.Helper()
		m, ok := parseIRC("@id=i;user-id=3;display-name=Chat;" + line)
		if !ok {
			t.Fatal("IRC parse")
		}
		e, ok := m.event("owner")
		if !ok {
			t.Fatal("IRC event")
		}
		return e
	}
	const body = "🌟 同 Same Test Same Same"
	for _, text := range []string{body, "\x01ACTION " + body + "\x01"} {
		e := parse("emotes=25:9-12/emotesv2_12:14-17,4-7 :chat!user PRIVMSG #owner :" + text)
		if e.Text != body {
			t.Fatal("unexpected CTCP formatting", e.Text)
		}
		checkPositions(t, "irc", e,
			chat.NativeIcon{ID: "emotesv2_12", Code: "Same", Offset: 5, Length: 4},
			chat.NativeIcon{ID: "25", Code: "Test", Offset: 10, Length: 4},
			chat.NativeIcon{ID: "emotesv2_12", Code: "Same", Offset: 15, Length: 4})
	}
	e := parse("msg-id=resub;system-msg=🎉;emotes=25:2-6 :tmi.twitch.tv USERNOTICE #owner :  Kappa  ")
	if e.Text != "🎉   Kappa" {
		t.Fatal(e.Text)
	}
	checkPositions(t, "irc", e, chat.NativeIcon{ID: "25", Code: "Kappa", Offset: 5, Length: 5})
	for _, tag := range []string{"a:4-2", "bad!:0-4", "25:x-4", "25:0-8", "25:65536-65539", "25:0-4,4-5"} {
		checkPositions(t, "irc", parse("emotes="+tag+" :chat!user PRIVMSG #owner :A BC D"))
	}
	checkPositions(t, "irc", parse("msg-id=anonsubgift;emotes=25:0-4 :tmi.twitch.tv USERNOTICE #owner :Kappa"))
}

func TestTwitchEmoteLimit(t *testing.T) {
	var ranges []string
	var want []chat.NativeIcon
	for i := 0; i < chat.TwitchIconLimit+1; i++ {
		ranges = append(ranges, fmt.Sprintf("%d-%d", i*2, i*2))
		want = append(want, chat.NativeIcon{ID: "25", Code: "a", Offset: i * 2, Length: 1})
	}
	e := chat.Event{Platform: "twitch", RoomID: "owner", Kind: "text", Text: strings.Repeat("a ", len(ranges)), Emotes: "25:" + strings.Join(ranges, ",")}
	placeIRCEmotes(&e, e.Text)
	checkPositions(t, "irc", e, want[:chat.TwitchIconLimit]...)
	raw, err := json.Marshal(e.Icons)
	if err != nil || strings.Contains(string(raw), `"a"`) {
		t.Fatal("only positions and IDs should be serialized")
	}
}

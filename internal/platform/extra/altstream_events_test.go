package extra

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/chat"
)

func altTestRow(id string, at int64, fields string) string {
	return fmt.Sprintf(`{"channel":"artist","id":%q,"sentAt":%d,%s}`, id, at, fields)
}

func TestAltstreamEventsAndModeration(t *testing.T) {
	now := time.Now().UnixMilli()
	var lines []string
	for i, fields := range []string{
		`"type":"message","author":"Display","authorUsername":"reader","text":"hi :happy:","sourceChannel":"artist","source":"local","roles":{"moderator":true,"subscriber":true}`,
		`"type":"message","author":"reader","stickerName":"wave","stickerUrl":"https://invalid.example/s.png"`,
		`"type":"highlight","author":"reader","data":{"text":"look","cost":350,"pointsName":"Stars"}`,
		`"type":"redemption","data":{"from":"author","username":"reader","rewardName":"Choose","cost":"1","pointsName":"Stars","userInput":"a song"}`,
		`"type":"tip","data":{"from":"author","amount":12.500,"currency":"USD","message":"cheers"}`,
		`"type":"subscription","author":"anon","data":{"tier":"Gold","anonymous":true,"amount":"5.00","currency":"EUR"}`,
		`"type":"raid","data":{"raider":"another","viewerCount":"200"}`,
		`"type":"delete","targetId":"id0"`,
		`"type":"clear"`,
	} {
		lines = append(lines, altTestRow(fmt.Sprintf("id%d", i), now, fields))
	}
	raw := "[" + strings.Join(lines, ",") + "]"
	rows, err := altBatch([]byte(raw))
	if err != nil || len(rows) != len(lines) {
		t.Fatal(err, len(rows))
	}
	a := altTimeline{room: "artist", since: now, seen: map[string]bool{}}
	var events []chat.Event
	for range 2 {
		a.deliver(rows, func(e chat.Event) { events = append(events, e) })
	}
	if len(events) != 9 {
		t.Fatal("replayed events or missing event", len(events))
	}
	for i, kind := range []string{"text", "emotion", "super_chat", "reward", "cheer", "subscription", "raid", "", ""} {
		if e := events[i]; e.Kind != kind || e.RoomID != "artist" || e.PublishedAt.UnixMilli() != now {
			t.Fatal(i, e)
		}
	}
	if e := events[0]; e.Badges != "房管 · 订阅" || e.AuthorID != "reader" || e.Text != "hi :happy:" || e.Emotes != ":happy:" {
		t.Fatal(e)
	}
	if events[1].Text != "wave" || events[1].Emotes != "wave" {
		t.Fatal("sticker")
	}
	if events[2].SourceUnits != "350 Stars" || events[2].Amount != nil || events[3].Text != "Choose a song" || events[3].SourceUnits != "1 Stars" {
		t.Fatal("points")
	}
	if e := events[4]; e.Amount == nil || e.Amount.Decimal != "12.500" || e.Amount.Currency != "USD" || e.Text != "cheers" {
		t.Fatal(e)
	}
	if e := events[5]; e.Amount == nil || e.Amount.Decimal != "5.00" || e.SourceUnits != "Gold" || e.AuthorName != "" || e.AuthorID != "" {
		t.Fatal(e)
	}
	if events[6].SourceUnits != "200 人" || events[6].AuthorName != "another" {
		t.Fatal("raid")
	}
	if events[7].Clear != chat.ClearItem || events[7].RelatedID != events[0].EventID || events[8].Clear != chat.ClearRoom {
		t.Fatal("moderation")
	}
	buf := chat.NewBuffer()
	buf.Publish(chat.Event{RoomID: "other", Platform: "altstream", EventID: "id0", Text: "keep", Kind: "text"})
	for _, e := range events {
		e.Platform = "altstream"
		buf.Publish(e)
	}
	if h := buf.Snapshot("altstream"); len(h) != 1 || h[0].RoomID != "other" {
		t.Fatal("clear crossed room boundary")
	}
}

func TestAltstreamRejectsForeignOrExpiredActivity(t *testing.T) {
	now := time.Now().UnixMilli()
	a := altTimeline{room: "artist", since: now, seen: map[string]bool{}}
	old := altTestRow("old", now-1, `"type":"clear"`)
	future := altTestRow("future", now+360000, `"type":"clear"`)
	other := strings.Replace(altTestRow("other", now, `"type":"clear"`), "artist", "other", 1)
	lines := []string{old, future, other}
	for i, f := range []string{
		`"type":"clear","sourceChannel":"elsewhere"`,
		`"type":"clear","source":"youtube"`,
		`"type":"message","text":"hidden","author":"x","private":true`,
		`"type":"message","text":"hidden","author":"x","isPrivate":true`,
		`"type":"whisper","text":"hidden","author":"x"`,
		`"type":"clear","data":{"private":true}`,
		`"type":"delete","targetId":"a","data":{"targetID":"b"}`,
		`"type":"delete","targetId":"https://invalid"`,
		`"type":"tip","data":{"from":"x","amount":1e8,"currency":"USD"}`,
		`"type":"tip","data":{"from":"x","amount":-1,"currency":"EUR"}`,
		`"type":"tip","data":{"from":"x","amount":1,"currency":"USD / EUR"}`,
		`"type":"tip","data":{"from":"x","amount":0.0,"currency":"EUR"}`,
	} {
		lines = append(lines, altTestRow(fmt.Sprint(i), now, f))
	}
	rows, err := altBatch([]byte("[" + strings.Join(lines, ",") + "]"))
	if err != nil {
		t.Fatal(err)
	}
	a.deliver(rows, func(e chat.Event) { t.Errorf("unsafe event %q", e.EventID) })
	for _, bad := range []string{"null", "{}", "[{", "[" + strings.Repeat("{},", 512) + "{}]", `[{"type":"clear","channel":"a","Channel":"artist"}]`} {
		if _, err := altBatch([]byte(bad)); err == nil {
			t.Fatal("malformed batch")
		}
	}
	for i := 0; i < 5000; i++ {
		a.remember(fmt.Sprint(i))
	}
	if len(a.seen) != len(a.order) || a.remember("4999") {
		t.Fatal("unbounded or stale cursor")
	}
}

package extra

import (
	"strings"
	"testing"
	"time"

	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/chat"
)

const (
	twitSampleComment = `{"type":"comment","movieId":8721,"id":991234567890123456,"createdAt":1760000000123,"author":{"id":"discard","name":"M","grade":4},"message":" おはよう "}`
	twitSampleGift    = `{"type":"gift","movie_id":"8721","id":"avoid-exporting-raw-order","item":{"name":"花","showsSenderInfo":true,"effectCommand":"discard"},"sender":{"name":"F","id":"private"},"isPaidGift":true,"message":"ignore","plainMessage":"谢谢"}`
)

func TestTwitLiveEvents(t *testing.T) {
	b := twitBroadcast{channel: "c:fixture", movie: "8721"}
	var rows []chat.Event
	emit := func(e chat.Event) { rows = append(rows, e) }
	raw := "[" + twitSampleComment + "," + twitSampleGift + `,{"type":"pin_message","message":{"id":12}},{"type":"filtered_comment","id":8,"message":"discard"}]`
	if !b.handle([]byte(raw), emit) || !b.handle([]byte("[]"), emit) || len(rows) != 2 {
		t.Fatal(rows)
	}
	if rows[0] != (chat.Event{RoomID: "c:fixture", EventID: "8721/991234567890123456", Kind: "text", AuthorName: "M", Text: "おはよう", PublishedAt: time.UnixMilli(1760000000123).UTC(), Badges: "Grade 4"}) {
		t.Fatal(rows[0])
	}
	gift := rows[1]
	if !strings.HasPrefix(gift.EventID, "8721/gift/") || strings.Contains(gift.EventID, "order") || gift.Amount != nil || gift.SourceUnits != "付费礼物" ||
		gift.Kind != "gift" || gift.AuthorID != "" || gift.AuthorName != "F" || gift.Text != "花 · 谢谢" {
		t.Fatal(gift)
	}
	if !b.handle([]byte(twitSampleGift), emit) || len(rows) != 3 || rows[2] != gift {
		t.Fatal("unstable ID")
	}
	for _, line := range []string{
		strings.Replace(twitSampleGift, `"private"`, `"twitcastinguest"`, 1),
		strings.Replace(twitSampleGift, `"private"`, `" TWITCASTINGUEST "`, 1),
		strings.Replace(twitSampleGift, `"sender"`, `"is_anonymous":true,"sender"`, 1),
		strings.Replace(twitSampleComment, `"name"`, `"is_anonymous":true,"name"`, 1),
		strings.Replace(twitSampleGift, `"sender"`, `"isAnonymous":true,"sender"`, 1),
		strings.Replace(twitSampleComment, `"author"`, `"isAnonymous":true,"author"`, 1),
		strings.Replace(twitSampleComment, `"name"`, `"anonymous":true,"name"`, 1),
	} {
		rows = nil
		if !b.handle([]byte(line), emit) || len(rows) != 1 || rows[0].AuthorName != "匿名" || rows[0].AuthorID != "" || rows[0].Badges != "" {
			t.Fatal("anonymous", rows)
		}
	}
	for _, line := range []string{
		strings.Replace(twitSampleGift, "true", "false", 1),
		strings.Replace(twitSampleGift, `"showsSenderInfo"`, `"shows_sender_info":false,"showsSenderInfo"`, 1),
		strings.Replace(twitSampleGift, `"花"`, `""`, 1),
		strings.Replace(twitSampleComment, `" おはよう "`, `" "`, 1),
		`{"type":"comment","id":4,"message":" "}`, `{"type":"comment","id":4,"message":9}`,
		`{"type":"update_comment","id":4,"message":"private"}`, `{"type":"comment","message":"missing id"}`,
	} {
		rows = nil
		if !b.handle([]byte(line), emit) || len(rows) != 0 {
			t.Fatal("leaked ignored event", rows)
		}
	}
}

func TestTwitFrameBoundaries(t *testing.T) {
	b := twitBroadcast{channel: "c:fixture", movie: "8721"}
	for _, line := range []string{
		`null`, `[]{}`, `"comment"`, `{"type":"end"}`, `{"type":"disconnect"}`, `{"type":"movie_end"}`,
		`[null]`, `[{}] 0`, `{"type":"error","TYPE":"comment"}`, `{"movieId":777,"movie\u0049d":8721}`,
		`{"type":"comment","author":{"isAnonymous":true,"isAnonymous":false},"id":123,"message":"no"}`,
		strings.Repeat("[", 26) + strings.Repeat("]", 26),
		strings.Repeat(" ", 512<<10) + "[]",
		"[" + twitSampleGift + "," + strings.Replace(twitSampleComment, "8721", "8722", 1) + "]",
		strings.Replace(twitSampleGift, `"8721"`, `null`, 1), "[" + strings.Repeat("{},", 256) + "{}]",
		"[" + twitSampleComment, strings.Repeat("x", 512<<10),
	} {
		if b.handle([]byte(line), func(chat.Event) { t.Error("emitted from invalid batch") }) {
			t.Fatal("accepted invalid batch")
		}
	}
}

func FuzzTwitWeb(f *testing.F) {
	for _, seed := range []string{
		twitSampleComment, twitSampleGift, "[" + twitSampleComment + "," + twitSampleGift + "]",
		`[{"type":"comment","id":17,"message":"hi"},{"movie_id":99}]`, `[]`, `{}`,
		`{"type":"movie_end","t\u0079pe":"comment"}`,
	} {
		f.Add([]byte(seed))
	}
	b := twitBroadcast{channel: "c:fixture", movie: "8721"}
	f.Fuzz(func(t *testing.T, data []byte) {
		emitted := 0
		valid := b.handle(data, func(e chat.Event) {
			emitted++
			if e.RoomID != b.channel || !strings.HasPrefix(e.EventID, b.movie+"/") || e.AuthorID != "" ||
				e.Text == "" || len(e.Text) > 8192 || (e.Kind != "text" && e.Kind != "gift") || e.Amount != nil {
				t.Fatal("invalid public event")
			}
		})
		if (!valid && emitted > 0) || emitted > 256 {
			t.Fatal("batch leaked partial results")
		}
	})
}

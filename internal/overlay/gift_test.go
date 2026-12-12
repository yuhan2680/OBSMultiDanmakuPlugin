package overlay

import (
	"testing"
	"time"

	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/chat"
)

func TestOverlayAmountsAndStreak(t *testing.T) {
	gift := chat.Event{Platform: "twitch", RoomID: "r", EventID: "gift", Kind: "gift", Text: "balloon", SourceUnits: "12 Jewels", ReceivedAt: time.Now().UTC()}
	sc := chat.Event{Platform: "bilibili", RoomID: "r", EventID: "same", Kind: "super_chat", Text: "你好", Amount: &chat.Money{Decimal: "5.001", Currency: "CNY"}, SourceUnits: "1\n份", ReceivedAt: gift.ReceivedAt.Add(time.Second)}
	f := feed{histories: map[string]*history{}}
	for _, id := range ids {
		f.histories[id] = &history{}
	}
	f.append(gift)
	f.append(sc)
	gift.Updated = true
	gift.SourceUnits = "24 Jewels · 连击 ×3"
	f.append(gift)
	for _, id := range []string{"twitch", "bili-twitch"} {
		h := f.histories[id]
		rows := h.copy()
		if h.revision != uint64(h.size)+1 || rows[0].body != "[24 Jewels · 连击 ×3] balloon" || rows[0].seq != 1 ||
			rows[0].received != gift.ReceivedAt {
			t.Fatalf("%s update: %#v", id, rows)
		}
	}
	rows := f.histories["bili-twitch"].copy()
	if len(rows) != 2 || rows[1].body != "[5.001 CNY · 1 份] 你好" || rows[1].seq != 2 {
		t.Fatal(rows)
	}
	if f.histories["youtube-twitch"].size != 0 {
		t.Fatal("unapproved mix displayed")
	}
	h := f.histories["twitch"]
	for i := 0; i < historyLimit; i++ {
		h.add(line{body: "new"})
	}
	before := h.revision
	f.append(gift)
	if before != h.revision || h.copy()[0].seq != 2 {
		t.Fatal("update reinserted an evicted gift")
	}
}

package bilibili

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/chat"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/platform/bilibili/webpb"
	"google.golang.org/protobuf/proto"
)

func collectBili(t *testing.T, room string, packets ...string) []chat.Event {
	t.Helper()
	var events []chat.Event
	emit := func(e chat.Event) { events = append(events, e) }
	for _, raw := range packets {
		var err error
		if strings.Contains(raw, "LIVE_OPEN_PLATFORM_") {
			err = handleEvent([]byte(raw), "g", room, emit)
		} else {
			err = webEvent([]byte(raw), room, emit)
		}
		if err != nil {
			t.Fatalf("decode failed: %v", err)
		}
	}
	return events
}

func biliProto(t *testing.T, cmd string, p proto.Message) string {
	t.Helper()
	raw, err := proto.Marshal(p)
	if err != nil {
		t.Fatal(err)
	}
	return fmt.Sprintf(`{"cmd":%q,"data":{"pb":%q}}`, cmd, base64.StdEncoding.EncodeToString(raw))
}

func TestBiliOpenStreak(t *testing.T) {
	const raw = `{"cmd":"LIVE_OPEN_PLATFORM_SEND_GIFT","data":{"room_id":8,"gift_name":"星","gift_id":5,"gift_icon":"http://i0.hdslb.com/bfs/open-live/44b7b59df3d96f51bbdae937beeae9a20d65e080.png","gift_num":2,"open_id":"viewer","uname":"甲","paid":true,"price":100,"r_price":80,"combo_gift":true,"combo_info":{"combo_count":%d,"combo_base_num":2,"combo_id":"hidden-combo"},"blind_gift":{"status":true},"msg_id":"m%d"}}`
	buf := chat.NewBuffer()
	_, ch, stop := buf.Subscribe()
	defer stop()
	for _, n := range []int{1, 3, 2, 3} {
		out := collectBili(t, "8", fmt.Sprintf(raw, n, n))
		if len(out) != 1 || out[0].Kind != "gift" || out[0].GiftCombo != int64(n) || strings.Contains(out[0].EventID, "hidden-combo") {
			t.Fatal("combo identity or count")
		}
		out[0].Protocol = "official"
		buf.Publish(out[0])
	}
	if len(ch) != 2 {
		t.Fatalf("expected two notifications, got %d", len(ch))
	}
	first, update := <-ch, <-ch
	if first.Icons == nil || update.Icons == nil || len(*update.Icons) != 1 ||
		(*update.Icons)[0].Code != "盲盒 · 星" || (*update.Icons)[0].ID != (*first.Icons)[0].ID {
		t.Fatal("blind gift image lost on combo update")
	}
	if first.Updated || !update.Updated || first.EventID != update.EventID || len(ch) > 0 {
		t.Fatal("expected one gift and a single incremental update")
	}
	snap := buf.Snapshot("bilibili")
	if len(snap) != 1 || snap[0].Icons != nil || snap[0].Amount != nil || snap[0].Text != "盲盒 · 星" || snap[0].SourceUnits != "连击 3 次 · 每次 2 个 · 100 金瓜子/个 · 实际价值 80 金瓜子/个" {
		t.Fatal(snap)
	}
	// Empty or changed optional metadata must not take down a good event.
	for _, v := range []string{"null", "false", "[]", "{}", "0"} {
		out := collectBili(t, "8", fmt.Sprintf(`{"cmd":"LIVE_OPEN_PLATFORM_SEND_GIFT","data":{"room_id":8,"gift_name":"花","gift_num":1,"price":99,"paid":false,"combo_gift":true,"combo_info":%s,"blind_gift":%s,"msg_id":"m"}}`, v, v),
			fmt.Sprintf(`{"cmd":"SEND_GIFT","data":{"giftName":"花","num":1,"batch_combo_send":%s,"blind_gift":%s}}`, v, v))
		if len(out) != 2 || out[0].EventID != "m" || out[0].SourceUnits != "" || out[1].Text != "花 ×1" {
			t.Fatal(out)
		}
	}
}

func TestBiliGiftReferencesStayPrivate(t *testing.T) {
	const gift = `{"cmd":"SEND_GIFT","data":{"uid":8,"uname":"甲","giftName":"花","num":2,"total_coin":22,"coin_type":"gold","guard_level":2,"tid":"payment-ref","blind_gift":{"original_gift_id":55,"original_gift_name":"礼盒"},"batch_combo_send":{"batch_combo_num":5,"gift_name":"花","uid":8}}}`
	batch := &webpb.GiftBatch{
		Uid: 8, Name: "甲", GuardLevel: 2,
		Medal:     &webpb.GiftBatch_Medal{Name: "星光", Level: 2},
		BlindGift: &webpb.GiftBatch_BlindGift{OriginalId: 55, OriginalName: "礼盒"},
		Gifts:     []*webpb.Gift{{Name: "花", Count: 2, Total: 22, Coin: "gold", Transaction: "payment-ref"}},
	}
	pb := biliProto(t, "SEND_GIFT_V2", batch)
	out := collectBili(t, "8", gift, pb)
	if len(out) != 2 || out[0].Text != "礼盒 · 花 ×2" || out[0].Text != out[1].Text || out[0].SourceUnits != "连击 ×5 · 22 gold" ||
		out[0].Badges != "提督" || out[1].Badges != "星光 2级 · 提督" ||
		out[0].EventID == "" || out[0].EventID != out[1].EventID {
		t.Fatal(out)
	}
	buf := chat.NewBuffer()
	for _, e := range out {
		buf.Publish(e)
	}
	snap := buf.Snapshot("bilibili")
	if len(snap) != 1 {
		t.Fatal("same gift seen twice")
	}
	for _, format := range []string{"json", "csv", "txt"} {
		var w bytes.Buffer
		if chat.WriteExport(&w, format, snap) != nil || strings.Contains(w.String(), "payment-ref") {
			t.Fatal("transaction leaked into " + format)
		}
	}
	wrong := collectBili(t, "8", strings.Replace(gift, `"uid":8}`, `"uid":9}`, 1))
	if len(wrong) != 1 || wrong[0].SourceUnits != "22 gold" {
		t.Fatal("mismatched batch")
	}
}

func TestBiliWebProtoScopeAndPrivacy(t *testing.T) {
	interaction := &webpb.Interaction{
		Type: 1, RoomId: 8, Uid: 42, Name: "甲",
		FansMedal: &webpb.Interaction_FansMedal{Name: "星光", Level: 5},
		Viewer:    &webpb.Viewer{Guard: &webpb.Viewer_Guard{Level: 2}},
	}
	packet := biliProto(t, "INTERACT_WORD_V2", interaction)
	if e := collectBili(t, "9", packet, `{"cmd":"INTERACT_WORD","room_id":8,"data":{"msg_type":1}}`); len(e) != 0 {
		t.Fatal("wrong room")
	}
	if e := collectBili(t, "8", packet); len(e) != 1 || e[0].Badges != "星光 5级 · 提督" {
		t.Fatal(e)
	}
	interaction.IsMystery = true
	mystery := biliProto(t, "INTERACT_WORD_V2", interaction)
	interaction.IsMystery = false
	interaction.Viewer.Base = &webpb.Viewer_Base{IsMystery: true}
	hidden := biliProto(t, "INTERACT_WORD_V2", interaction)
	batch := biliProto(t, "SEND_GIFT_V2", &webpb.GiftBatch{Uid: 42, Name: "甲", GuardLevel: 2, Sender: interaction.Viewer, Gifts: []*webpb.Gift{{Name: "礼物", Count: 3}}})
	out := collectBili(t, "8", mystery, hidden, batch,
		`{"cmd":"SEND_GIFT","data":{"uid":42,"uname":"甲","guard_level":2,"giftName":"花","num":1,"sender_uinfo":{"base":{"is_mystery":1}}}}`,
		`{"cmd":"SUPER_CHAT_MESSAGE","data":{"id":99,"uid":42,"message":"你好","user_info":{"uname":"甲","guard_level":2,"is_mystery":true}}}`)
	if len(out) != 5 {
		t.Fatal("missing events")
	}
	for _, e := range out {
		if e.AuthorName != "匿名" || e.AuthorID != "" || e.Badges != "" {
			t.Fatal("mystery viewer identified")
		}
	}
}

func FuzzBiliEvent(f *testing.F) {
	f.Add([]byte(`{"cmd":"DANMU_MSG","info":[[],"hello",[1,"甲"]]}`))
	f.Add([]byte(`{"cmd":"SEND_GIFT_V2","data":{"pb":"CEcSBuWGrOiInygDUh8SA+aYnxgCONAPQgRnb2xkSgdvcmRlci0xUIDiz6oG"}}`))
	f.Add([]byte(`{"cmd":"LIVE_OPEN_PLATFORM_SEND_GIFT","data":{"gift_name":"test","gift_num":2,"combo_gift":true,"combo_info":{"combo_count":1,"combo_id":"combo"}}}`))
	f.Fuzz(func(t *testing.T, raw []byte) {
		if len(raw) > 256<<10 {
			return
		}
		emit := func(e chat.Event) {
			if e.RoomID != "8" || e.Platform != "bilibili" || e.Kind == "" || e.GiftCombo < 0 || e.GiftCombo > 0 && (e.EventID == "" || e.Kind != "gift") {
				t.Fatal("invalid event")
			}
		}
		_ = webEvent(raw, "8", emit)
		_ = handleEvent(raw, "g", "8", emit)
	})
}

func TestBiliOpenMemberAndReply(t *testing.T) {
	out := collectBili(t, "8",
		`{"cmd":"LIVE_OPEN_PLATFORM_GUARD","data":{"room_id":8,"user_info":{"uname":"甲"},"guard_level":3,"guard_num":9,"guard_unit":"*3天","price":500}}`,
		`{"cmd":"LIVE_OPEN_PLATFORM_GUARD","data":{"room_id":8,"guard_level":2,"guard_num":2,"guard_unit":"月"}}`,
		`{"cmd":"GUARD_BUY","data":{"guard_level":1,"num":1,"price":10000}}`,
		`{"cmd":"LIVE_OPEN_PLATFORM_DM","data":{"room_id":8,"uname":"甲","reply_uname":"乙","msg":"[猫]","dm_type":1,"glory_level":7}}`,
		`{"cmd":"LIVE_OPEN_PLATFORM_DM","data":{"room_id":8,"reply_uname":"乙","msg":"@乙 你好"}}`,
		`{"cmd":"LIVE_OPEN_PLATFORM_DM_MIRROR","data":{"room_id":8,"msg":"other"}}`)
	if len(out) != 5 || out[0].Text != "舰长" || out[0].SourceUnits != "*3天 · 500 金瓜子" ||
		out[1].SourceUnits != "2 月" || out[2].SourceUnits != "1 份 · 标价 10000 金瓜子" ||
		out[3].Text != "@乙 [猫]" || out[3].Emotes != "[猫]" || out[3].Badges != "荣耀 7级" || out[4].Text != "@乙 你好" {
		t.Fatal(out)
	}
}

func TestBiliWebDMDetails(t *testing.T) {
	const dm = `{"cmd":"DANMU_MSG:4:0","info":[[0,1,25,0,1700000000000,0,0,0,0,0,0,0,0,null,null,{"user":{"medal":{"name":"星光","level":2},"guard":{"level":3},"base":{"is_mystery":false,"origin_info":{"name":"private"}}},"extra":%s}],"你好[笑][笑]",[44,"甲",1]]}`
	const extra = `{"id_str":"private-dm","emots":{"[笑]":{"emoticon_unique":"emoji_1","url":"https://example.org/private"},"[冷]":{"emoticon_unique":"emoji_2"}},"show_reply":true,"reply_uname":"乙","reply_is_mystery":false}`
	str, _ := json.Marshal(extra)
	hidden := strings.ReplaceAll(fmt.Sprintf(dm, extra), "false", "true")
	out := collectBili(t, "8", fmt.Sprintf(dm, extra), fmt.Sprintf(dm, str), hidden)
	if len(out) != 3 || out[0].EventID == "" || out[0].EventID != out[1].EventID || out[1].Text != "@乙 你好[笑][笑]" ||
		out[0].Emotes != "[笑](emoji_1)" || out[0].Badges != "房管 · 星光 2级 · 舰长" || out[2].Text != "你好[笑][笑]" ||
		out[2].AuthorID != "" || out[2].Badges != "" || out[2].AuthorName != "匿名" {
		t.Fatal(out)
	}
	if b, _ := json.Marshal(out); bytes.Contains(b, []byte("private")) {
		t.Fatal("origin name, original ID or image address escaped")
	}
}

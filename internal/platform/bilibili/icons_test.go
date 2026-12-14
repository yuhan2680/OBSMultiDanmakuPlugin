package bilibili

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/chat"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/platform/bilibili/webpb"
	"google.golang.org/protobuf/encoding/protowire"
	"google.golang.org/protobuf/proto"
)

func TestBiliGiftIcons(t *testing.T) {
	const name = "小 星"
	const file = "afffffffffffffffffffffffffffffffffffffff.png"
	const path = "live/" + file
	const webURL = "https://s1.hdslb.com/bfs/" + path
	const openURL = "http://i1.hdslb.com/bfs/open-" + path
	const open = `{"cmd":"LIVE_OPEN_PLATFORM_SEND_GIFT","data":{"room_id":8,"gift_name":"小 星","gift_num":%d,"gift_icon":%s,"paid":true,"price":90}}`
	const web = `{"cmd":"SEND_GIFT","data":{"giftName":"小 星","num":2,"total_coin":22,"coin_type":"gold","gift_info":%s}}`
	// Exercise wire field 35 independently of the generated Go field names.
	gift := func(info []byte) *webpb.Gift {
		g := &webpb.Gift{Name: name, Count: 5}
		g.ProtoReflect().SetUnknown(protowire.AppendBytes(protowire.AppendTag(nil, 35, protowire.BytesType), info))
		return g
	}
	info := protowire.AppendString(protowire.AppendTag(nil, 1, protowire.BytesType), webURL)
	batch := &webpb.GiftBatch{Gifts: []*webpb.Gift{gift(info), gift([]byte{0xff}), {Name: name, Count: 3}}}
	events := collectBili(t, "8",
		fmt.Sprintf(open, 1, fmt.Sprintf("%q", openURL)),
		fmt.Sprintf(open, 7, fmt.Sprintf("%q", openURL)),
		fmt.Sprintf(web, fmt.Sprintf(`{"img_basic":%q}`, webURL)),
		biliProto(t, "SEND_GIFT_V2", batch))
	if len(events) != 6 {
		t.Fatal(len(events))
	}
	buf := chat.NewBuffer()
	var ids [4]string
	for i, e := range events {
		if e.Kind != "gift" || e.Amount != nil || !strings.HasPrefix(e.Text, name+" ×") {
			t.Fatal(i, e)
		}
		if i >= 4 {
			if e.Icons != nil {
				t.Fatal("missing or malformed material inherited the previous item's artwork")
			}
			continue
		}
		if e.Icons == nil || len(*e.Icons) != 1 {
			t.Fatal(i, e)
		}
		icon := (*e.Icons)[0]
		e.Protocol = "web"
		want := path
		if i < 2 {
			e.Protocol, want = "official", "open-"+path
		}
		ids[i] = icon.ID
		if icon.Code != name || icon.File != want || icon.Offset != 0 || len(icon.ID) != 32 {
			t.Fatal(i, icon)
		}
		raw, _ := json.Marshal(e)
		if strings.Contains(string(raw), file) || strings.Contains(string(raw), "hdslb") {
			t.Fatal("remote gift URL leaked into the client")
		}
		buf.Publish(e)
		if v := buf.RecentIcons("bilibili", "8", e.Protocol, 24); len(v) != 1 || v[0].ID != icon.ID {
			t.Fatal(i, v)
		}
	}
	if ids[0] != ids[1] || ids[2] != ids[3] || ids[0] == ids[2] ||
		events[0].SourceUnits != "90 金瓜子/个" || events[2].SourceUnits != "22 gold" {
		t.Fatal(ids, events)
	}
	if len(buf.RecentIcons("bilibili", "8", "official", 24)) != 0 || len(buf.RecentIcons("bilibili", "9", "web", 24)) != 0 {
		t.Fatal("retained another room or protocol")
	}
	for _, bad := range []string{`123`, `null`, `{"url":"https://example.org"}`, fmt.Sprintf("%q", webURL+"?id=5")} {
		msgs := collectBili(t, "8", fmt.Sprintf(open, 3, bad), fmt.Sprintf(web, `{"img_basic":`+bad+`}`))
		if len(msgs) != 2 || msgs[0].Icons != nil || msgs[1].Icons != nil {
			t.Fatal("malformed gift art changed the event", msgs)
		}
	}
	material, err := proto.Marshal(&webpb.GiftMaterial{ImgBasic: webURL})
	if err != nil || string(material) != string(info) {
		t.Fatal("unexpected material format")
	}
}

func TestBiliRoomIcons(t *testing.T) {
	const file = "afffffffffffffffffffffffffffffffffffffff.png"
	const url = "http://i2.hdslb.com/bfs/live/" + file
	const dm = `{"cmd":"LIVE_OPEN_PLATFORM_DM","data":{"room_id":8,"msg":"[笑]","dm_type":1,"emoji_img_url":"%s","reply_uname":"乙"}}`
	const big = `{"cmd":"DANMU_MSG","info":[[0,1,25,0,0,0,0,0,0,0,0,0,0,{"emoticon_unique":"room_8_7","url":"%s"}],"[笑]",[44,"甲"]]}`
	const small = `{"cmd":"DANMU_MSG","info":[[0,1,25,0,0,0,0,0,0,0,0,0,0,null,null,{"extra":{"emots":{"[笑]":{"emoticon_unique":"emoji_1","url":"%s"},"[冷]":{"emoticon_unique":"emoji_2","url":"%s"}}}}],"你好[笑]!",[44,"甲"]]}`
	packets := collectBili(t, "8", fmt.Sprintf(dm, url), fmt.Sprintf(big, url), fmt.Sprintf(small, url, url))
	if len(packets) != 3 {
		t.Fatal(packets)
	}
	buf := chat.NewBuffer()
	var id string
	for i, e := range packets {
		if e.Icons == nil || len(*e.Icons) != 1 {
			t.Fatalf("message %d: %+v", i, e)
		}
		icon := (*e.Icons)[0]
		if icon.Code != "[笑]" || icon.File != file || len(icon.ID) != 32 || (id != "" && icon.ID != id) {
			t.Fatal(i, icon)
		}
		id = icon.ID
		wire, _ := json.Marshal(e)
		if strings.Contains(string(wire), "hdslb") || strings.Contains(string(wire), file) || !strings.Contains(string(wire), id) {
			t.Fatal(string(wire))
		}
		if i > 0 {
			e.Protocol = "web"
		} else {
			e.Protocol = "official"
		}
		buf.Publish(e)
	}
	if v := buf.RecentIcons("bilibili", "8", "web", 24); len(v) != 1 || v[0].ID != id {
		t.Fatal(v)
	}
	if len(buf.RecentIcons("bilibili", "8", "official", 24)) != 0 {
		t.Fatal("read icons from an old protocol")
	}
	data, _ := json.Marshal(buf.Snapshot("bilibili"))
	if strings.Contains(string(data), id) || strings.Contains(string(data), "icons") {
		t.Fatal("leaked lookup keys during export")
	}
	buf.Publish(chat.Event{Kind: "text", RoomID: "42", Platform: "bilibili", Protocol: "web", Text: "[笑]"})
	if len(buf.RecentIcons("bilibili", "8", "web", 24)) > 0 || len(buf.RecentIcons("bilibili", "42", "web", 24)) > 0 {
		t.Fatal("read icons from a previous room")
	}
	for _, bad := range []string{url + "?token", url + "#1", url + "@23w", url + "/../", strings.Replace(url, "i2.", "i3.", 1), strings.Replace(url, ".com", ".com.example.org", 1), strings.Replace(url, "/live/", "/face/", 1), strings.Replace(url, ".png", ".svg", 1), strings.Replace(url, "http", "ftp", 1), strings.Replace(url, "i2.", "user@i2.", 1), "//i0.hdslb.com/bfs/live/" + file} {
		for _, e := range collectBili(t, "8", fmt.Sprintf(dm, bad), fmt.Sprintf(big, bad), fmt.Sprintf(small, bad, url)) {
			if e.Icons != nil || e.Text == "" {
				t.Fatal("untrusted file or lost plain text", bad)
			}
		}
	}
	regular := strings.Replace(fmt.Sprintf(dm, url), `"dm_type":1`, `"dm_type":0`, 1)
	malformed := strings.Replace(fmt.Sprintf(dm, url), `"`+url+`"`, `{"image":"invalid"}`, 1)
	out := collectBili(t, "8", regular, malformed)
	if len(out) != 2 || out[0].Icons != nil || out[1].Icons != nil {
		t.Fatal("untrusted official metadata", out)
	}
}

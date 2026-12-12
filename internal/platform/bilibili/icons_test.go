package bilibili

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/chat"
)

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

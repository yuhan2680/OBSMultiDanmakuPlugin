package huya

import (
	"bytes"
	"encoding/hex"
	"strings"
	"testing"

	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/chat"
)

var sampleRoom = broadcast{"alice", 888, 42, 123}

// Hand-encoded wire values. Fields not consumed by the adapter include
// sender IDs, a payment reference, decorations, and unknown trailing data.
const (
	message    = "\x0a\x00\x64\x1c\x26\x03Ann\x50\x03\x0b\x1c\x2c\x36\x06你好\xb0\x2a"
	gift       = "\x00\x11\x16\x03pay\x20\x03\x30\x2a\x40\x19\x66\x04Jane\xf6\x14\x04Rose\xf1\x18\x03\x78\xf0\x19\x2a"
	chatURI    = "\x05\x78"
	giftURI    = "\x19\x65"
	registered = "\x00\x11\x1d\x00\x00\x01\x0c"
)

func dataField(tag byte, body string) string {
	if len(body) > 127 {
		panic("test case requires a larger Tars length")
	}
	return string([]byte{tag<<4 | tBytes, 0, 0, byte(len(body))}) + body
}

func wrap(cmd byte, body string) []byte {
	return []byte(string([]byte{0, cmd}) + dataField(1, body))
}

func single(group string, notice string) []byte {
	body := "\x0c\x11" + chatURI + dataField(2, notice) + "\x3c"
	if group != "" {
		body += "\x46" + string(byte(len(group))) + group
	}
	return wrap(cmdPush, body+"\x50\x07")
}

func batch(group string, count byte, events string) []byte {
	return wrap(cmdBatch, "\x06"+string(byte(len(group)))+group+"\x19\x00"+string(count)+events)
}

func item(uri, body string, id byte) string {
	return "\x0a\x01" + uri + dataField(1, body) + "\x20" + string(id) + "\x0b"
}

func collect(raw []byte) []chat.Event {
	var got []chat.Event
	cmd, body := command(raw)
	sampleRoom.push(cmd, body, func(e chat.Event) { got = append(got, e) })
	return got
}

func TestSubscriberPackets(t *testing.T) {
	if got := hex.EncodeToString(sampleRoom.subscribe()); got != "00101d00001709000206076c6976653a34320607636861743a34321600" {
		t.Fatal(got)
	}
	if got := hex.EncodeToString(heartbeat()); got != "00141d000c" {
		t.Fatal(got)
	}
	cmd, body := command([]byte(registered))
	if code, ok := body.at(0).integer(); !ok || code != 0 || cmd != cmdSubscribed {
		t.Fatal(cmd, body)
	}
}

func TestPublicChatAndGift(t *testing.T) {
	packet := batch("live:42", 2, item(chatURI, message, 7)+item(giftURI, gift, 8))
	rows := collect(packet)
	if len(rows) != 2 {
		t.Fatal(rows)
	}
	want := chat.Event{RoomID: "alice", EventID: "huya:7", Kind: "text", Text: "你好", AuthorName: "Ann", Badges: "贵族 Lv.3"}
	if rows[0] != want || rows[1] != (chat.Event{RoomID: "alice", EventID: "huya:8", Kind: "gift", Text: "Rose", SourceUnits: "× 3"}) {
		t.Fatal(rows)
	}
	buf := chat.NewBuffer()
	for _, packet := range [][]byte{single("", message), packet, single("chat:42", message[:len(message)-2])} {
		got := collect(packet)
		if len(got) == 0 || got[0] != want {
			t.Fatal(got)
		}
		for _, e := range got {
			e.Platform = "huya"
			buf.Publish(e)
		}
	}
	saved, _, stop := buf.Subscribe()
	defer stop()
	if len(saved) != 2 {
		t.Fatal("duplicate push", len(saved))
	}
	masked := strings.Replace(gift, "\xf6\x14\x04Rose", "", 1)
	fallback := collect(batch("chat:42", 1, item(giftURI, masked, 0)))
	if len(fallback) != 1 || fallback[0].EventID != "" || fallback[0].Text != "礼物 #17" || fallback[0].AuthorName != "" {
		t.Fatal(fallback)
	}
}

func TestRejectCrossRoomAndMalformedNotices(t *testing.T) {
	for _, p := range [][]byte{
		single("live:43", message), single("chat:42", message[:len(message)-1]+"\x2b"), single("chat:042", message),
		single("", message[:len(message)-2]), single("live:42", message[:len(message)-2]+"\xb6\x00"),
		single("chat:42", strings.Replace(message, "你好", "bad\xffxx", 1)), single("chat:42", message+"\xb0\x2a"),
		batch("chat:43", 1, item(chatURI, message, 9)), batch("live:42", 2, item(chatURI, message, 9)),
		batch("live:42", 1, item("\x12\x13", message, 8)), batch("live:42", 1, item(giftURI, gift[:len(gift)-1]+"\x2b", 8)),
		batch("live:42", 1, item(giftURI, strings.Replace(gift, "\x03\x78", "\x03\x79", 1), 8)),
		batch("live:42", 1, item(giftURI, strings.Replace(gift, "\x30\x2a", "\x30\x2b", 1), 8)),
		batch("live:42", 1, item(giftURI, strings.Replace(gift, "\x20\x03", "\x20\xff", 1), 8)),
	} {
		if got := collect(p); len(got) != 0 {
			t.Errorf("unexpected event %v", got)
		}
	}
	good := single("chat:42", message)
	for i := range len(good) {
		if len(collect(good[:i])) != 0 {
			t.Fatalf("truncated packet %d", i)
		}
	}
}

func TestBoundedTars(t *testing.T) {
	for _, raw := range [][]byte{
		{}, {11}, {15}, {14}, {0xfe}, {0xf0, 1, 1}, {0x0c, 0x0c}, {13, 6, 12}, {13, 0, 0, 255},
		{7, 255, 255, 255, 255}, {9, 2, 0x7f, 0xff, 0xff, 0xff}, {9, 0, 1, 0x1c}, {8, 0, 1, 12, 12},
		{10, 12}, {10, 27}, {6, 1}, {9, 10, 11}, {9, 0, 1, 11},
		bytes.Repeat([]byte{10}, maxDepth+2), bytes.Repeat([]byte{12}, maxFrame+1),
		append([]byte{9, 1, 0x20, 0}, bytes.Repeat([]byte{12}, 8192)...),
	} {
		if parse(raw) != nil {
			t.Errorf("accepted malformed input of length %d", len(raw))
		}
	}
	v := parse([]byte("\x08\x00\x01\x0c\x1c\x14bits\x25double!!\x37\x00\x00\x00\x03abc\x43\xff\xff\xff\xff\xff\xff\xff\xfe"))
	if len(v) != 5 || v.at(4).number != -2 || string(v.at(3).raw) != "abc" {
		t.Fatal("skipping optional fields", v)
	}
}

func FuzzPush(f *testing.F) {
	f.Add(single("chat:42", message))
	f.Add(batch("live:42", 1, item(giftURI, gift, 1)))
	f.Add([]byte(registered))
	f.Fuzz(func(t *testing.T, raw []byte) {
		got := collect(raw)
		if len(got) > 256 {
			t.Fatal("unbounded batch")
		}
		for _, e := range got {
			if e.RoomID != "alice" || e.AuthorID != "" || e.Text == "" || (e.Kind != "text" && e.Kind != "gift") {
				t.Fatalf("invalid event")
			}
		}
	})
}

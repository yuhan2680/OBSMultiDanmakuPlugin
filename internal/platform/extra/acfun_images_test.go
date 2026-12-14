package extra

import (
	"encoding/json"
	"strings"
	"testing"

	ac "github.com/orzogc/acfundanmu"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/chat"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/platform/acicon"
)

func TestAcFunGiftArtwork(t *testing.T) {
	const file = "giftCenter-20200316110407BdolKFLb.png"
	g := &ac.Gift{Count: 2, Combo: 3, Value: 1123, GiftDetail: ac.GiftDetail{GiftID: 1, GiftName: "礼物 A", PayWalletType: 1, SmallPngPic: "https://static.yximgs.com/bs2/giftCenter/" + file}}
	record := acToWorker(acEvent("42", g))
	if len(record.Pictures) != 1 {
		t.Fatal(record)
	}
	read := func(ok bool) {
		t.Helper()
		wire, _ := json.Marshal(record)
		e, accepted := acFromWorker(wire, "42")
		if !accepted || e.Kind != "gift" || e.Text != "送出 礼物 A" || e.SourceUnits != "× 6" || e.Amount == nil || e.Amount.Decimal != "1.123" {
			t.Fatal(e)
		}
		e.Protocol = "web"
		b := chat.NewBuffer()
		b.Publish(e)
		icons := b.RecentIcons("acfun", "42", "web", 24)
		if ok && (len(icons) != 1 || icons[0].File != file) || !ok && len(icons) != 0 {
			t.Fatal(icons)
		}
		history, _, cancel := b.Subscribe()
		cancel()
		body, _ := json.Marshal(history)
		if strings.Contains(string(body), "giftCenter") || strings.Contains(string(body), "yximgs") {
			t.Fatal("worker-only location in browser history")
		}
	}
	read(true)
	record.Pictures[0].Code = "送出 其他礼物"
	read(false)
	record.Pictures[0].Code = record.Text
	record.Pictures[0].Offset = 1
	read(false)
	record.Pictures[0].Offset = 0
	record.Pictures[0].File = "1587040894618third_party_s35465986.png"
	read(false)
	g.SmallPngPic = "https://example.invalid/" + file
	record = acToWorker(acEvent("42", g))
	read(false)
}

func TestAcFunRichTextWorkerImageBoundary(t *testing.T) {
	const img1 = "1587040894618third_party_s35465986.png"
	const img2 = "1595489003553third_party_s94701384.gif"
	e := acEvent("42", &ac.RichText{Segments: []ac.RichTextSegment{
		&ac.RichTextPlain{Text: "🎵你好"},
		&ac.RichTextImage{AlternativeText: "acmini", Pictures: []string{"https://invalid.example/ignored", acicon.Origin + img1}},
		&ac.RichTextPlain{Text: "呀"},
		&ac.RichTextImage{AlternativeText: "acmini", Pictures: []string{"https://hw2.a.kwimgs.com/bs2/emotion/" + img2}},
		&ac.RichTextPlain{Text: "！acmini"},
		&ac.RichTextImage{Pictures: []string{"https://ali2.a.yximgs.com/bs2/emotion/" + img1}},
	}})
	if e.Text != "🎵你好acmini呀acmini！acmini[图片]" || e.Icons == nil || len(*e.Icons) != 3 {
		t.Fatal("missing rich text")
	}
	raw, err := json.Marshal(acToWorker(e))
	if err != nil || strings.Contains(string(raw), "https") || !strings.Contains(string(raw), img1) {
		t.Fatal("invalid worker metadata")
	}
	if _, ok := acFromWorker(raw, "41"); ok {
		t.Fatal("crossed rooms")
	}
	received, ok := acFromWorker(raw, "42")
	if !ok || received.Icons == nil || len(*received.Icons) != 3 {
		t.Fatal("lost images")
	}
	all := *received.Icons
	if all[0].Offset != 4 || all[1].Offset != 11 || all[2].Offset != 24 || all[2].Code != "[图片]" || all[0].ID == all[1].ID || all[1].File != img2 {
		t.Fatal("wrong UTF-16 offset or missing label")
	}
	received.Protocol = "web"
	buf := chat.NewBuffer()
	buf.Publish(received)
	if len(buf.RecentIcons("acfun", "42", "web", 24)) != 3 {
		t.Fatal("cache missing icons")
	}
	history, _, stop := buf.Subscribe()
	defer stop()
	browser, _ := json.Marshal(history)
	if strings.Contains(string(browser), "third_party") || strings.Contains(string(browser), "pictures") || !strings.Contains(string(browser), all[1].ID) {
		t.Fatal("invalid public JSON")
	}
	export, _ := json.Marshal(buf.Snapshot("acfun"))
	if strings.Contains(string(export), "icons") || strings.Contains(string(export), all[1].ID) || strings.Contains(string(export), "third_party") || !strings.Contains(string(export), "acmini") {
		t.Fatal("export lost text or disclosed native image metadata")
	}
	for _, mode := range []string{"browser", "local", "official"} {
		other := chat.NewBuffer()
		received.Protocol = mode
		other.Publish(received)
		if len(other.RecentIcons("acfun", "42", mode, 24)) != 0 {
			t.Fatal("foreign protocol requested an image")
		}
	}
}

func TestAcFunPicturesRejectUnsafeSourcesAndMalformedRecords(t *testing.T) {
	const image = "1587040894618third_party_s35465986.png"
	for _, source := range []string{"https://ty2.a.kwimgs.com.invalid/bs2/emotion/" + image, acicon.Origin + image + "?token=private", acicon.Origin + "../" + image, acicon.Origin + image + "#x", "http://ty2.a.kwimgs.com/bs2/emotion/" + image, "https://x@ty2.a.kwimgs.com/bs2/emotion/" + image} {
		e := acEvent("42", &ac.RichText{Segments: []ac.RichTextSegment{&ac.RichTextImage{AlternativeText: "[图]", Pictures: []string{source}}}})
		if e.Text != "[图]" || e.Icons != nil {
			t.Fatal("invalid image was eligible for loading")
		}
	}
	e := chat.Event{Platform: "acfun", Kind: "text", RoomID: "42", Text: "[图]"}
	for _, p := range []acPicture{{"[图]", image, 1}, {"x", image, 0}, {"[图]", "file", 0}, {"[图]", image, -1}, {"[图]", image, 999999}} {
		raw, _ := json.Marshal(acRecord{Event: e, Pictures: []acPicture{p}})
		if result, ok := acFromWorker(raw, "42"); !ok || result.Icons != nil || result.Text != e.Text {
			t.Fatal("failed to preserve text safely")
		}
	}
	e.AddIcon("[图]", image)
	raw, _ := json.Marshal(e)
	if _, ok := acFromWorker(raw, "42"); ok {
		t.Fatal("trusted unauthenticated local lookup key")
	}
}

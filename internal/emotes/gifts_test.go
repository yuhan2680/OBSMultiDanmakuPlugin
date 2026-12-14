package emotes

import (
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/chat"
)

var sampleAcGift = chat.NativeIcon{ID: "acGift", Code: "送出 礼物 A", File: "giftCenter-20200316110407BdolKFLb.png"}
var sampleDyGift = chat.NativeIcon{ID: "dyGift", Code: "送出 赞", File: "/2018/11/29/42669592fba5a9c067614dee8feea7de.gif"}

func TestAcFunDouyuGiftCache(t *testing.T) {
	c := New()
	defer c.Close()
	img := packImage(t)
	want := []string{
		"https://static.yximgs.com/bs2/giftCenter/" + sampleAcGift.File,
		"https://ty2.a.kwimgs.com/bs2/emotion/1587040894618third_party_s35465986.png",
		"https://gfs-op.douyucdn.cn/dygift" + sampleDyGift.File,
	}
	c.client.Transport = transport(func(r *http.Request) (*http.Response, error) {
		if len(want) == 0 || r.URL.String() != want[0] || r.Method != "GET" || r.Body != nil || len(r.Header) > 0 {
			t.Fatal("unexpected image request")
		}
		want = want[1:]
		return fixture(200, img), nil
	})
	for _, item := range []chat.NativeIcon{sampleAcGift, sampleDyGift} {
		for _, invalid := range []chat.NativeIcon{
			{ID: item.ID, Code: item.Code, File: item.File + "?room=42"},
			{ID: item.ID, Code: item.Code, File: item.File, Offset: 1},
			{ID: item.ID, Code: "[表情]", File: item.File},
		} {
			if _, err := c.SyncAcFun(t.Context(), "42", []chat.NativeIcon{invalid}); !errors.Is(err, ErrAcFunIcons) {
				t.Fatal(err)
			}
			if _, err := c.SyncDouyu(t.Context(), "42", []chat.NativeIcon{invalid}); !errors.Is(err, ErrDouyuIcons) {
				t.Fatal(err)
			}
		}
	}
	rich := chat.NativeIcon{ID: "face", Code: "[表情]", File: "1587040894618third_party_s35465986.png"}
	a, err := c.SyncAcFun(t.Context(), "42", []chat.NativeIcon{sampleAcGift, sampleDyGift, rich})
	if err != nil || len(a.Items) != 2 || !a.Items[0].Gift || a.Items[1].Gift {
		t.Fatal(a, err)
	}
	d, err := c.SyncDouyu(t.Context(), "42", []chat.NativeIcon{sampleAcGift, sampleDyGift, rich})
	if err != nil || len(d.Items) != 3 || len(want) != 0 {
		t.Fatal(d, err)
	}
	items, rev := c.Snapshot()
	for _, v := range items {
		if _, ok := c.CachedImage(v, rev); !ok || v.RoomID != "42" || !v.Channel || v.Platform != v.Provider || v.Gift != (v.ID != "face") {
			t.Fatal(v)
		}
	}
	raw, _ := json.Marshal(items)
	if strings.Contains(string(raw), "giftCenter") || strings.Contains(string(raw), ".gif") || strings.Contains(string(raw), ".png") {
		t.Fatal("art paths in the UI")
	}
	c.Expire(time.Now().Add(time.Hour))
	if len(c.Items()) != 0 {
		t.Fatal("expired pictures retained")
	}
	if _, ok := c.CachedImage(items[0], rev); ok {
		t.Fatal("stale preview available")
	}
}

// Optional checks against public catalog samples. No chat connection or account.
func TestDouyuPublicPropArt(t *testing.T) {
	if os.Getenv("MULTISTREAM_TEST_GIFT_ICONS") != "1" {
		t.Skip("optional static prop pictures")
	}
	c := New()
	defer c.Close()
	props := []chat.NativeIcon{
		{ID: "prop1", Code: "送出 小怪兽", File: "/1805/c592faf2794ccb353ca45b5c6d9bf172.gif"},
		{ID: "prop2", Code: "送出 高速自行车", File: "/2019/06/27/aef6a819aab6f6162ea907ecdfe3236e.png"},
	}
	if _, err := c.SyncDouyu(t.Context(), "42", props); err != nil {
		t.Fatal(err)
	}
	items, rev := c.Snapshot()
	for _, v := range items {
		asset, ok := c.CachedImage(v, rev)
		if !ok || !v.Gift {
			t.Fatal(v)
		}
		t.Logf("prop: %s %d bytes", asset.MIME, len(asset.Data))
	}
	if len(items) != len(props) {
		t.Fatalf("loaded %d of %d samples", len(items), len(props))
	}
}

func TestAcFunDouyuPublicGiftArt(t *testing.T) {
	if os.Getenv("MULTISTREAM_TEST_GIFT_ICONS") != "1" {
		t.Skip("optional static gift pictures")
	}
	c := New()
	defer c.Close()
	if _, err := c.SyncAcFun(t.Context(), "42", []chat.NativeIcon{sampleAcGift, {ID: "ac2", Code: "送出 示例", File: "giftCenter-20261029111352diGCwBxv.gif"}}); err != nil {
		t.Fatal(err)
	}
	if _, err := c.SyncDouyu(t.Context(), "42", []chat.NativeIcon{sampleDyGift, {ID: "dy2", Code: "送出 超级火箭", File: "/2024/01/19/23290972590554098551228f12aa1d44.png"}}); err != nil {
		t.Fatal(err)
	}
	items, rev := c.Snapshot()
	for _, v := range items {
		asset, ok := c.CachedImage(v, rev)
		if !ok || !v.Gift {
			t.Fatal(v)
		}
		t.Logf("%s: %s %d bytes", v.Provider, asset.MIME, len(asset.Data))
	}
	if len(items) != 4 {
		t.Fatalf("loaded %d of 4 samples", len(items))
	}
}

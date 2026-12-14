package emotes

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/chat"
)

func TestBiliIconSource(t *testing.T) {
	cache := New()
	defer cache.Close()
	img := packImage(t)
	var requests int
	cache.client.Transport = transport(func(r *http.Request) (*http.Response, error) {
		if r.Method != "GET" || r.URL.Scheme != "https" || r.URL.Host != "i0.hdslb.com" || r.Body != nil || len(r.Header) != 0 || r.URL.RawQuery != "" || r.URL.Path != fmt.Sprintf("/bfs/live/%040x.png", requests) {
			t.Fatalf("invalid Bilibili icon request: %v", r.URL)
		}
		requests++
		if requests == 1 {
			res := fixture(http.StatusFound, nil)
			res.Header = http.Header{"Location": []string{"https://third-party.invalid/redirect"}}
			return res, nil
		}
		return fixture(200, img), nil
	})
	for _, file := range []string{"bad", "..", "//third-party.invalid", "/bfs/live/a.png", strings.Repeat("a", 40) + ".png?q", strings.Repeat("a", 40) + ".html"} {
		if _, err := cache.SyncBilibili(t.Context(), "123", []chat.NativeIcon{{ID: "a", Code: "[笑]", File: file}}); !errors.Is(err, ErrBiliIcons) {
			t.Fatal(err)
		}
	}
	var icons []chat.NativeIcon
	for i := 0; i < 48; i++ {
		icons = append(icons, chat.NativeIcon{ID: fmt.Sprint(i), Code: "[笑]", File: fmt.Sprintf("%040x.png", i)})
	}
	for _, room := range []string{"0", "-1", "", "room", "1?token"} {
		if _, err := cache.SyncBilibili(t.Context(), room, icons); !errors.Is(err, ErrBiliIcons) {
			t.Fatal(room, err)
		}
	}
	pack, err := cache.SyncBilibili(t.Context(), "123", icons)
	if err != nil || requests != RecentIconLimit || len(pack.Items) != 23 || pack.Skipped != 1 {
		t.Fatal(requests, len(pack.Items), err)
	}
	data, _ := json.Marshal(pack)
	if strings.Contains(string(data), ".png") {
		t.Fatal("leaked CDN path")
	}
	for _, v := range pack.Items {
		if v.Provider != "bilibili" || v.Platform != "bilibili" || v.RoomID != "123" || !v.Channel || v.stickerPath != "" {
			t.Fatal(v)
		}
		if _, ok := cache.Image("bilibili-channel-bilibili", v.ID); !ok {
			t.Fatal("missing local asset")
		}
	}
	if _, err := cache.SyncBilibili(t.Context(), "123", icons); !errors.Is(err, limited) {
		t.Fatal("missing rate limit")
	}
	cache.Expire(time.Now().Add(time.Hour))
	if _, ok := cache.Image("bilibili-channel-bilibili", "1"); ok || len(cache.Items()) != 0 {
		t.Fatal("expired image visible")
	}
}

func TestBiliGiftArtwork(t *testing.T) {
	cache := New()
	defer cache.Close()
	const file = "824714c830966d7bec381e35ef808b1f478e21ee.png"
	const name = "盲盒 · 星 星"
	image := packImage(t)
	hits := 0
	cache.client.Transport = transport(func(r *http.Request) (*http.Response, error) {
		hits++
		if r.Method != "GET" || len(r.Header) != 0 || r.URL.String() != "https://i0.hdslb.com/bfs/open-live/"+file {
			t.Fatal("unexpected image request", r.URL)
		}
		return fixture(200, image), nil
	})
	pack, err := cache.SyncBilibili(t.Context(), "8", []chat.NativeIcon{
		{ID: "gift", Code: name, File: "open-live/" + file},
		{ID: "emote", Code: name, File: file},
		{ID: "other", Code: name, File: "face/" + file},
		{ID: "misplaced", Code: name, File: "live/" + file, Offset: 1},
		{ID: "invalid", Code: "https://example.org", File: "live/" + file},
	})
	if err != nil || hits != 1 || len(pack.Items) != 1 || !pack.Items[0].Gift || pack.Items[0].Name != name || pack.Items[0].RoomID != "8" || pack.Items[0].stickerPath != "" {
		t.Fatal(err, hits, pack.Items)
	}
}

// Public protocol examples linked from docs/acceptance.md.
// Explicit opt-in only. No room connection, credentials or persistent files.
func TestBiliIconPublicExamples(t *testing.T) {
	if os.Getenv("MULTISTREAM_TEST_BILI_ICONS") != "1" {
		t.Skip("set MULTISTREAM_TEST_BILI_ICONS=1 to check public emotes and gifts")
	}
	c := New()
	defer c.Close()
	pack, err := c.SyncBilibili(t.Context(), "1", []chat.NativeIcon{
		{ID: "1", Code: "[sample]", File: "c45b116a620ba68ce4a6d0ce7bcfc629a4cbbf98.png"},
		{ID: "2", Code: "[墨镜]", File: "5e01c237642c8b662a69e21b8e0fbe6e7dbc2aa1.png"},
		{ID: "3", Code: "爱心抱枕", File: "live/824714c830966d7bec381e35ef808b1f478e21ee.png"},
		{ID: "4", Code: "蛋糕精灵", File: "open-live/44b7b59df3d96f51bbdae937beeae9a20d65e080.png"},
	})
	if err != nil || len(pack.Items) != 4 {
		t.Fatal("expected all sample images", err, len(pack.Items))
	}
	for _, v := range pack.Items {
		img, ok := c.Image("bilibili-channel-bilibili", v.ID)
		if !ok {
			t.Fatal("missing sample")
		}
		t.Logf("example %s verified %s bytes=%d", v.ID, img.MIME, len(img.Data))
	}
}

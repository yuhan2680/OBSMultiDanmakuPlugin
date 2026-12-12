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

const czRoom = "0123456789abcdef0123456789abcdef"

func TestChzzkImages(t *testing.T) {
	c := New()
	defer c.Close()
	body := packImage(t)
	got := 0
	c.client.Transport = transport(func(r *http.Request) (*http.Response, error) {
		expected := "https://ssl.pstatic.net/static/nng/glive/icon/d_45.gif"
		if got == 1 {
			expected = "https://nng-phinf.pstatic.net/glive/subscription/emoji/" + czRoom + "/1/Hi.png"
		} else if got == 2 {
			expected = "https://ssl.pstatic.net/static/nng/glive/icon/b_07.gif"
		}
		if r.Method != "GET" || len(r.Header) != 0 || r.Body != nil || r.URL.String() != expected {
			t.Fatal("unexpected image request", r.URL)
		}
		got++
		if got == 1 {
			return fixture(404, nil), nil
		}
		return fixture(200, body), nil
	})
	icons := []chat.NativeIcon{
		{ID: "i", Code: "{:Hi:}", File: "d_45.gif"},
		{ID: "j", Code: "{:Hi:}", File: "1/Hi.png"},
		{ID: "k", Code: "{:Hi:}", File: "b_07.gif"},
	}
	for _, tt := range []struct {
		room   string
		values []chat.NativeIcon
	}{
		{"wrong", icons},
		{czRoom, []chat.NativeIcon{{ID: "i", Code: "{:Hi:}", File: "1/Wrong.png"}}},
		{czRoom, []chat.NativeIcon{{ID: "i", Code: "{:Hi:}", File: "https://bad.example/glive/d_45.gif"}}},
	} {
		if _, err := c.SyncChzzk(t.Context(), tt.room, tt.values); !errors.Is(err, ErrChzzkIcons) || got != 0 {
			t.Fatal("accepted unbound image", err, got)
		}
	}
	p, err := c.SyncChzzk(t.Context(), czRoom, icons)
	if err != nil || got != 3 || len(p.Items) != 2 || p.Skipped != 1 || p.Items[0].ID != "j" || p.Items[1].ID != "k" {
		t.Fatal(err, got, len(p.Items))
	}
	for _, item := range p.Items {
		if _, ok := c.Image("chzzk-channel-chzzk", item.ID); !ok || !item.Channel || item.RoomID != czRoom || item.Platform != "chzzk" || item.stickerPath != "" {
			t.Fatal("image not scoped")
		}
	}
	if raw, _ := json.Marshal(p); strings.Contains(string(raw), ".png") || strings.Contains(string(raw), ".gif") || strings.Contains(string(raw), "pstatic") {
		t.Fatal("origin in console list")
	}
	if _, err := c.SyncChzzk(t.Context(), czRoom, icons); !errors.Is(err, limited) {
		t.Fatal("not rate limited", err)
	}
	c.Expire(time.Now().Add(time.Hour))
	if len(c.Items()) != 0 {
		t.Fatal("cache did not expire")
	}
}

// Only static images. No connection to a channel and no member identifier.
func TestChzzkImagesPublicExamples(t *testing.T) {
	if os.Getenv("MULTISTREAM_TEST_CHZZK_ICONS") != "1" {
		t.Skip("optional public static image examples")
	}
	c := New()
	defer c.Close()
	p, err := c.SyncChzzk(t.Context(), czRoom, []chat.NativeIcon{
		{ID: "1", File: "cheese01.png", Code: "{:치즈:}"},
		{ID: "2", File: "b_07.gif", Code: "{:smile:}"},
	})
	if err != nil || len(p.Items) != 2 {
		t.Fatal("expected both samples", err, len(p.Items))
	}
	for _, v := range p.Items {
		img, ok := c.Image("chzzk-channel-chzzk", v.ID)
		if !ok {
			t.Fatal("missing static image")
		}
		t.Logf("verified static image %s, %s, %d bytes", v.ID, img.MIME, len(img.Data))
	}
}

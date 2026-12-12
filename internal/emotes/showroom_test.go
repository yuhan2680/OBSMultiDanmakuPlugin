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

func TestShowroomGiftLabel(t *testing.T) {
	c := New()
	defer c.Close()
	body := packImage(t)
	requests := 0
	c.client.Transport = transport(func(r *http.Request) (*http.Response, error) {
		if r.Method != "GET" || r.URL.String() != "https://static.showroom-live.com/image/gift/3000421_s.png" || len(r.Header) > 0 || r.Body != nil {
			t.Fatal("unexpected gift lookup")
		}
		requests++
		return fixture(200, body), nil
	})
	v := chat.NativeIcon{ID: "gift", Code: "Twinkle star", File: "3000421_s.png"}
	invalid := []chat.NativeIcon{v, v, v, v}
	invalid[0].Code = "line\nbreak"
	invalid[1].File = "https://example.org/123_s.png"
	invalid[2].Offset = 1
	invalid[3].File = "3000421_s.png?v=23"
	if _, err := c.SyncShowroom(t.Context(), "demo", invalid); !errors.Is(err, ErrShowroomIcons) || requests != 0 {
		t.Fatal("invalid images", err)
	}
	if _, err := c.SyncShowroom(t.Context(), "wrong/path", []chat.NativeIcon{v}); !errors.Is(err, ErrShowroomIcons) || requests != 0 {
		t.Fatal("wrong room", err)
	}
	p, err := c.SyncShowroom(t.Context(), "demo", []chat.NativeIcon{v})
	if err != nil || len(p.Items) != 1 || p.Items[0].Name != v.Code || p.Items[0].RoomID != "demo" || p.Items[0].Platform != "showroom" || requests != 1 {
		t.Fatal(err, requests, p.Items)
	}
	if _, ok := c.Image("showroom-channel-showroom", v.ID); !ok {
		t.Fatal("missing gift")
	}
	if b, _ := json.Marshal(p); strings.Contains(string(b), ".png") {
		t.Fatal("file name exposed")
	}
	if validPackLabel("acfun", v.Code) || validPackLabel("twitch", v.Code) || validName(v.Code) {
		t.Fatal("spaces accepted as a chat code")
	}
	c.Expire(time.Now().Add(time.Hour))
	if len(c.Items()) != 0 {
		t.Fatal("artwork retained")
	}
}

// Public catalogue samples only. Does not connect to a live room.
func TestShowroomPublicGiftArt(t *testing.T) {
	if os.Getenv("MULTISTREAM_TEST_SHOWROOM_ICONS") != "1" {
		t.Skip("optional public gift images")
	}
	c := New()
	defer c.Close()
	p, err := c.SyncShowroom(t.Context(), "fixture", []chat.NativeIcon{
		{ID: "1", File: "3000421_s.png", Code: "Twinkle star"},
		{ID: "2", File: "3001664_m.png", Code: "Oops"},
	})
	if err != nil || len(p.Items) != 2 {
		t.Fatal(err, len(p.Items))
	}
	for _, v := range p.Items {
		a, ok := c.Image("showroom-channel-showroom", v.ID)
		if !ok {
			t.Fatal("gift missing")
		}
		t.Logf("verified artwork %s, %s, %d bytes", v.ID, a.MIME, len(a.Data))
	}
}

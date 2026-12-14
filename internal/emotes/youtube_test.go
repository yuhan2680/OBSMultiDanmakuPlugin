package emotes

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/chat"
)

func TestYouTubeImages(t *testing.T) {
	const code, video = ":wave:", "Video-ABC_1"
	c := New()
	defer c.Close()
	body := packImage(t)
	const origin = "https://yt3.ggpht.com/"
	var items []chat.NativeIcon
	for i := 0; i < 25; i++ {
		name := strings.Repeat(string(rune('a'+i)), 72) + "=w24-h24-c-k-nd"
		items = append(items, chat.NativeIcon{ID: string(rune('a' + i)), Code: code, File: name})
	}
	calls := 0
	c.client.Transport = transport(func(r *http.Request) (*http.Response, error) {
		if calls >= 24 || r.Method != "GET" || len(r.Header) != 0 || r.Body != nil || r.URL.String() != origin+items[calls].File {
			t.Fatal("unexpected image request", r.URL)
		}
		calls++
		if calls == 1 {
			return fixture(404, nil), nil
		}
		return fixture(200, body), nil
	})
	for _, tc := range []struct {
		room string
		item chat.NativeIcon
	}{
		{"@channel", items[0]},
		{video, chat.NativeIcon{ID: "a", Code: code, File: origin + items[0].File}},
		{video, chat.NativeIcon{ID: "a", Code: code, File: items[0].File + "?extra"}},
		{video, chat.NativeIcon{ID: "a", Code: "username", File: items[0].File}},
	} {
		if _, err := c.SyncYouTube(t.Context(), tc.room, []chat.NativeIcon{tc.item}); !errors.Is(err, ErrYouTubeIcons) || calls != 0 {
			t.Fatal("invalid source", tc, err)
		}
	}
	p, err := c.SyncYouTube(t.Context(), video, items)
	if err != nil || calls != 24 || p.Skipped != 1 || len(p.Items) != 23 || len(c.Items()) != 23 {
		t.Fatal(err, calls, p.Skipped, len(p.Items))
	}
	for _, item := range p.Items {
		if _, ok := c.Image("youtube-channel-youtube", item.ID); !ok || !item.Channel || item.RoomID != video || item.Platform != "youtube" || item.stickerPath != "" {
			t.Fatal("wrong scope", item)
		}
	}
	if raw, _ := json.Marshal(p); strings.Contains(string(raw), "ggpht") || strings.Contains(string(raw), "=w24") {
		t.Fatal("private path in manifest")
	}
	if _, err := c.SyncYouTube(t.Context(), video, items); !errors.Is(err, limited) {
		t.Fatal("not rate limited", err)
	}
	c.Expire(time.Now().Add(time.Hour))
	if len(c.Items()) != 0 {
		t.Fatal("expired images retained")
	}
}

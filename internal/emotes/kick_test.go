package emotes

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/chat"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/platform/kickchat"
)

func kickMessage(mode string, number int) chat.Event {
	e := chat.Event{Platform: "kick", RoomID: "artist", AuthorName: "private-name", Protocol: mode, Kind: "text",
		Text: fmt.Sprintf("secret [emote:%d:Wave]!", number)}
	kickchat.Decorate(&e, nil)
	return e
}

func TestKickNativeIcons(t *testing.T) {
	for _, mode := range []string{"official", "web"} {
		t.Run(mode, func(t *testing.T) {
			cache := New()
			defer cache.Close()
			img := packImage(t)
			var requests []string
			cache.client.Transport = transport(func(r *http.Request) (*http.Response, error) {
				if r.URL.Scheme != "https" || r.URL.Host != "files.kick.com" || r.Method != "GET" || r.URL.RawQuery != "" || r.Body != nil || len(r.Header) != 0 {
					t.Fatal("unexpected emote request")
				}
				requests = append(requests, r.URL.EscapedPath())
				return fixture(200, img), nil
			})
			m := kickMessage(mode, 123)
			for _, bad := range []string{"", "local", "browser"} {
				if _, err := cache.SyncKick(t.Context(), "artist", bad, []chat.Event{kickMessage(bad, 12)}); err == nil {
					t.Fatalf("trusted %s", bad)
				}
			}
			for _, changed := range []func(*chat.Event){
				func(e *chat.Event) { e.RoomID = "other" }, func(e *chat.Event) { e.Platform = "twitch" },
				func(e *chat.Event) { e.Protocol = "local" }, func(e *chat.Event) { e.Kind = "reward" },
				func(e *chat.Event) { e.Emotes = "" }, func(e *chat.Event) { e.Emotes = "Wave(321)" },
				func(e *chat.Event) { e.Emotes = "Wave(123/other)" }, func(e *chat.Event) { e.Emotes = "Other(123)" },
				func(e *chat.Event) { e.Text = "[emote:123:Other]" },
			} {
				fake := m
				changed(&fake)
				if _, err := cache.SyncKick(t.Context(), "artist", mode, []chat.Event{fake}); !errors.Is(err, noKickEmotes) {
					t.Fatal("unverified image", err)
				}
			}
			if len(requests) != 0 {
				t.Fatal(requests)
			}
			start := time.Now()
			result, err := cache.SyncKick(t.Context(), "artist", mode, []chat.Event{m, kickMessage(mode, 5), m})
			if err != nil || len(result.Items) != 2 || strings.Join(requests, ",") != "/emotes/123/fullsize,/emotes/5/fullsize" {
				t.Fatal(result, requests, err)
			}
			item := result.Items[0]
			if item.Name != "[emote:123:Wave]" || item.ID != "123" || item.Provider != "kick" || !item.Channel || item.Platform != "kick" || item.RoomID != "artist" {
				t.Fatal(item)
			}
			if _, err := cache.SyncKick(t.Context(), "artist", mode, []chat.Event{m}); !errors.Is(err, limited) {
				t.Fatal("missing cooldown")
			}
			key := channelKey("kick", "kick")
			cache.Expire(start.Add(59 * time.Minute))
			if _, ok := cache.Image(key, "123"); !ok {
				t.Fatal("expired early")
			}
			cache.Expire(time.Now().Add(time.Hour))
			if _, ok := cache.Image(key, "123"); ok || len(cache.Items()) != 0 {
				t.Fatal("expired image visible")
			}
		})
	}
}

// The public chat payload example in Kick's documentation contains these
// two image IDs. This optional smoke test never joins a room or saves files.
func TestKickPublicImageExamples(t *testing.T) {
	if os.Getenv("MULTISTREAM_TEST_KICK_ICONS") != "1" {
		t.Skip("set MULTISTREAM_TEST_KICK_ICONS=1 to request the two public examples from Kick")
	}
	c := New()
	defer c.Close()
	e := chat.Event{Platform: "kick", RoomID: "fixture", Protocol: "official", Kind: "text",
		Text: "[emote:4148074:HYPERCLAP] [emote:37226:KEKW]"}
	kickchat.Decorate(&e, nil)
	result, err := c.SyncKick(t.Context(), "fixture", "official", []chat.Event{e})
	if err != nil || len(result.Items) != 2 {
		t.Fatal("expected two sample images", err, len(result.Items))
	}
	for _, icon := range result.Items {
		img, ok := c.Image("kick-channel-kick", icon.ID)
		if !ok {
			t.Fatal("missing sample")
		}
		t.Logf("example %s verified %s bytes=%d", icon.ID, img.MIME, len(img.Data))
	}
}

func TestKickIconBounds(t *testing.T) {
	for _, bad := range []string{"..", "001", "0", "images/5", "1?token", "18446744073709551615", "-3", "a", "12%2F34"} {
		if imageURL("kick", bad) != "" {
			t.Fatal("unsafe identifier", bad)
		}
	}
	var events []chat.Event
	for i := 1; i <= 100; i++ {
		events = append(events, kickMessage("official", i))
	}
	items := kickIcons(events, "artist", "official")
	if len(items) != maxKickIcons || items[0].ID != "100" || items[len(items)-1].ID != "77" {
		t.Fatal("wrong selection", items)
	}
	cache := New()
	defer cache.Close()
	requests := 0
	cache.client.Transport = transport(func(r *http.Request) (*http.Response, error) {
		requests++
		if requests == 1 {
			res := fixture(302, nil)
			res.Header = make(http.Header)
			res.Header.Set("Location", "https://elsewhere.invalid/private")
			return res, nil
		}
		if r.URL.Host != "files.kick.com" {
			t.Fatal("redirect followed")
		}
		return fixture(429, nil), nil
	})
	if _, err := cache.SyncKick(t.Context(), "artist", "official", events); !errors.Is(err, limited) || requests != 2 || len(cache.Items()) != 0 {
		t.Fatal("continued after rate limit", err, requests)
	}
}

func TestKickRoomChangeCancelsImageFetch(t *testing.T) {
	cache := New()
	ready := make(chan struct{})
	result := make(chan error, 1)
	cache.client.Transport = transport(func(r *http.Request) (*http.Response, error) {
		close(ready)
		<-r.Context().Done()
		return nil, context.Canceled
	})
	go func() {
		_, err := cache.SyncKick(t.Context(), "artist", "web", []chat.Event{kickMessage("web", 42)})
		result <- err
	}()
	select {
	case <-ready:
	case <-time.After(time.Second):
		t.Fatal("request not ready")
	}
	cache.Close()
	select {
	case err := <-result:
		if err == nil || len(cache.Items()) != 0 {
			t.Fatal("closed image cache accepted a late result")
		}
	case <-time.After(time.Second):
		t.Fatal("request survived close")
	}
}

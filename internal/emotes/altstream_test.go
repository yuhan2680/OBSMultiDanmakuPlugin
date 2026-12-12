package emotes

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"strings"
	"testing"
)

const altCreator = `{"data":{"username":"artist","isAdult":false,"allStreamsAdult":false,"stream":{"isAdult":false}}}`

func TestAltstreamDirectory(t *testing.T) {
	c := New()
	defer c.Close()
	calls := 0
	img := packImage(t)
	c.client.Transport = transport(func(req *http.Request) (*http.Response, error) {
		calls++
		if req.Method != "GET" || req.Header.Get("Authorization") != "" || req.Header.Get("Cookie") != "" || req.Body != nil {
			t.Fatal("not a public request")
		}
		switch req.URL.String() {
		case altOrigin + "/api/v1/channels/artist":
			return fixture(200, []byte(altCreator)), nil
		case altOrigin + "/api/v1/channels/artist/emotes":
			return fixture(200, []byte(`{"data":{"channel":"artist","emotes":[
			{"name":"Wave","url":"/api/media/stickers/artist_wave.png"},
			{"name":"Wave","url":"/api/media/stickers/duplicate.png"},
			{"name":"Hello","url":"https://altstream.online/stickers/hello.gif"},
			{"name":"Wrong","url":"//example.invalid/stickers/raw.png"},
			{"name":"Unsafe","url":"https://altstream.online.invalid/stickers/raw.png"},
			{"name":"Escape","url":"/stickers/%2e%2e/evil.png"},
			{"name":"Args","url":"/stickers/test.webp?token=ignore"},
			{"name":"Other","url":"/api/media/avatars/avatar.png"},
			{"name":"Not Valid","url":"/stickers/valid.png"}
			]}}`)), nil
		case altOrigin + "/api/media/stickers/artist_wave.png", altOrigin + "/stickers/hello.gif":
			return fixture(200, img), nil
		default:
			t.Error("untrusted path")
			return nil, errors.New("unexpected")
		}
	})
	for _, bad := range []string{"", "Artist?session=t", "https://example.invalid/Artist", "https://altstream.online/api", "https://u@altstream.online/Artist", "a/b", "https://altstream.online/Artist#private"} {
		if _, err := c.SyncChannel(t.Context(), "altstream", "altstream", bad, nil); err == nil {
			t.Fatal(bad)
		}
	}
	if _, err := c.SyncChannel(t.Context(), "altstream", "kick", "artist", nil); err == nil || calls != 0 {
		t.Fatal("cross-platform lookup")
	}
	p, err := c.SyncChannel(t.Context(), "altstream", "altstream", "https://altstream.online/Artist/", nil)
	if err != nil || calls != 4 || len(p.Items) != 2 || p.Items[0].Name != ":Wave:" || p.Items[1].Name != ":Hello:" {
		t.Fatal(calls, err, p)
	}
	raw, _ := json.Marshal(p)
	if strings.Contains(string(raw), "stickers") {
		t.Fatal("returned external URL")
	}
	for _, item := range p.Items {
		if !item.Channel || item.Platform != "altstream" || item.Provider != "altstream" || item.stickerPath != "" {
			t.Fatal(item)
		}
		if a, ok := c.Image(channelKey("altstream", "altstream"), item.ID); !ok || a.MIME != "image/png" {
			t.Fatal("missing local image")
		}
	}
	if _, err := c.SyncChannel(t.Context(), "altstream", "altstream", "artist", nil); !errors.Is(err, limited) || calls != 4 {
		t.Fatal("unthrottled sync")
	}
}

func TestAltstreamEmoteAccessAndCaps(t *testing.T) {
	for _, scenario := range []string{"user", "private", "missing age", "restricted", "repeated", "wrong response", "limit"} {
		t.Run(scenario, func(t *testing.T) {
			c := New()
			defer c.Close()
			got := 0
			img := packImage(t)
			c.client.Transport = transport(func(req *http.Request) (*http.Response, error) {
				switch req.URL.Path {
				case "/api/v1/channels/artist":
					p := altCreator
					switch scenario {
					case "user":
						p = strings.Replace(p, "artist", "someone", 1)
					case "private":
						p = strings.Replace(p, `"username"`, `"private":true,"username"`, 1)
					case "missing age":
						p = strings.ReplaceAll(p, `"isAdult":false`, `"isAdult":null`)
					case "restricted":
						p = strings.Replace(p, `"isAdult":false`, `"isAdult":true`, 1)
					case "repeated":
						p = strings.Replace(p, `"isAdult":false`, `"isAdult":true,"IsAdult":false`, 1)
					}
					return fixture(200, []byte(p)), nil
				case "/api/v1/channels/artist/emotes":
					if scenario == "wrong response" {
						return fixture(200, []byte(`{"data":{"channel":"other","emotes":[{"name":"test","url":"/stickers/wrong.png"}]}}`)), nil
					}
					var items []string
					for i := 0; i < 18; i++ {
						items = append(items, fmt.Sprintf(`{"name":"item%d","url":"/api/media/stickers/%d.png"}`, i, i))
					}
					return fixture(200, []byte(`{"data":{"channel":"artist","emotes":[`+strings.Join(items, ",")+`]}}`)), nil
				}
				got++
				return fixture(200, img), nil
			})
			result, err := c.SyncChannel(t.Context(), "altstream", "altstream", "artist", nil)
			if scenario == "limit" {
				if err != nil || got != 12 || len(result.Items) != 12 || result.Skipped != 6 {
					t.Fatal(err, got, result.Skipped)
				}
			} else if err == nil || got != 0 {
				t.Fatal("fetched a restricted image")
			}
		})
	}
}

func TestAltstreamPublicImages(t *testing.T) {
	ref := os.Getenv("MULTISTREAM_TEST_ALTSTREAM_EMOTES")
	if ref == "" {
		t.Skip("set MULTISTREAM_TEST_ALTSTREAM_EMOTES")
	}
	c := New()
	defer c.Close()
	p, err := c.SyncChannel(t.Context(), "altstream", "altstream", ref, nil)
	if err != nil {
		t.Fatal(err)
	}
	formats := map[string]int{}
	for _, item := range p.Items {
		a, ok := c.Image(channelKey("altstream", "altstream"), item.ID)
		if !ok {
			t.Fatal("missing local image")
		}
		formats[a.MIME]++
	}
	t.Logf("public channel images=%d skipped=%d formats=%v", len(p.Items), p.Skipped, formats)
}

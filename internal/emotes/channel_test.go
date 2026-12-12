package emotes

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"image"
	"image/png"
	"net/http"
	"strings"
	"testing"
	"time"
)

const (
	exampleSet   = "0123456789abcdef01234567"
	exampleUC    = "UCabcdefghij0123456789ab"
	exampleSeven = `{"id":"0123456789abcdef01234567","emotes":[{"name":"Cat","id":"img1","data":{"id":"img1","listed":true,"host":{"url":"https://example.org/ignore"}}},{"name":"Private","id":"img2","data":{"id":"img2","listed":false}},{"name":"Different","id":"img3","data":{"id":"img4","listed":true}}]}`
	exampleFFZ   = `{"room":{"id":"demo","youtube_id":"UCabcdefghij0123456789ab","set":8},"sets":{"7":{"emoticons":[{"id":7,"name":"Other","public":true,"status":1}]},"8":{"emoticons":[{"id":8,"name":"Cat","public":true,"status":1},{"id":9,"name":"Hidden","public":true,"status":1,"hidden":true},{"id":10,"name":"Pending","public":true,"status":0}]}}}`
)

func packImage(t *testing.T) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 2, 2))); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestChannelDirectoryScope(t *testing.T) {
	for _, tc := range []struct{ src, platform, ref, dir, body, image string }{
		{"7tv", "kick", "https://7tv.app/emote-sets/" + exampleSet, "https://7tv.io/v3/emote-sets/" + exampleSet, exampleSeven, "img1"},
		{"7tv", "youtube", exampleSet, "https://7tv.io/v3/emote-sets/" + exampleSet, exampleSeven, "img1"},
		{"ffz", "twitch", "https://www.frankerfacez.com/channel/Demo/", "https://api.frankerfacez.com/v1/room/demo", exampleFFZ, "8"},
		{"ffz", "youtube", exampleUC, "https://api.frankerfacez.com/v1/room/yt/" + exampleUC, exampleFFZ, "8"},
		{"bttv", "twitch", "98765", "https://api.betterttv.net/3/cached/users/twitch/98765",
			`{"providerId":"98765","channelEmotes":[{"id":"img","code":"Cat"}],"sharedEmotes":[{"id":"x","code":"restricted","restrictions":{}}]}`, "img"},
		{"bttv", "youtube", exampleUC, "https://api.betterttv.net/3/cached/users/youtube/" + exampleUC,
			`{"sharedEmotes":[{"id":"img","code":"Cat","codeOriginal":"Other","modifier":false}],"channelEmotes":[{"id":"x","code":"Mod","modifier":true}]}`, "img"},
		{"twitch", "twitch", "", "", "", "custom"},
	} {
		t.Run(tc.src+"-"+tc.platform, func(t *testing.T) {
			c := New()
			defer c.Close()
			var network, oauth int
			img := packImage(t)
			c.client.Transport = transport(func(req *http.Request) (*http.Response, error) {
				network++
				if req.Method != "GET" || req.Header.Get("Cookie") != "" || req.Header.Get("Authorization") != "" || req.Body != nil {
					t.Fatal("credentials sent to public service")
				}
				switch req.URL.String() {
				case tc.dir:
					return fixture(200, []byte(tc.body)), nil
				case imageURL(tc.src, tc.image):
					return fixture(200, img), nil
				default:
					t.Fatal("unexpected endpoint")
				}
				return nil, nil
			})
			lookup := func(context.Context) ([]Item, error) {
				oauth++
				return []Item{{ID: "custom", Name: "Cat", Platform: "other", Provider: "fake"}}, nil
			}
			p, err := c.SyncChannel(t.Context(), tc.src, tc.platform, tc.ref, lookup)
			if err != nil || len(p.Items) != 1 || network+oauth != 2 || (tc.src == "twitch") != (oauth == 1) {
				t.Fatal(p, err)
			}
			e := p.Items[0]
			if !e.Channel || e.Provider != tc.src || e.Platform != tc.platform || e.Name != "Cat" || e.ID != tc.image {
				t.Fatal(p)
			}
			if _, ok := c.Image(channelKey(tc.src, tc.platform), tc.image); !ok {
				t.Fatal("channel image missing")
			}
			if _, ok := c.Image(tc.src, tc.image); ok {
				t.Fatal("registered as global")
			}
			if b, _ := json.Marshal(p); tc.ref != "" && bytes.Contains(b, []byte(tc.ref)) {
				t.Fatal("channel reference leaked")
			}
			if tc.src == "twitch" {
				c.Expire(time.Now().Add(24 * time.Hour))
				if len(c.Items()) != 0 {
					t.Fatal("channel emote retained")
				}
			}
		})
	}
}

func TestChannelReferenceBeforeNetwork(t *testing.T) {
	c := New()
	defer c.Close()
	c.client.Transport = transport(func(*http.Request) (*http.Response, error) { t.Fatal("sent bad reference"); return nil, nil })
	for _, tc := range [][3]string{
		{"7tv", "twitch", "http://7tv.app/emote-sets/" + exampleSet},
		{"7tv", "twitch", "https://example.invalid@7tv.app/emote-sets/" + exampleSet},
		{"7tv", "twitch", "https://7tv.app:444/emote-sets/" + exampleSet},
		{"7tv", "twitch", "https://7tv.app/emote-sets/" + exampleSet + "?credentials=1"},
		{"7tv", "twitch", "https://7tv.app/emote-sets/" + exampleSet + "/more"},
		{"7tv", "twitch", exampleSet + "#private"},
		{"7tv", "twitch", "global"},
		{"7tv", "bilibili", exampleSet},
		{"twitch", "twitch", "other"}, {"twitch", "kick", ""},
		{"ffz", "kick", "demo"}, {"ffz", "twitch", "https://frankerfacez.com.invalid/channel/demo"},
		{"ffz", "twitch", "https://frankerfacez.com/channel/..%2Fdemo"},
		{"ffz", "youtube", "abc"}, {"bttv", "twitch", "-2"}, {"bttv", "twitch", "demo"},
		{"bttv", "youtube", "../" + exampleUC}, {"bttv", "kick", "22"}, {"other", "twitch", "11"},
	} {
		if _, err := c.SyncChannel(t.Context(), tc[0], tc[1], tc[2], nil); !errors.Is(err, invalidRef) {
			t.Fatalf("%s accepted", tc[0])
		}
	}
	if len(c.next) != 0 {
		t.Fatal("typo started cooldown")
	}
}

func TestChannelLimitsAndIsolation(t *testing.T) {
	c := New()
	defer c.Close()
	var requests int
	img := packImage(t)
	c.client.Transport = transport(func(req *http.Request) (*http.Response, error) {
		requests++
		switch req.URL.Path {
		case "/v3/emote-sets/global":
			return fixture(200, []byte(`{"emotes":[{"name":"Cat","id":"global","channel":true}]}`)), nil
		case "/v3/emote-sets/" + exampleSet:
			return fixture(200, []byte(exampleSeven)), nil
		case "/emote/global/1x.webp", "/emote/img1/1x.webp":
			return fixture(200, img), nil
		}
		res := fixture(429, nil)
		res.Header.Set("Retry-After", "7200")
		return res, nil
	})
	if _, err := c.SyncFor(t.Context(), "7tv", "kick", nil); err != nil {
		t.Fatal(err)
	}
	got, err := c.SyncChannel(t.Context(), "7tv", "kick", exampleSet, nil)
	if err != nil || len(got.Items) != 2 || !got.Items[0].Channel || got.Items[1].Channel {
		t.Fatal("set priority", err)
	}
	if _, err := c.SyncChannel(t.Context(), "7tv", "twitch", strings.Repeat("e", 24), nil); !errors.Is(err, limited) {
		t.Fatal(err)
	}
	for _, platform := range []string{"youtube", "kick"} {
		if _, err := c.SyncChannel(t.Context(), "7tv", platform, exampleSet, nil); !errors.Is(err, limited) {
			t.Fatal("provider limit ignored")
		}
	}
	if len(c.Items()) != 2 || requests != 5 || time.Until(c.next["server:7tv"]) < time.Hour {
		t.Fatal("lost cache or requested after denial")
	}
}

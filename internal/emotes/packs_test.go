package emotes

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/png"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/rooms"
)

type transport func(*http.Request) (*http.Response, error)

func (f transport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
func fixture(status int, data []byte) *http.Response {
	return &http.Response{StatusCode: status, Header: http.Header{}, Body: io.NopCloser(bytes.NewReader(data))}
}

func TestPacksUseFixedHostsOnlyOnExplicitSync(t *testing.T) {
	var asset bytes.Buffer
	if err := png.Encode(&asset, image.NewRGBA(image.Rect(0, 0, 2, 3))); err != nil {
		t.Fatal(err)
	}
	for _, tt := range []struct{ src, id, host, body string }{
		{"7tv", "abc", "7tv.io", `{"emotes":[{"id":"abc","name":"Ok","data":{"host":{"url":"https://untrusted.invalid"}}},{"id":"../unknown","name":"No"}]}`},
		{"bttv", "abc", "api.betterttv.net", `[{"id":"abc","code":"Ok"},{"id":"modifier","code":"mod","modifier":true}]`},
		{"ffz", "13", "api.frankerfacez.com", `{"default_sets":[7],"sets":{"7":{"emoticons":[{"id":13,"name":"Ok"}]},"6":{"emoticons":[{"id":14,"name":"OnlySubscribers"}]}}}`},
		{"twitch", "25", "", ""},
	} {
		t.Run(tt.src, func(t *testing.T) {
			c := New()
			calls := 0
			c.client.Transport = transport(func(r *http.Request) (*http.Response, error) {
				calls++
				if r.Header.Get("Authorization") != "" || r.Header.Get("Cookie") != "" || r.URL.Scheme != "https" {
					t.Fatal("unexpected credentials or scheme")
				}
				if tt.host != "" && r.URL.Host == tt.host {
					return fixture(200, []byte(tt.body)), nil
				}
				if r.URL.String() != imageURL(tt.src, tt.id) {
					t.Fatalf("unexpected URL %s", r.URL)
				}
				return fixture(200, asset.Bytes()), nil
			})
			if _, ok := c.Image(tt.src, "not-in-cache"); ok || len(c.Items()) != 0 || calls != 0 {
				t.Fatal("read should not fetch")
			}
			res, err := c.Sync(t.Context(), tt.src, func(context.Context) ([]Item, error) {
				if tt.src != "twitch" {
					t.Fatal("unexpected Helix lookup")
				}
				return []Item{{ID: "25", Name: "Ok"}}, nil
			})
			if err != nil || len(res.Items) != 1 || res.Items[0].Provider != tt.src || res.Items[0].Name != "Ok" {
				t.Fatal(res, err)
			}
			n := calls
			data, ok := c.Image(tt.src, tt.id)
			if !ok || data.MIME != "image/png" || !bytes.Equal(data.Data, asset.Bytes()) || calls != n {
				t.Fatal("incorrect cached asset")
			}
			if _, err := c.Sync(t.Context(), tt.src, nil); !errors.Is(err, limited) {
				t.Fatal("cooldown missing")
			}
			for _, platform := range []string{"kick", "youtube", "bilibili", "unlisted"} {
				want := tt.src == "7tv" && (platform == "youtube" || platform == "kick") || tt.src == "bttv" && platform == "youtube"
				got, err := c.SyncFor(t.Context(), tt.src, platform, nil)
				if (err == nil) != want || calls != n {
					t.Fatal("incorrect scope or duplicate fetch", tt.src, platform, err)
				}
				if want && (len(got.Items) < 2 || got.Items[len(got.Items)-1].Platform != platform) {
					t.Fatal("wrong association", got)
				}
			}
			if err := c.Clear(); err != nil || len(c.Items()) != 0 || calls != n {
				t.Fatal("clear failed")
			}
		})
	}
}
func TestManifestRateLimitAndRasterValidation(t *testing.T) {
	c := New()
	c.client.Transport = transport(func(r *http.Request) (*http.Response, error) {
		res := fixture(429, nil)
		res.Header.Set("Retry-After", "7200")
		return res, nil
	})
	if _, err := c.Sync(t.Context(), "7tv", nil); !errors.Is(err, limited) || time.Until(c.next["7tv"]) < time.Hour {
		t.Fatal("lost provider cooldown", err)
	}
	for _, data := range []string{`<svg></svg>`, `<html>`, "RIFF\x10\x00\x00\x00WEBPVP8X"} {
		if _, ok := raster([]byte(data)); ok {
			t.Fatalf("accepted invalid raster %q", data)
		}
	}
	c = New()
	requests := 0
	c.client.Transport = transport(func(r *http.Request) (*http.Response, error) {
		requests++
		res := fixture(302, nil)
		res.Header.Set("Location", "https://foreign.invalid")
		return res, nil
	})
	if _, err := c.Sync(t.Context(), "bttv", nil); err == nil || requests != 1 || strings.Contains(fmt.Sprint(err), "foreign.invalid") {
		t.Fatal("redirect followed or exposed")
	}
}

func TestTwitchPackExpiry(t *testing.T) {
	for _, read := range []string{"timer", "image", "snapshot"} {
		c := New()
		defer c.Close()
		var buf bytes.Buffer
		if err := png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 2, 2))); err != nil {
			t.Fatal(err)
		}
		c.client.Transport = transport(func(r *http.Request) (*http.Response, error) {
			if r.URL.String() != imageURL("twitch", "25") {
				t.Fatal("unexpected image")
			}
			return fixture(200, buf.Bytes()), nil
		})
		start := time.Now()
		if _, err := c.Sync(t.Context(), "twitch", func(context.Context) ([]Item, error) {
			return []Item{{ID: "25", Name: "Kappa"}}, nil
		}); err != nil {
			t.Fatal(err)
		}
		if _, err := c.Import("twitch", "[local]", buf.Bytes()); err != nil {
			t.Fatal(err)
		}
		items, rev := c.Snapshot()
		pack := c.packs["twitch"]
		if len(items) != 2 || rev != 2 || pack.expires.Before(start.Add(23*time.Hour)) || pack.expires.After(time.Now().Add(23*time.Hour)) {
			t.Fatal("cache lifetime")
		}
		if c.Expire(start.Add(22*time.Hour)) != rev {
			t.Fatal("early removal")
		}
		if read == "timer" {
			c.Expire(start.Add(24 * time.Hour))
		} else {
			pack.expires = start.Add(-time.Hour)
			c.packs["twitch"] = pack
			if read == "image" {
				if _, ok := c.Image("twitch", "25"); ok {
					t.Fatal("expired image")
				}
			}
		}
		items, updated := c.Snapshot()
		if len(items) != 1 || items[0].Provider != "twitch-local" || updated != rev+1 {
			t.Fatal("wrong cache cleared or version not advanced")
		}
		if _, ok := c.Image("twitch", "25"); ok {
			t.Fatal("CDN asset still readable")
		}
		if _, ok := c.Image("twitch-local", items[0].ID); !ok {
			t.Fatal("local asset missing")
		}
		if c.Clear() != nil || c.Expire(time.Now()) != updated+1 {
			t.Fatal("clear not visible")
		}
	}
}

func TestLocalImportsArePlatformScopedAndAtomicallyReplaced(t *testing.T) {
	var small, large bytes.Buffer
	_ = png.Encode(&small, image.NewRGBA(image.Rect(0, 0, 8, 8)))
	_ = png.Encode(&large, image.NewRGBA(image.Rect(0, 0, 512, 1)))
	c := New()
	extra := New()
	for _, site := range rooms.Sites {
		if _, err := extra.Import(site.ID, ":example:", small.Bytes()); err != nil {
			t.Fatal(site.ID, err)
		}
	}
	if len(extra.Items()) != len(rooms.Sites) {
		t.Fatal("missing local emotes for extended platforms")
	}
	for _, item := range extra.Items() {
		if _, ok := extra.Image(item.Provider, item.ID); !ok {
			t.Fatal(item.Provider)
		}
	}
	for _, p := range []string{"youtube", "bilibili", "twitch"} {
		if _, err := c.Import(p, ":example:", small.Bytes()); err != nil {
			t.Fatal(err)
		}
	}
	items := c.Items()
	if len(items) != 3 {
		t.Fatal(items)
	}
	for _, it := range items {
		if it.Name != ":example:" || !strings.HasSuffix(it.Provider, "-local") {
			t.Fatal(it)
		}
		if _, ok := c.Image(it.Provider, it.ID); !ok {
			t.Fatal("missing local image")
		}
	}
	if _, err := c.Import("youtube", ":example:", large.Bytes()); err == nil {
		t.Fatal("oversize accepted")
	}
	if n, err := c.Import("youtube", ":example:", small.Bytes()); err != nil || len(n) != 3 {
		t.Fatal(n, err)
	}
	if _, err := c.Import("youtube", "two words", small.Bytes()); err == nil {
		t.Fatal("invalid code accepted")
	}
	if _, err := c.Import("other", ":example:", small.Bytes()); err == nil {
		t.Fatal("unknown platform")
	}
}

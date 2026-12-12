package emotes

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"testing"
)

const owncastPublicConfig = `{"version":"0.3.0","chatDisabled":false,"chatRequireAuthentication":false,"nsfw":false}`

func TestOwncastEmojiDirectory(t *testing.T) {
	c := New()
	defer c.Close()
	img := packImage(t)
	var requests []string
	c.client.Transport = transport(func(req *http.Request) (*http.Response, error) {
		t.Error("used ambient client")
		return nil, errors.New("invalid request")
	})
	c.siteClient.Transport = transport(func(req *http.Request) (*http.Response, error) {
		if req.URL.Scheme != "https" || req.URL.Host != "stream.example.org" || req.URL.RawQuery != "" || req.Method != "GET" || req.Body != nil || req.Header.Get("Authorization") != "" || req.Header.Get("Cookie") != "" {
			t.Fatal("non-public request")
		}
		path := req.URL.Path
		requests = append(requests, path)
		switch path {
		case "/api/config":
			return fixture(200, []byte(owncastPublicConfig)), nil
		case "/api/emoji":
			return fixture(200, []byte(`[
   {"name":"wave","url":"/img/emoji/wave.png"},
   {"name":"cat","url":"/img/emoji/animals/cat.gif"},
   {"name":"wave","url":"/img/emoji/other/wave.png"},
   {"name":"escape","url":"/img/emoji/../escape.png"},
   {"name":"external","url":"https://other.invalid/img/emoji/external.png"},
   {"name":"bad","url":"/img/emoji/bad.png?q=1"},
   {"name":"wrong","url":"/img/emoji/wrong.svg"},
   {"name":"foo","url":"/img/emoji/bar.png"},
   {"name":"redirect","url":"/img/emoji/redirect.gif"}
  ]`)), nil
		case "/img/emoji/redirect.gif":
			res := fixture(302, nil)
			res.Header = make(http.Header)
			res.Header.Set("Location", "https://other.invalid/alternate.gif")
			return res, nil
		case "/img/emoji/wave.png", "/img/emoji/animals/cat.gif":
			return fixture(200, img), nil
		}
		t.Error("untrusted path", path)
		return nil, errors.New("invalid path")
	})
	for _, invalid := range []string{"", "127.0.0.1", "stream.example.org:443", "https://stream.example.org", "stream.example.org/path", "user@stream.example.org", "stream.example.org?token=private"} {
		if _, err := c.SyncChannel(t.Context(), "owncast", "owncast", invalid, nil); err == nil {
			t.Fatal(invalid)
		}
	}
	if _, err := c.SyncChannel(t.Context(), "owncast", "youtube", "stream.example.org", nil); err == nil || len(requests) != 0 {
		t.Fatal("wrong destination")
	}
	if _, err := c.SyncFor(t.Context(), "owncast", "owncast", nil); err == nil {
		t.Fatal("unexpected global pack")
	}
	res, err := c.SyncChannel(t.Context(), "owncast", "owncast", "stream.example.org", nil)
	if err != nil || len(requests) != 5 || len(res.Items) != 2 || res.Skipped != 1 || res.Items[0].Name != ":wave:" || res.Items[1].Name != ":cat:" {
		t.Fatal(err, res, requests)
	}
	raw, _ := json.Marshal(res)
	if strings.Contains(string(raw), "example.org") || strings.Contains(string(raw), "/img/") {
		t.Fatal("leaked URL")
	}
	for _, v := range res.Items {
		if _, ok := c.Image("owncast-channel-owncast", v.ID); !ok || !v.Channel || v.Platform != "owncast" || v.Provider != "owncast" || v.stickerPath != "" {
			t.Fatal("wrong cache scope")
		}
	}
	if _, err := c.SyncChannel(t.Context(), "owncast", "owncast", "stream.example.org", nil); !errors.Is(err, limited) {
		t.Fatal("refresh not limited")
	}
}

func TestOwncastEmojiLimits(t *testing.T) {
	for _, tc := range []string{"gate", "ambiguous", "size"} {
		t.Run(tc, func(t *testing.T) {
			c := New()
			defer c.Close()
			img := packImage(t)
			var calls int
			c.siteClient.Transport = transport(func(req *http.Request) (*http.Response, error) {
				calls++
				switch req.URL.Path {
				case "/api/config":
					cfg := owncastPublicConfig
					if tc == "gate" {
						cfg = strings.Replace(cfg, `"nsfw":false`, `"nsfw":true`, 1)
					}
					return fixture(200, []byte(cfg)), nil
				case "/api/emoji":
					if tc == "ambiguous" {
						return fixture(200, []byte(`[{"name":"x","URL":"/unsafe","url":"/img/emoji/x.png"}]`)), nil
					}
					var items []string
					for i := range 40 {
						items = append(items, fmt.Sprintf(`{"name":"e%d","url":"/img/emoji/e%d.png"}`, i, i))
					}
					return fixture(200, []byte("["+strings.Join(items, ",")+"]")), nil
				default:
					return fixture(200, img), nil
				}
			})
			res, err := c.SyncChannel(t.Context(), "owncast", "owncast", "stream.example.org", nil)
			if tc == "size" {
				if err != nil || calls != 34 || len(res.Items) != 32 || res.Skipped != 8 {
					t.Fatal(calls, err)
				}
			} else if err == nil || calls != map[string]int{"gate": 1, "ambiguous": 2}[tc] {
				t.Fatal("unexpected request", calls, err)
			}
		})
	}
}

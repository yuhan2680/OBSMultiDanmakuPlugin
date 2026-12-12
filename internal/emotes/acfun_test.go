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
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/platform/acicon"
)

func TestAcFunImages(t *testing.T) {
	c := New()
	defer c.Close()
	body := packImage(t)
	requests := 0
	c.client.Transport = transport(func(r *http.Request) (*http.Response, error) {
		if r.Method != "GET" || r.URL.String() != fmt.Sprintf("%s1626772351191third_party_s%d.png", acicon.Origin, requests) || len(r.Header) != 0 || r.Body != nil {
			t.Fatal("unexpected image request")
		}
		requests++
		return fixture(200, body), nil
	})
	for _, file := range []string{"", "../file", "x", "1626772351191third_party_s1.png?q", "1626772351191third_party_s1.html", "https://third-party.invalid/1626772351191third_party_s1.png"} {
		if _, err := c.SyncAcFun(t.Context(), "123", []chat.NativeIcon{{ID: "i", File: file, Code: "[图]"}}); !errors.Is(err, ErrAcFunIcons) {
			t.Fatal("accepted filename", err)
		}
	}
	var icons []chat.NativeIcon
	for i := range 36 {
		icons = append(icons, chat.NativeIcon{ID: fmt.Sprint(i), File: fmt.Sprintf("1626772351191third_party_s%d.png", i), Code: "[图]"})
	}
	if _, err := c.SyncAcFun(t.Context(), "issuer", icons); !errors.Is(err, ErrAcFunIcons) || requests != 0 {
		t.Fatal("invalid room requested pictures")
	}
	p, err := c.SyncAcFun(t.Context(), "123", icons)
	if err != nil || requests != 24 || len(p.Items) != 24 || p.Skipped != 0 {
		t.Fatal(err, requests, len(p.Items))
	}
	for _, v := range p.Items {
		if !v.Channel || v.Platform != "acfun" || v.Provider != "acfun" || v.RoomID != "123" || v.stickerPath != "" {
			t.Fatal("wrong scope or leaked filename")
		}
		if _, ok := c.Image("acfun-channel-acfun", v.ID); !ok {
			t.Fatal("no local image")
		}
	}
	if raw, _ := json.Marshal(p); strings.Contains(string(raw), "third_party") {
		t.Fatal("filename in browser list")
	}
	if _, err := c.SyncAcFun(t.Context(), "123", icons); !errors.Is(err, limited) {
		t.Fatal("not rate limited")
	}
	c.Expire(time.Now().Add(time.Hour))
	if len(c.Items()) != 0 {
		t.Fatal("images survived expiry")
	}
}

// Two public catalogue entries from the AC娘 and 严选AC娘 collections.
// This optional check sends no room identifier or account information.
func TestAcFunImagesPublicExamples(t *testing.T) {
	if os.Getenv("MULTISTREAM_TEST_ACFUN_ICONS") != "1" {
		t.Skip("optional public image samples")
	}
	c := New()
	defer c.Close()
	p, err := c.SyncAcFun(t.Context(), "1", []chat.NativeIcon{
		{ID: "1", File: "1587040894618third_party_s35465986.png", Code: "blink"},
		{ID: "2", File: "1595489003553third_party_s94701384.gif", Code: "暗中观察"},
	})
	if err != nil || len(p.Items) != 2 {
		t.Fatal("expected both samples", err, len(p.Items))
	}
	for _, v := range p.Items {
		img, ok := c.Image("acfun-channel-acfun", v.ID)
		if !ok {
			t.Fatal("image missing")
		}
		t.Logf("verified sample %s, %s, %d bytes", v.ID, img.MIME, len(img.Data))
	}
}

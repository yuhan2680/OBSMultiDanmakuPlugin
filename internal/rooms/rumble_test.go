package rooms

import (
	"context"
	"errors"
	"io"
	"net/http"
	"os"
	"strings"
	"testing"
)

// Public metadata only. Never use an API grant or open a chat in this test.
func TestRumblePublicPreview(t *testing.T) {
	if os.Getenv("MULTISTREAM_TEST_RUMBLE_PREVIEW") != "1" {
		t.Skip("enable the two public Rumble tutorial previews explicitly")
	}
	for path, id := range map[string]string{
		"v12rt2h-how-to-livestream-on-rumble.html":              "60729383",
		"v4z7hlw-how-to-use-rumble-studio-with-obs-studio.html": "297068996",
	} {
		room, err := Resolve(t.Context(), "https://rumble.com/"+path)
		if err != nil || room.Platform != "rumble" || room.Room != id {
			t.Fatal("public preview did not match the tutorial's chat ID", err)
		}
	}
}

func TestRumblePublicURLs(t *testing.T) {
	client := &http.Client{Transport: transport(func(*http.Request) (*http.Response, error) {
		t.Fatal("unexpected network request")
		return nil, nil
	})}
	for link, want := range map[string]string{
		"rumble.com/chat/popup/60729383":                       "60729383",
		"https://www.rumble.com/chat/popup/60729383/?test=abc": "60729383",
		"rumble.com/embed/v105n3b/":                            "60729383",
		"rumble.com/embed/v4wv7wk/":                            "297068996",
		"rumble.com/embed/v10/":                                "36",
		"rumble.com/embed/vv/":                                 "31",
	} {
		got, err := resolve(t.Context(), link, client)
		if err != nil || got != (Room{"rumble", want, "https://rumble.com/chat/popup/" + want}) {
			t.Fatal(link, got, err)
		}
	}
	for _, link := range []string{
		"-livestream-api/get-data?key=private", "account/livestream-api", "v2-slug.html?k%65y=private", "v2-slug.html#key=private",
		"embed/v105n3b/?KeY=123", "embed/10", "embed/v0", "embed/v-1", "embed/vu_1", "embed/vzzzzzzzzzzzzzz",
		"chat/popup/9007199254740992", "chat/popup/0", "chat/popup/022", "chat/popup/v105n3b", "v1-slug%2Fhidden.html", "v1-slug.html/other",
	} {
		if _, err := resolve(t.Context(), "https://rumble.com/"+link, client); err == nil {
			t.Fatal("invalid public URL allowed")
		}
	}
}

func TestRumbleWatchUsesOnlyPublicPath(t *testing.T) {
	const watch = "https://rumble.com/v12rt2h-how-to-livestream-on-rumble.html"
	const good = `{"type":"video","provider_url":"https://rumble.com/","html":"<iframe src=\"https://rumble.com/embed/v105n3b/\" width=\"1920\"></iframe>"}`
	status, body, calls := 200, good, 0
	client := &http.Client{Transport: transport(func(r *http.Request) (*http.Response, error) {
		calls++
		if r.Method != "GET" || r.URL.Scheme != "https" || r.URL.Host != "rumble.com" || r.URL.Path != "/api/Media/oembed.json" || len(r.URL.Query()) != 1 || r.URL.Query().Get("url") != watch || strings.Contains(r.URL.String(), "track") || r.Header.Get("Referer") != "" {
			t.Fatal("unexpected request")
		}
		if status == 0 {
			return nil, errors.New("track")
		}
		return &http.Response{StatusCode: status, Header: http.Header{"Location": {"https://example.invalid/"}}, Body: io.NopCloser(strings.NewReader(body))}, nil
	})}
	resolveWatch := func() (Room, error) {
		return resolve(context.Background(), "分享 "+watch+"?tracking=track#track", client)
	}
	got, err := resolveWatch()
	if err != nil || got.Room != "60729383" || got.Platform != "rumble" || calls != 1 {
		t.Fatal(got, err, calls)
	}
	for _, tc := range []struct {
		status int
		data   string
	}{
		{200, strings.Replace(good, "video", "link", 1)},
		{200, strings.Replace(good, "rumble.com/embed", "rumble.com.invalid/embed", 1)},
		{200, strings.Replace(good, "v105n3b/", "v105n3b/other", 1)},
		{200, strings.Replace(good, "<iframe", "<script></script><iframe", 1)},
		{200, strings.Replace(good, "{", `{"HTML":"",`, 1)},
		{200, good + strings.Repeat(" ", 64<<10)},
		{302, good}, {403, good}, {0, ""},
	} {
		status, body = tc.status, tc.data
		n := calls
		if _, err := resolveWatch(); err == nil || strings.Contains(err.Error(), "track") || calls != n+1 {
			t.Fatal("invalid response accepted or URL leaked", err)
		}
	}
}

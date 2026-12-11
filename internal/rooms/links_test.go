package rooms

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
)

func TestSharingLinks(t *testing.T) {
	cases := []struct{ input, platform, room, canonical string }{
		{"https://www.youtube.com/watch?v=AbC_dEF-123&si=tracking", "youtube", "AbC_dEF-123", "https://www.youtube.com/watch?v=AbC_dEF-123"},
		{"https://youtu.be/AbC_dEF-123?t=5", "youtube", "AbC_dEF-123", "https://www.youtube.com/watch?v=AbC_dEF-123"},
		{"m.youtube.com/live/AbC_dEF-123?feature=share", "youtube", "AbC_dEF-123", "https://www.youtube.com/watch?v=AbC_dEF-123"},
		{"https://www.youtube.com/embed/AbC_dEF-123", "youtube", "AbC_dEF-123", "https://www.youtube.com/watch?v=AbC_dEF-123"},
		{"https://www.twitch.tv/Mixed_Name/", "twitch", "mixed_name", "https://www.twitch.tv/mixed_name"},
		{"https://www.twitch.tv/popout/mixed_name/chat?popout=", "twitch", "mixed_name", "https://www.twitch.tv/mixed_name"},
		{"https://live.bilibili.com/000123?broadcast_type=0", "bilibili", "123", "https://live.bilibili.com/123"},
		{"正在直播 https://live.bilibili.com/blanc/123?share_source=copy_link （来看）", "bilibili", "123", "https://live.bilibili.com/123"},
		{"分享【https://live.bilibili.com/h5/index.html?room_id=123】", "bilibili", "123", "https://live.bilibili.com/123"},
		{"https://LIVE.BILIBILI.COM:443/123", "bilibili", "123", "https://live.bilibili.com/123"},
	}
	for _, tc := range cases {
		t.Run(tc.input, func(t *testing.T) {
			r, err := Resolve(context.Background(), tc.input)
			if err != nil || r.Platform != tc.platform || r.Room != tc.room || r.URL != tc.canonical {
				t.Fatalf("got %+v, %v", r, err)
			}
		})
	}
}

func TestRejectNonRooms(t *testing.T) {
	for _, input := range []string{
		"", "123", "twitch.tv", "https://twitch.tv/directory", "https://twitch.tv/videos/123", "https://clips.twitch.tv/abc",
		"https://youtube.com/@example/videos", "https://youtube.com/watch?v=short", "https://youtu.be/AbC_dEF-123/evil",
		"https://live.bilibili.com/0", "https://live.bilibili.com/-1", "https://live.bilibili.com/9223372036854775808",
		"https://live.bilibili.com/123/456", "https://live.bilibili.com.evil.invalid/123", "https://user@live.bilibili.com/123",
		"https://live.bilibili.com:8080/123", "https://127.0.0.1/123", "javascript:alert(1)", "file:///etc/passwd", "https://live.bilibili.com/123%2f456",
	} {
		t.Run(input, func(t *testing.T) {
			if _, err := Resolve(context.Background(), input); err == nil {
				t.Fatal("accepted non-room link")
			}
		})
	}
}

type transport func(*http.Request) (*http.Response, error)

func (f transport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestShortLinksOnlyContactKnownHost(t *testing.T) {
	for _, destination := range []string{"https://live.bilibili.com/123?tracking=discard", "http://127.0.0.1:1234/secret", "https://evil.invalid/123", "https://live.bilibili.com:8080/123", "https://b23.tv/abc"} {
		t.Run(destination, func(t *testing.T) {
			calls := 0
			client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }, Transport: transport(func(r *http.Request) (*http.Response, error) {
				calls++
				if r.URL.String() != "https://b23.tv/abc" {
					t.Fatalf("unexpected outbound request: %s", r.URL)
				}
				return &http.Response{StatusCode: 302, Header: http.Header{"Location": []string{destination}}, Body: io.NopCloser(strings.NewReader("")), Request: r}, nil
			})}
			r, err := resolve(context.Background(), "分享 https://b23.tv/abc?secret=never_forwarded", client)
			if destination == "https://live.bilibili.com/123?tracking=discard" {
				if err != nil || r.Room != "123" || calls != 1 {
					t.Fatalf("%+v %v %d", r, err, calls)
				}
			} else if err == nil || calls > 3 {
				t.Fatalf("bad redirect accepted: %+v %v %d", r, err, calls)
			}
		})
	}
}

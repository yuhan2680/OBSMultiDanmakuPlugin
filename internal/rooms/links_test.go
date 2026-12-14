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
		{"Pop-out chat\r\nhttps://www.youtube.com/live_chat?is_popout=1&v=AbC_dEF-123\r\nSee you there", "youtube", "AbC_dEF-123", "https://www.youtube.com/watch?v=AbC_dEF-123"},
		{"直播间分享\r\nhttps://www.douyu.com/room/share/123?from=share\r\n进入直播间", "douyu", "123", "https://www.douyu.com/123"},
		{"www.douyu.com/topic/live_2026?rid=123", "douyu", "123", "https://www.douyu.com/123"},
		{"m.douyu.com/123?rid=123", "douyu", "123", "https://www.douyu.com/123"},
		{"看这里“https://live.acfun.cn/live/123”　开始了", "acfun", "123", "https://live.acfun.cn/live/123"},
		{"配信中「https://www.showroom-live.com/r/my_channel」へ", "showroom", "my_channel", "https://www.showroom-live.com/r/my_channel"},
		{"https://kick.com/Fixture_Room\u00a0is live", "kick", "fixture_room", "https://kick.com/fixture_room"},
		{"https://kick.com/alpha?from=www.example.com", "kick", "alpha", "https://kick.com/alpha"},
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
		"https://live.bilibili.com/h5/index?room_id=123&room_id=456", "https://live.bilibili.com/123?room_id=456",
		"https://youtube.com/watch?v=AbC_dEF-123&%76=bad", "https://youtube.com/live_chat?v=AbC_dEF-123&v=a",
		"https://youtu.be/AbC_dEF-123?v=AbC_dEF-234", "https://youtube.com/live/AbC_dEF-123?v=AbC_dEF-234",
		"https://www.showroom-live.com/room/profile?room_id=123&room_id=123", "https://www.showroom-live.com/room?room_id=%2B123",
		"https://www.douyu.com/topic/live?rid=1&rid=2", "https://www.douyu.com/topic/live?rid=1&%72id=%xx", "www.douyu.com/room/share/42?rid=11",
		"https://www.douyu.com/topic/../?rid=1", "https://www.douyu.com/?rid=1", "https://www.douyu.com/room/share/0",
		"https://twitch.tv/abc\r\nhttps://www.douyu.com/123", "share\rhttps://www.douyu.com/123",
		"https://kick.com/alpha?ref=abc，https://live.acfun.cn/live/123",
		"https://kick.com/alpha?ref=abcHTTPS://live.acfun.cn/live/123",
		"https://live.acfun.cn/live/123?next=http://kick.com/other",
		"【https://www.douyu.com/123?from=web】【https://kick.com/second】",
		"kick.com/alpha https://live.acfun.cn/live/123",
		"https://live.acfun.cn/live/123 kick.com/alpha",
		"kick.com/alpha?ref=abc，live.acfun.cn/live/123",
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

func TestAmbiguousShareDoesNotExpand(t *testing.T) {
	client := &http.Client{Transport: transport(func(r *http.Request) (*http.Response, error) {
		t.Fatal("multiple URLs should be rejected before contacting a platform")
		return nil, nil
	})}
	for _, input := range []string{
		"https://b23.tv/abc?src=live，https://kick.com/alpha",
		"配信「https://b23.tv/abc」「kick.com/alpha」",
		"www.douyu.com/123　https://b23.tv/abc",
	} {
		if _, err := resolve(t.Context(), input, client); err == nil {
			t.Fatal("accepted ambiguous share")
		}
	}
}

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

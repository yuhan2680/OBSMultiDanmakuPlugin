package rooms

import (
	"strings"
	"testing"
)

func TestCatalogRoundTrip(t *testing.T) {
	seen := map[string]bool{}
	for _, s := range Sites {
		if seen[s.ID] {
			t.Fatal(s.ID)
		}
		seen[s.ID] = true
		canonical, err := Extra(s.ID, s.Example)
		if err != nil {
			t.Fatal(s.Name, err)
		}
		r, err := Resolve(t.Context(), canonical.URL)
		if err != nil || r != canonical {
			t.Fatal(s.ID, r, err)
		}
	}
	cases := map[string][2]string{
		"live.vkvideo.ru/Test_TV-12/?ref=list":                                    {"vklive", "test_tv-12"},
		"live.vkplay.ru/Streamer":                                                 {"vklive", "streamer"},
		"https://vkplay.live/Streamer":                                            {"vklive", "streamer"},
		"https://altstream.online/Artist_2/chat?ref=room":                         {"altstream", "artist_2"},
		"altstream.online/Artist_2":                                               {"altstream", "artist_2"},
		"https://picarto.tv/Artist_One?ref=room":                                  {"picarto", "Artist_One"},
		"www.picarto.tv/chatpopout/Artist_One/":                                   {"picarto", "Artist_One"},
		"https://play.sooplive.com/Example/123?from=live":                         {"soop", "example/123"},
		"play.sooplive.co.kr/abc1":                                                {"soop", "abc1"},
		"https://play.afreecatv.com/user_3/":                                      {"soop", "user_3"},
		"https://ci.me/@example_2/live?ref=list":                                  {"cime", "example_2"},
		"ci.me/@lyn":                                                              {"cime", "lyn"},
		"https://17.live/ja/live/27080104":                                        {"live17", "27080104"},
		"https://17.live/zh-Hant/live/2941?ref=foo":                               {"live17", "2941"},
		"https://chzzk.naver.com/live/abcDEF1234567890abcDEF1234567890?from=home": {"chzzk", "abcdef1234567890abcdef1234567890"},
		"https://m.chzzk.naver.com/live/0123456789abcdef0123456789abcdef/":        {"chzzk", "0123456789abcdef0123456789abcdef"},
		"https://www.youtube.com/@Example/live?ref=1":                             {"youtube", "@Example"},
		"https://www.youtube.com/@日本語":                                            {"youtube", "@日本語"},
		"https://www.youtube.com/channel/UCabcdefghijklmnopqrstuv":                {"youtube", "channel/UCabcdefghijklmnopqrstuv"},
		"https://nico.ms/lv1234":                                                  {"niconico", "lv1234"},
		"https://sp.live.nicovideo.jp/watch/lv1234?x=1":                           {"niconico", "lv1234"},
		"https://www.showroom-live.com/room/profile?room_id=123":                  {"showroom", "id_123"},
		"https://www.showroom-live.com/r/Room_1":                                  {"showroom", "Room_1"},
		"https://kick.com/popout/FiXture/chat":                                    {"kick", "fixture"},
		"https://m.douyu.com/123":                                                 {"douyu", "123"},
		"https://www.douyu.com/topic?rid=123":                                     {"douyu", "123"},
		"https://www.showlive.tw/2024/viewfile.php?id=456&webhost=showlive":       {"showlive", "456"},
	}
	for input, want := range cases {
		r, err := Resolve(t.Context(), input)
		if err != nil || r.Platform != want[0] || r.Room != want[1] || strings.Contains(r.URL, "ref=") {
			t.Fatal(input, r, err)
		}
		back, err := Resolve(t.Context(), r.URL)
		if err != nil || r != back {
			t.Fatal(r, back, err)
		}
	}
	for _, bad := range []string{"ci.me/@channel/private", "ci.me/lyn", "ci.me.invalid/@lyn/live", "ci.me/@../live", "17.live/ja/live/0", "17.live/en/profile/123", "17.live/ja/live/123/videos", "17.live.invalid/zh-Hant/live/123", "youtube.com/c/..", "www.showroom-live.com/r/../../", "kick.com/clips", "kick.com/abc/videos", "kick.com.evil.test/name", "nico.ms/sm123", "live.acfun.cn/live/0", "douyu.com/abc", "showlive.tw/2024/viewfile.php?id=foo", "showlive.tw/2024/viewfile.php?id=2&webhost=other", "www.tiktok.com/@user/private", "live.douyin.com/room", "www.huya.com/abc%2Fdef"} {
		if _, err := Resolve(t.Context(), bad); err == nil {
			t.Fatal("accepted", bad)
		}
	}
}

func TestVKVideoRoomBoundaries(t *testing.T) {
	for _, bad := range []string{"live.vkvideo.ru/Stream", "live.vkvideo.ru/chan/stream/sl_1", "live.vkvideo.ru/chan?access_t%6fken=no", "live.vkvideo.ru/chan#private", "live.vkvideo.ru.invalid/chan", "vk.com/chan", "live.vkplay.ru/login", "vkplay.live/studio"} {
		if _, err := Resolve(t.Context(), bad); err == nil {
			t.Fatal("accepted", bad)
		}
	}
}

func TestAltstreamRoomBoundaries(t *testing.T) {
	for _, addr := range []string{"altstream.online.evil/a", "altstream.online/api/chat", "altstream.online/Artist/videos", "altstream.online/TERMS", "altstream.online/documentation", "altstream.online/a/chat/x", "https://x@altstream.online/a", "altstream.online/a%2Fb"} {
		if _, err := Resolve(t.Context(), addr); err == nil {
			t.Fatal(addr)
		}
	}
	site, ok := Lookup("altstream")
	if !ok || site.DefaultMode() != "official" || site.AccountKind() != "" || !site.Supports("poll") || !site.Supports("official") || site.Supports("web") {
		t.Fatal("wrong public protocols")
	}
}

func TestPicartoRoomBoundaries(t *testing.T) {
	for _, s := range []string{"picarto.tv.evil/Artist", "picarto.tv/chatpopout", "picarto.tv/Artist/videos", "picarto.tv/LOGIN", "picarto.tv/chatpopout/Settings", "picarto.tv/Art%2Fist", "https://x@picarto.tv/Artist", "picarto.tv/Artiſt"} {
		if _, err := Resolve(t.Context(), s); err == nil {
			t.Fatal(s)
		}
	}
	site, ok := Lookup("picarto")
	if !ok || site.DefaultMode() != "official" || site.AccountKind() != "token" || !site.Supports("browser") || !site.Supports("local") || !site.Supports("web") || !site.WebApproval() {
		t.Fatal("incorrect channel options")
	}
}

func TestSoopInvalidRooms(t *testing.T) {
	for _, s := range []string{"play.sooplive.com.evil/abc", "play.sooplive.com/abc/0", "play.sooplive.com/abc/123/extra", "play.sooplive.com/abc/clip", "play.sooplive.com/ab%2F12", "play.sooplive.com/abc./123"} {
		if _, err := Resolve(t.Context(), s); err == nil {
			t.Fatal(s)
		}
	}
}

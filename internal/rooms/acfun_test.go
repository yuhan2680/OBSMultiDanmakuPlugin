package rooms

import "testing"

func TestAcFunWidget(t *testing.T) {
	const base = "https://live.acfun.cn/room/7890"
	const normalized = base + "?showAuthorclubOnly=true&showAvatar=false&theme=default"
	for input, want := range map[string]string{
		base + "/": base,
		base + "?theme=default&showAvatar=false&showAuthorclubOnly=true&tracking=discard#note": normalized,
		"主播工具 " + normalized + "。":                                                             normalized,
		"live.acfun.cn/room/7890?uid=7890&showAuthorclubOnly=false":                            base + "?showAuthorclubOnly=false",
	} {
		room, err := Resolve(t.Context(), input)
		if err != nil || !room.AcFunWidget() || room.Room != "7890" || room.URL != want {
			t.Fatal(room, err)
		}
		if again, err := Resolve(t.Context(), room.URL); err != nil || room != again {
			t.Fatal("not canonical", room, again)
		}
	}
	for _, bad := range []string{
		"m.live.acfun.cn/room/7890", "live.acfun.cn/room/0", "live.acfun.cn/room/abc", "live.acfun.cn/room/123/more",
		"live.acfun.cn.invalid/room/7890", base + "?uid=1", base + "?userId=2", base + "?roomID=7890&roomID=7890",
		base + "?showAuthorclubOnly=0", base + "?showAuthorClubOnly=true", base + "?showAuthorclubOnly=true&showAuthorclubOnly=false", base + "?showAvatar=",
		base + "?theme=abc&theme=def", base + "?theme=https://other.invalid",
	} {
		if _, err := Resolve(t.Context(), bad); err == nil {
			t.Error("unexpected widget", bad)
		}
	}
	if room, err := Resolve(t.Context(), "https://live.acfun.cn/live/7890?theme=default"); err != nil || room.AcFunWidget() || room.URL != "https://live.acfun.cn/live/7890" {
		t.Fatal(room, err)
	}
}

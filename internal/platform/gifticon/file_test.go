package gifticon

import "testing"

func TestBilibili(t *testing.T) {
	const hash = "824714c830966d7bec381e35ef808b1f478e21ee.png"
	for _, path := range []string{"live/" + hash, "open-live/" + hash} {
		for _, origin := range []string{"https://s1.hdslb.com/bfs/", "http://i1.hdslb.com/bfs/", "https://i0.hdslb.com/bfs/"} {
			if file := Bilibili(origin + path); file != path || URL("bilibili", file) != bili+path || URL("acfun", file) != "" {
				t.Fatal(origin, file)
			}
		}
		for _, raw := range []string{path, bili + path + "?token", bili + path + "#x", bili + path + "@2", bili + path + ".svg", bili + path + "\n", bili + "live/../" + path, bili + "face/" + hash, "https://i1.hdslb.com.example.org/bfs/" + path, "https://user@i2.hdslb.com/bfs/" + path} {
			if Bilibili(raw) != "" || raw != path && URL("bilibili", raw) != "" {
				t.Fatal(raw)
			}
		}
	}
}

func TestGiftFiles(t *testing.T) {
	const legacy = "/1805/c592faf2794ccb353ca45b5c6d9bf172.gif"
	if DouyuProp(douyu+legacy) != legacy || DouyuProp("https://other.example"+legacy) != "" || DouyuProp(douyu+legacy+"?id=42") != "" || DouyuProp(douyu+"/../"+legacy) != "" || URL("douyu", legacy) != douyu+legacy {
		t.Fatal("unexpected prop path")
	}
	for _, f := range []string{"giftCenter-20200316110407BdolKFLb.png", "giftCenter-20261029111352diGCwBxv.gif"} {
		if AcFun(acfun+f) != f || URL("acfun", f) != acfun+f || URL("douyu", f) != "" {
			t.Fatal(f)
		}
		for _, bad := range []string{f, "https://example.org/" + f, acfun + "../" + f, acfun + f + "?x", acfun + f + "#extra", acfun + f + "/", acfun + f + "\r\n"} {
			if AcFun(bad) != "" || URL("acfun", bad) != "" && bad != f {
				t.Fatal(bad)
			}
		}
	}
	const dy = "/2018/11/29/42669592fba5a9c067614dee8feea7de.gif"
	if Douyu(douyu, dy) != dy || URL("douyu", dy) != douyu+dy || URL("acfun", dy) != "" ||
		Douyu("https://gfs-op.douyucdn.cn/dygift/", dy) != "" || Douyu("https://example.invalid", dy) != "" {
		t.Fatal("origin mismatch")
	}
	for _, bad := range []string{dy + "/x", dy + "?a", dy + "#a", douyu + dy, "/../" + dy, dy + ".svg", "/2024/12/09/x.png", dy + "\n"} {
		if Douyu(douyu, bad) != "" || URL("douyu", bad) != "" {
			t.Fatal(bad)
		}
	}
	for _, label := range []string{"", "送出 ", "送出  Gift", "送出 Gift ", "Gift", "送出 \tGift", "送出 https://example.org"} {
		if ValidCaption(label) {
			t.Fatal(label)
		}
	}
	if !ValidCaption("送出 礼物 A") {
		t.Fatal("lost spaces")
	}
}

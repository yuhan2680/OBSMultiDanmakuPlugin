package media

import "testing"

func TestVKIngestHasTrustedBaseAndSeparateKey(t *testing.T) {
	const server = "rtmps://ingest.live.vkvideo.ru/live"
	for _, base := range []string{server, "rtmp://ingest.live.vkplay.ru:1935/ingest", "rtmps://edge.okcdn.ru:443/live"} {
		if err := ValidateTarget("vklive", base, "test-only"); err != nil {
			t.Fatal(base, err)
		}
	}
	for _, base := range []string{server + "?foo=x", server + "#token", "rtmps://evil-live.vkvideo.ru/x", "rtmp://live.vkvideo.ru.invalid/x", "rtmp://127.0.0.1/x", "rtmps://ingest.live.vkvideo.ru:123/x", "rtmps://user:pass@live.vkplay.ru/live"} {
		if err := ValidateTarget("vklive", base, "test-only"); err == nil {
			t.Fatal(base)
		}
	}
	for _, key := range []string{"", "/nested", "x?bad", "x#bad", "x y", "bad\nline"} {
		if err := ValidateTarget("vklive", server, key); err == nil {
			t.Fatal("accepted invalid key")
		}
	}
}

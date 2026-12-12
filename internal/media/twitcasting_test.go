package media

import (
	"fmt"
	"testing"
)

func TestTwitCastingKeepsServerSignatureSeparateFromPublishName(t *testing.T) {
	const signed = "user=c%3Achan&key=sample%2Fopaque%2Bvalue%3D&client_type=public_api&is_publisher_tool=1"
	const base = "rtmp://rtmp02.twitcasting.tv/publish_tool/c:chan?" + signed
	u, err := targetURL("twitcasting", base, "c:chan")
	if err != nil || u.RawQuery != signed || u.Path != "/publish_tool/c:chan" || u.Fragment != "c:chan" {
		t.Fatal("changed signed URL")
	}
	for _, host := range []string{"twitcasting.tv.invalid", "twitcasting.tv@localhost", "not-twitcasting.tv", "127.0.0.1", "example.test"} {
		if err := ValidateTarget("twitcasting", "rtmps://"+host+"/publish_tool/test", "test"); err == nil {
			t.Fatal("unexpected ingest domain", host)
		}
	}
	for _, first := range []bool{true, false} {
		e := New()
		toggle := func() {
			t.Helper()
			if err := e.SetTarget("twitcasting", base, "c:chan", true); err != nil {
				t.Fatal(err)
			}
			if err := e.SetTarget("kick", "rtmps://server.global-contribute.live-video.net:443/app/", "opaque-key", true); err != nil {
				t.Fatal(err)
			}
		}
		if first {
			toggle()
		}
		for i := range 8 {
			if err := e.SetTarget(fmt.Sprintf("rtmp-%012d", i), "rtmps://example.com/live", "key", true); err != nil {
				t.Fatal(err)
			}
		}
		if !first {
			toggle()
		}
		if e.SetTarget("rtmp-000000000009", "rtmps://example.com/live", "key", true) == nil {
			t.Fatal("custom limit bypassed")
		}
		e.RemoveTarget("twitcasting")
		if _, ok := e.Status().Targets["twitcasting"]; ok {
			t.Fatal("session still present")
		}
		if _, ok := e.Status().Targets["kick"]; !ok {
			t.Fatal("other creator output was removed")
		}
		e.RemoveTarget("kick")
		if len(e.Status().Targets) != 12 {
			t.Fatal("expected four built-in and eight custom targets")
		}
	}
}

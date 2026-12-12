package media

import "testing"

func TestCiMeIngestRestriction(t *testing.T) {
	for _, base := range []string{"rtmps://ingest.ci.me/live", "rtmps://example.global-contribute.live-video.net:443/app/", "rtmp://ingest.ci.me:1935/app"} {
		if err := ValidateTarget("cime", base, "private-key"); err != nil {
			t.Fatal(base, err)
		}
		for _, k := range []string{"", "abc#def", "secret/extra", "test?foo=1", "line\n2", "a b"} {
			if ValidateTarget("cime", base, k) == nil {
				t.Error("bad key accepted")
			}
		}
	}
	for _, base := range []string{"rtmps://ci.me.evil.invalid/live", "rtmps://example.live-video.net/app", "rtmps://x.global-contribute.live-video.net/live", "rtmps://localhost/app", "rtmps://127.0.0.1/app", "rtmps://me@ingest.ci.me/live", "rtmps://ingest.ci.me/live?key=abc", "rtmps://ingest.ci.me/live/secret", "rtmps://ingest.ci.me:8443/live", "rtmp://ingest.ci.me:443/live", "rtmps://ingest.ci.me/live#", "rtmps://ingest.ci.me/%61pp", "rtmps://ingest.ci.me/live/../../app"} {
		if ValidateTarget("cime", base, "private-key") == nil {
			t.Error("accepted unrelated or signed server", base)
		}
	}
}

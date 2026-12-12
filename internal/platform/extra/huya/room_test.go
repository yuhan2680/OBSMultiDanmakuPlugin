package huya

import (
	"errors"
	"strings"
	"testing"

	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/chat"
)

// Deliberately different URL, canonical room, live ID and presenter UID.
// Both quoted and numeric identifiers occur on room pages.
const pageFixture = `<html><script>
 var TT_META_DATA = {};var TT_ROOM_DATA = {"state":"ON","isOn":true,"isOff":false,"isReplay":false,"isPayRoom":false,"isSecret":"0","roomPayPassword":0,"isRedirectHuya":0,"liveId":"8912345678901234567","privateHost":"alice","profileRoom":"888","introduction":"embedded ; and } characters"};var TT_PROFILE_INFO = {"host":"alice","lp":"42","profileRoom":888};
 </script></html>`

func TestRoomRequiresPublicLiveIdentity(t *testing.T) {
	for _, slug := range []string{"alice", "888"} {
		got, err := metadata([]byte(pageFixture), slug)
		if err != nil || got != (broadcast{slug, 888, 42, 8912345678901234567}) {
			t.Fatal(slug, got, err)
		}
	}
	for _, tc := range []struct{ old, new string }{
		{`"ON"`, `"OFF"`}, {`"isOn":true`, `"isOn":1`}, {`"isOff":false`, `"isOff":true`},
		{`"isReplay":false`, `"isReplay":true`}, {`"isPayRoom":false`, `"isPayRoom":true`},
		{`"isSecret":"0"`, `"isSecret":"1"`}, {`"roomPayPassword":0`, `"roomPayPassword":true`},
		{`"isSecret":"0",`, ""}, {`"isSecret":"0",`, `"isSecret":"1","isSecret":"0",`},
		{`"isRedirectHuya":0`, `"isRedirectHuya":1`}, {`"isRedirectHuya":0`, `"isRedirectHuya":0,"isPrivate":true`},
		{`"profileRoom":888`, `"profileRoom":889`}, {`"privateHost":"alice"`, `"privateHost":"eve"`},
		{`"host":"alice"`, `"host":"bob"`}, {`"lp":"42"`, `"lp":"-3"`}, {`"lp":"42"`, `"lp":null`},
		{`"liveId":"8912345678901234567"`, `"liveId":"0"`}, {`"liveId":"8912345678901234567"`, `"liveId":3.2`},
		{"<script>", "<pre>"}, {"TT_ROOM_DATA", "TT_ROOM_DATA_OTHER"}, {"TT_PROFILE_INFO", "TT_OTHER"},
		{"</script>", "var TT_ROOM_DATA = {};</script>"},
		{`"profileRoom":888};`, `"profileRoom":888}+other;`},
	} {
		raw := strings.Replace(pageFixture, tc.old, tc.new, 1)
		if raw == pageFixture {
			t.Fatal("bad fixture", tc.old)
		}
		if _, err := metadata([]byte(raw), "alice"); !errors.Is(err, chat.ErrAction) {
			t.Errorf("accepted invalid or restricted data for %q", tc.new)
		}
	}
	for _, bad := range []string{"eve", "0888", "42", "8912345678901234567", ""} {
		if _, err := metadata([]byte(pageFixture), bad); err == nil {
			t.Error("incorrect alias", bad)
		}
	}
}

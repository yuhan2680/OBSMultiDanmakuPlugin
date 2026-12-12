package extra

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/chat"
)

// Synthetic examples. No subscriber names, channel IDs, cookies or page
// content from an actual broadcast belong in these fixtures.
const ksHTML = `<html><script>window.__INITIAL_STATE__={
 "user":{"name":"","userInfoQuery":{},"loginMutation":{}},
 "liveroom":{"activeIndex":0,"loading":false,"token":"","playList":[{
   "status":{"forbiddenState":1},"isLiving":true,"authToken":undefined,
   "author":{"id":"Alice","name":"undefined }\" {","privacy":false,
       "bannedStatus":{"banned":false,"socialBanned":false,"isolate":false,"defriend":false}},
   "liveStream":{"id":"live-1","type":"live","privateLive":false}
 }]}};(function(){})();</script></html>`

const ksSample = `{"result":1,"cursor":"last-1","pullCycleSeconds":4,"liveStreamFeeds":[
 {"type":"comment","time":1730000000100,"content":"  你好[微笑] ","author":{"userId":1234567,"userName":"蓝"}},
 {"type":"GIFT","id":"opaque-gift","time":1730000000110,"content":"一朵花","author":{"userName":"redacted","isAnonymous":true}},
 {"type":"comment","time":1730000000120,"content":"redacted","hidden":true},
 {"type":"comment","time":1730000000120,"content":"redacted","recalled":true},
 {"type":"comment","time":1730000000120,"content":"redacted","deleted":true},
 {"type":"notice","time":1730000000120,"content":"redacted"},
 {"type":"comment","content":"no stable identity"}
]}`

func TestKuaishouPublicRoom(t *testing.T) {
	if stream, ok := ksPage([]byte(ksHTML), "alice"); !ok || stream != "live-1" {
		t.Fatal("anonymous live room not recognized")
	}
	for _, change := range [][2]string{
		{`"privateLive":false`, `"privateLive":true`},
		{`"privateLive":false`, `"other":false`},
		{`"privateLive":false`, `"PrivateLive":true,"privateLive":false`},
		{`"privacy":false`, `"privacy":true`},
		{`"isolate":false`, `"isolate":true`},
		{`"banned":false`, `"banned":true`},
		{`"socialBanned":false`, `"socialBanned":null`},
		{`"isLiving":true`, `"isLiving":false`},
		{`"forbiddenState":1`, `"forbiddenState":2`},
		{`"activeIndex":0`, `"activeIndex":1`},
		{`"activeIndex":0`, `"activeIndex":0,"challenge":{}`},
		{`"status"`, `"errorType":{"type":22},"status"`},
		{`"userInfoQuery":{}`, `"userInfoQuery":{"id":10}`},
		{`"user"`, `"needLogin":true,"user"`},
		{`"user"`, `"other"`},
		{`"authToken":undefined`, `"authToken":"private"`},
		{`"type":"live"`, `"type":"archive"`},
		{`"Alice"`, `"Bob"`},
		{`"live-1"`, `"live-1&other=1"`},
		{`:undefined`, `:call()`},
		{`;(function`, `+(function`},
		{`;(function`, `;window.__INITIAL_STATE__={};(function`},
		{`<script>`, `<div>`},
	} {
		bad := strings.Replace(ksHTML, change[0], change[1], 1)
		if _, ok := ksPage([]byte(bad), "alice"); ok || bad == ksHTML {
			t.Errorf("accepted %q", change[1])
		}
	}
	for _, s := range []string{ksHTML + ksHTML, ksHTML + strings.Repeat("a", 2<<20), "{}", ""} {
		if _, ok := ksPage([]byte(s), "alice"); ok {
			t.Fatal("ambiguous or missing document accepted")
		}
	}
}

func TestKuaishouCommentPaging(t *testing.T) {
	b := chat.NewBuffer()
	input := []byte(ksSample)
	for i := 0; i < 4; i++ {
		p, ok := ksFeed(input, "Alice", "live-1")
		if !ok || p.delay != 4*time.Second || p.cursor != "last-1" || len(p.events) != 2 {
			t.Fatalf("bad feed layer %d", i)
		}
		comment, gift := p.events[0], p.events[1]
		if comment.Text != "你好[微笑]" || comment.AuthorName != "蓝" || comment.Kind != "text" ||
			comment.RoomID != "Alice" || comment.PublishedAt.UnixMilli() != 1730000000100 ||
			gift.Kind != "gift" || gift.Text != "一朵花" || gift.AuthorName != "匿名" || gift.SourceUnits != "" {
			t.Fatal("incorrect public fields")
		}
		for _, e := range p.events {
			if !strings.HasPrefix(e.EventID, "ks/") {
				t.Fatal("missing deduplication key")
			}
			b.Publish(e)
		}
		output, _ := json.Marshal(p.events)
		for _, secret := range []string{"opaque-gift", "1234567", "redacted"} {
			if bytes.Contains(output, []byte(secret)) {
				t.Fatal("exposed original ID or hidden content")
			}
		}
		input, _ = json.Marshal(string(input))
	}
	if _, ok := ksFeed(input, "Alice", "live-1"); ok {
		t.Fatal("extra wrapper accepted")
	}
	newLive, _ := ksFeed([]byte(ksSample), "Alice", "live-2")
	for _, e := range newLive.events {
		b.Publish(e)
	}
	events, _, closeFeed := b.Subscribe()
	defer closeFeed()
	if len(events) != 4 {
		t.Fatalf("overlap or next broadcast handling: %d events", len(events))
	}
}

func TestKuaishouFeedLimits(t *testing.T) {
	for _, bad := range []string{
		`{"result":1}`, `{"liveStreamFeeds":[]}`, `{"result":1,"liveStreamFeeds":null}`,
		`{"result":1,"liveStreamFeeds":[],"Result":2}`, `{"result":1.5,"liveStreamFeeds":[]}`,
		`{"result":2,"data":` + ksSample + `}`, `{"result":null,"data":` + ksSample + `}`,
		`{"data":{"data":` + ksSample + `}}`,
		`{"liveStreamId":"other","data":` + ksSample + `}`,
		`{"captcha":"challenge","data":` + ksSample + `}`,
		`{"data":` + ksSample + `,"liveStreamFeeds":[]}`,
		strings.Replace(ksSample, "last-1", "next&other=1", 1),
		strings.Replace(ksSample, `"pullCycleSeconds":4`, `"pullCycleSeconds":-2`, 1),
		strings.Replace(ksSample, `"pullCycleSeconds":4`, `"pullCycleSeconds":4000`, 1),
		strings.Replace(ksSample, `"id":"opaque-gift"`, `"liveStreamId":"other"`, 1),
		strings.Replace(ksSample, `"id":"opaque-gift"`, `"privateLive":true`, 1),
		ksSample + strings.Repeat(" ", 512<<10),
		ksSample + "{}",
	} {
		if p, ok := ksFeed([]byte(bad), "Alice", "live-1"); ok || len(p.events) > 0 {
			t.Errorf("processed rejected data: %.100s", bad)
		}
	}
	for _, good := range []string{`{"result":"1","liveStreamFeeds":[]}`,
		`{"data":{"result":1,"pullCycleSeconds":1,"liveStreamFeeds":[]}}`} {
		if p, ok := ksFeed([]byte(good), "Alice", "live-1"); !ok || p.delay != 3*time.Second {
			t.Fatal("minimum delay not respected")
		}
	}
}

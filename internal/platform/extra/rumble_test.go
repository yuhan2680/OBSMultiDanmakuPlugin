package extra

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/chat"
)

const rumbleFixture = rumbleEndpoint + "fixture-grant"
const rumbleStarted = "2024-01-01T00:00:00Z"

func rumbleTestConfig() chat.Config {
	return chat.Config{Room: "36", ClientID: "36", Secret: func(key string) string {
		if key == "credential" {
			return rumbleFixture
		}
		return ""
	}}
}

func TestRumbleScopeAndURL(t *testing.T) {
	for _, good := range []string{rumbleFixture, rumbleEndpoint + "ab_cd-12.3456%2F%2B%3D"} {
		if !ValidRumbleGrant(good) {
			t.Fatal("rejected grant")
		}
	}
	count := 0
	code := 403
	body := "server included fixture-grant and stream-key"
	useFixtureClient(t, func(r *http.Request) (*http.Response, error) {
		count++
		if r.Method != "GET" || r.URL.String() != rumbleFixture || r.Header.Get("Cookie") != "" || r.Header.Get("Referer") != "" || r.Header.Get("Authorization") != "" || r.Header.Get("Cache-Control") != "no-store" {
			t.Fatal("credential destination or header")
		}
		if code == 0 {
			return nil, errors.New(body)
		}
		resp := fixtureResponse(code, body)
		resp.Header = http.Header{"Location": {"https://example.invalid"}}
		return resp, nil
	})
	connect := func(c chat.Config) error {
		return rumbleRun(t.Context(), c, func(chat.Event) { t.Error("unexpected event") }, func(string, string) { t.Error("unexpected connection") }, &rumblePacer{})
	}
	for _, bad := range []string{
		"", rumbleEndpoint, "https://rumble.com/chat/popup/36", rumbleEndpoint + strings.Repeat("z", 2049), rumbleFixture + "&key=twice", rumbleFixture + "&mode=other",
		rumbleFixture + "?more", rumbleFixture + "#fragment", rumbleFixture + "%ZZ", rumbleFixture + "%0a", rumbleFixture + "%26redirect", rumbleFixture + ";\n",
		strings.Replace(rumbleFixture, "https", "http", 1), strings.Replace(rumbleFixture, ".com/", ".com.invalid/", 1),
		strings.Replace(rumbleFixture, ".com/", ".com:443/", 1), strings.Replace(rumbleFixture, "rumble", "user@rumble", 1),
		strings.Replace(rumbleFixture, "get-data", "other/../get-data", 1),
	} {
		c := rumbleTestConfig()
		c.Secret = func(string) string { return bad }
		if !errors.Is(connect(c), chat.ErrAction) {
			t.Fatal("accepted invalid grant")
		}
	}
	c := rumbleTestConfig()
	c.ClientID = "other"
	if !errors.Is(connect(c), chat.ErrAction) || count != 0 {
		t.Fatal("request without correct room binding")
	}
	for _, n := range []int{0, 301, 302, 307, 401, 403, 429, 503, 200} {
		code = n
		before := count
		err := connect(rumbleTestConfig())
		if err == nil || count != before+1 || strings.Contains(err.Error(), "fixture") || strings.Contains(err.Error(), "key") || errors.Is(err, chat.ErrAction) != (n != 0 && n < 500) {
			t.Fatalf("failure handling %d", n)
		}
	}
}

func testRumbleDoc(now int, streams string) string {
	return fmt.Sprintf(`{"now":%d,"type":"channel","subscriptions":{"stream_key":"never-display"},"livestreams":[%s]}`, 1704067200+now, streams)
}
func testRumbleLive(id, feed string) string {
	return fmt.Sprintf(`{"id":%s,"is_live":true,"created_on":"%s","stream_key":"private-ingest","chat":%s}`, id, rumbleStarted, feed)
}
func testRumbleLine(sec int, text, extra string) string {
	return fmt.Sprintf(`{"username":"test","text":%q,"created_on":"2024-01-01T00:00:%02d+00:00","badges":["premium","admin"]%s}`, text, sec, extra)
}

func TestRumbleOverlappingWindows(t *testing.T) {
	msg := testRumbleLine(15, "next", "")
	rant := testRumbleLine(12, "yay", `,"amount_cents":105,"amount_dollars":999`)
	old := testRumbleLine(10, "previous", "")
	other := testRumbleLive(`"36"`, `{"latest_message":`+testRumbleLine(18, "wrong stream", "")+`}`)
	initial := testRumbleLive(`"10"`, `{"recent_messages":[`+old+`]}`)
	later := testRumbleLive("36", `{"recent_messages":[`+strings.Join([]string{
		msg, old, rant, testRumbleLine(9, "before", ""), testRumbleLine(11, "hidden", `,"private":true`),
		testRumbleLine(13, "removed", `,"deleted":true`), testRumbleLine(58, "future", ""),
	}, ",")+`],"latest_message":`+msg+`,"latest_rant":`+rant+`,"recent_rants":[`+rant+`]}`)
	docs := []string{
		testRumbleDoc(10, other+","+initial),
		testRumbleDoc(20, later+","+other),
		testRumbleDoc(30, other+","+later),
		testRumbleDoc(40, other),
	}
	count := 0
	useFixtureClient(t, func(r *http.Request) (*http.Response, error) {
		if count >= len(docs) {
			t.Fatal("continued after stream ended")
		}
		count++
		return fixtureResponse(200, docs[count-1]), nil
	})
	var got []chat.Event
	var reports int
	err := rumbleRun(t.Context(), rumbleTestConfig(), func(e chat.Event) {
		if count != 2 || e.RoomID != "36" || e.AuthorName != "test" || e.Badges != "premium admin" || len(e.EventID) != 32 {
			t.Fatal("snapshot replay or wrong room")
		}
		got = append(got, e)
	}, func(s, hint string) {
		if count != 1 || s != "CONNECTED" || hint != "" {
			t.Fatal("wrong state")
		}
		reports++
	}, &rumblePacer{})
	if !errors.Is(err, chat.ErrEnded) || reports != 1 || count != 4 || len(got) != 2 {
		t.Fatal(err, reports, count, len(got))
	}
	if got[0].Text != "yay" || got[0].Kind != "super_chat" || got[0].Amount == nil || *got[0].Amount != (chat.Money{Currency: "USD", Decimal: "1.05"}) || got[1].Text != "next" || got[1].Amount != nil || got[1].Kind != "text" || got[0].EventID == got[1].EventID {
		t.Fatal("incorrect tip, order or duplicate handling")
	}
}

func TestRumbleDoesNotGuess(t *testing.T) {
	live := testRumbleLive(`"10"`, `{"recent_messages":[]}`)
	other := testRumbleLive(`"11"`, `{}`)
	replace := func(from, to string) string { return strings.Replace(live, from, to, 1) }
	raw := ""
	useFixtureClient(t, func(*http.Request) (*http.Response, error) { return fixtureResponse(200, raw), nil })
	for _, tc := range []struct {
		data string
		want error
	}{
		{"", chat.ErrEnded},
		{other, chat.ErrAction},
		{live + "," + testRumbleLive("36", "{}"), chat.ErrAction},
		{replace(`"is_live":true`, `"is_live":false`), chat.ErrEnded},
		{replace(`"chat":`, `"is_private":true,"chat":`), chat.ErrAction},
		{replace(`"chat":`, `"hidden":true,"Hidden":false,"chat":`), chat.ErrAction},
		{replace(`"chat":`, `"visibility":"private","chat":`), chat.ErrAction},
		{replace(rumbleStarted, "invalid"), chat.ErrAction},
		{replace(`"chat":`, `"not_chat":`), chat.ErrAction},
		{replace(`"id":`, `"Id":37,"id":`), chat.ErrAction},
	} {
		raw = testRumbleDoc(10, tc.data)
		err := rumbleRun(t.Context(), rumbleTestConfig(), func(chat.Event) { t.Fatal("unverified event") }, func(string, string) { t.Fatal("unverified room") }, &rumblePacer{})
		if !errors.Is(err, tc.want) {
			t.Fatal(err)
		}
	}
	var cursor rumbleCursor
	update := func(second int, stream string) error {
		raw = testRumbleDoc(second, stream)
		doc, err := rumbleFetch(t.Context(), rumbleFixture)
		if err != nil {
			return err
		}
		return cursor.update(doc, "36", func(chat.Event) { t.Fatal("replayed data") })
	}
	if update(10, live) != nil || !errors.Is(update(9, live), chat.ErrAction) || !errors.Is(update(20, replace(rumbleStarted, "2024-01-01T00:00:01Z")), chat.ErrEnded) {
		t.Fatal("stream identity or time changed")
	}
}

func TestRumbleWaitCancellation(t *testing.T) {
	p := rumblePacer{interval: time.Hour}
	if err := p.wait(t.Context()); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Millisecond)
	defer cancel()
	if !errors.Is(p.wait(ctx), context.DeadlineExceeded) {
		t.Fatal("poll limit")
	}
}

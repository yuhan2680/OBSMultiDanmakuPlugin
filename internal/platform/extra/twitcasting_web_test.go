package extra

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/chat"
)

const twitPageFixture = `<!doctype html><html><head><meta name="twitter:creator" content="c:Alice"></head>
<body data-is-onlive="true"><nav data-is-login="false"></nav>
<div class="tw-user-header" data-user-id="c:alice"></div>
<span class="tw-player-duration-time" id="updatetimer" data-live-type="live" data-started-at="1760000000000"></span>
<div id="comment-list-app" data-broadcaster-id="c:alice" data-movie-id="8721" data-passcode="" data-audience-id=""></div>
<div class="tw-movie-thumbnail2-image-wrapper" data-can-play="false"></div></body></html>`
const twitNodeFixture = `wss://node-4.twitcasting.tv/event.pubsub/v1/streams/8721/events?token=fixture%3Aopaque&n=sample`

func TestTwitWebGuestPage(t *testing.T) {
	b, ok := twitPage([]byte(twitPageFixture), "c:Alice")
	if !ok || b.channel != "c:Alice" || b.movie != "8721" || b.started != 1760000000000 {
		t.Fatal(b, ok)
	}
	for _, tc := range [][2]string{
		{"c:Alice", "c:Bob"}, {`data-is-onlive="true"`, `data-is-onlive="false"`},
		{`data-is-login="false"`, `data-is-login="true"`}, {`data-user-id="c:alice"`, `data-user-id="c:other"`},
		{"comment-list-app", "another-app"}, {`data-broadcaster-id="c:alice"`, `data-broadcaster-id="c:other"`},
		{`data-live-type="live"`, `data-live-type="movie"`}, {"1760000000000", "0"}, {"8721", "0001"},
		{`data-passcode=""`, ""}, {`data-passcode=""`, `data-passcode="private"`},
		{`data-passcode=""`, `data-passcode="" data-passcode="hidden"`},
		{`data-audience-id=""`, `data-audience-id="member"`}, {"</body>", `<body data-is-onlive="true">`},
	} {
		body := strings.Replace(twitPageFixture, tc[0], tc[1], 1)
		if body == twitPageFixture {
			t.Fatal("bad fixture", tc)
		}
		if _, ok := twitPage([]byte(body), "c:Alice"); ok {
			t.Error(tc)
		}
	}
	for _, key := range []string{"is-protected", "is-private", "is-locked", "locked", "is-group", "is-paid", "is-premier", "members-only", "is-secret", "is-restricted", "is-membership-only"} {
		p := strings.Replace(twitPageFixture, "<body", `<body data-`+key+`="true"`, 1)
		if _, ok := twitPage([]byte(p), "c:Alice"); ok {
			t.Error(key)
		}
	}
}

func TestTwitWebAddress(t *testing.T) {
	for _, in := range []string{twitNodeFixture, twitNodeFixture + "&gift=1"} {
		if got, ok := twitSocket(in, "8721"); !ok || got != twitNodeFixture+"&gift=1" {
			t.Fatal("valid broadcast rejected")
		}
	}
	for _, change := range [][2]string{
		{"wss:", "ws:"}, {"wss:", "https:"}, {"node-4", "username@node-4"}, {"node-4", "bad.node"},
		{".tv/", ".tv:9443/"}, {".tv/", ".tv.invalid/"}, {".twitcasting", "-twitcasting"},
		{"8721", "8722"}, {"8721", "%38721"}, {"events?", "events/../events?"}, {"events?", "other?"},
		{"token=", "q="}, {"token=", "token=&token="}, {"sample", "sample&n=x"}, {"sample", ""},
		{"sample", "sample#bad"}, {"sample", "sample&gift=0"}, {"sample", "sample&extra=x"},
		{"sample", "%0Asecret"}, {"sample", "sample&gift=1&gift=1"},
	} {
		if _, ok := twitSocket(strings.Replace(twitNodeFixture, change[0], change[1], 1), "8721"); ok {
			t.Error(change)
		}
	}
}

func twitHTTP(status int, body string) *http.Response {
	return &http.Response{StatusCode: status, Header: http.Header{"Location": {"https://other.invalid/redirect"}}, Body: io.NopCloser(strings.NewReader(body))}
}

func TestTwitWebRequiresPermissionAndStopsOnDenial(t *testing.T) {
	cfg := chat.Config{Mode: "web", Room: "c:alice", DirectReadApproved: true}
	for _, tc := range []struct {
		pageStatus int
		url        string
		want       int
	}{
		{0, "", 0}, {302, "", 1}, {401, "", 1}, {403, "", 1}, {429, "", 1}, {500, "", 1},
		{200, `{"url":"wss://other.invalid/?token=sensitive"}`, 2}, {200, `{"url":"` + twitNodeFixture + `"}`, 3},
	} {
		n := 0
		r := twitReader{http: &http.Client{CheckRedirect: client.CheckRedirect, Transport: fixtureTransport(func(req *http.Request) (*http.Response, error) {
			n++
			if n > tc.want {
				t.Fatal("retry, redirect or premature access")
			}
			switch n {
			case 1:
				return twitHTTP(tc.pageStatus, twitPageFixture), nil
			case 2:
				return twitHTTP(200, tc.url), nil
			default:
				return nil, fmt.Errorf("handshake failure %s sensitive", req.URL)
			}
		})}}
		c := cfg
		if tc.pageStatus == 0 {
			c.DirectReadApproved = false
		}
		err := r.run(t.Context(), c, nil, nil)
		if !errors.Is(err, chat.ErrAction) || n != tc.want || strings.Contains(err.Error(), "sensitive") || strings.Contains(err.Error(), "token") {
			t.Fatal("bad rejection", n)
		}
	}
}

func TestTwitWebReadsOnlyOneLive(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		ws, err := websocket.Accept(w, req, &websocket.AcceptOptions{OriginPatterns: []string{"twitcasting.tv"}})
		if err != nil {
			t.Error(err)
			return
		}
		defer ws.CloseNow()
		ctx, cancel := context.WithTimeout(req.Context(), 3*time.Second)
		defer cancel()
		for _, data := range []string{"[]", twitSampleComment, twitSampleGift, twitSampleComment} {
			if ws.Write(ctx, websocket.MessageText, []byte(data)) != nil {
				return
			}
		}
		if _, _, err = ws.Read(ctx); err == nil {
			t.Error("unexpected chat write")
		}
	}))
	defer server.Close()
	local, err := url.Parse(server.URL)
	if err != nil {
		t.Fatal(err)
	}
	var requests, pages int
	r := twitReader{recheck: 0, timeout: 2 * time.Second, http: &http.Client{CheckRedirect: client.CheckRedirect, Transport: fixtureTransport(func(req *http.Request) (*http.Response, error) {
		requests++
		if req.Header.Get("Authorization") != "" || req.Header.Get("Cookie") != "" {
			t.Error("unexpected account access")
		}
		switch {
		case req.URL.String() == twitOrigin+"/c:Alice" && req.Method == "GET":
			pages++
			if pages == 5 {
				return twitHTTP(200, strings.Replace(twitPageFixture, "8721", "8722", 1)), nil
			}
			return twitHTTP(200, twitPageFixture), nil
		case req.URL.String() == twitOrigin+"/eventpubsuburl.php" && req.Method == "POST":
			data, _ := io.ReadAll(req.Body)
			if string(data) != "movie_id=8721" || req.Header.Get("Content-Type") != "application/x-www-form-urlencoded" {
				t.Fatal("bad request")
			}
			return twitHTTP(200, `{"url":"`+twitNodeFixture+`"}`), nil
		case req.URL.String() == strings.Replace(twitNodeFixture, "wss:", "https:", 1)+"&gift=1" && req.Method == "GET":
			copy := req.Clone(req.Context())
			copy.URL.Scheme, copy.URL.Host = local.Scheme, local.Host
			copy.Host = local.Host
			return http.DefaultTransport.RoundTrip(copy)
		default:
			t.Fatalf("unexpected request #%d", requests)
			return nil, nil
		}
	})}}
	cfg := chat.Config{Room: "c:Alice", Mode: "web", DirectReadApproved: true, Secret: func(string) string { t.Fatal("read official credential"); return "" }}
	var got []chat.Event
	active := false
	err = r.run(t.Context(), cfg, func(e chat.Event) {
		if !active {
			t.Fatal("not connected")
		}
		got = append(got, e)
	}, func(state, detail string) {
		active = state == "CONNECTED"
		if strings.Contains(detail, "token") {
			t.Fatal("URL leak")
		}
	})
	if err != errTwitStop || requests != 7 || pages != 5 || len(got) != 2 || got[0].RoomID != "c:Alice" || got[0].Kind != "text" || got[1].Kind != "gift" {
		t.Fatal(err, requests, pages, len(got))
	}
}

package extra

import (
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/chat"
)

func TestTwitCastingReadsPublicMovie(t *testing.T) {
	ctx := t.Context()
	page := `{"movie":{"id":"42","is_live":true}}`
	status := 200
	r := &tcReader{id: "test", secret: "credential", room: "c:channel"}
	r.http = &http.Client{Transport: fixtureTransport(func(q *http.Request) (*http.Response, error) {
		user, key, ok := q.BasicAuth()
		if !ok || user != "test" || key != "credential" || q.Header.Get("X-Api-Version") != "2.0" || q.URL.Host != "apiv2.twitcasting.tv" || strings.Contains(q.URL.String(), key) {
			t.Error("authentication")
		}
		if q.URL.Path != "/users/c:channel/current_live" && q.URL.Path != "/movies/42/comments" {
			t.Error("path")
		}
		if q.URL.Path == "/movies/42/comments" && (q.URL.Query().Get("limit") != "50" || q.URL.Query().Get("slice_id") != r.cursor) {
			t.Error("cursor")
		}
		return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(page))}, nil
	})}
	if err := r.status(ctx); err != nil {
		t.Fatal(err)
	}
	page = `{"movie_id":"42","comments":[{"id":"9007199254741001","created":78,"message":"new","from_user":{"name":"N","id":"8"}},{"id":"23","message":"old"}]}`
	var events []chat.Event
	collect := func(e chat.Event) { events = append(events, e) }
	if err := r.comments(ctx, collect); err != nil || len(events) != 2 || events[0].Text != "old" || events[1].AuthorName != "N" || events[1].PublishedAt.Unix() != 78 || r.cursor != "9007199254741001" {
		t.Fatal(err, events)
	}
	page = `{"movie_id":"42","comments":[{"id":"9007199254741001","message":"new"}]}`
	if err := r.comments(ctx, collect); err != nil || len(events) != 2 {
		t.Fatal("duplicate", err)
	}
	page = `{"movie_id":"43","comments":[]}`
	if !errors.Is(r.comments(ctx, collect), chat.ErrAction) {
		t.Fatal("wrong movie")
	}
	page = `{"movie":{"id":"42","is_live":true,"is_protected":true}}`
	if !errors.Is(r.status(ctx), chat.ErrAction) {
		t.Fatal("protected room")
	}
	for _, code := range []int{401, 403, 429} {
		status = code
		if !errors.Is(r.status(ctx), chat.ErrAction) {
			t.Fatal("failure not actionable", code)
		}
	}
	status = 404
	if !errors.Is(r.status(ctx), chat.ErrEnded) {
		t.Fatal("ended")
	}
	r.movie = ""
	if !errors.Is(r.status(ctx), chat.ErrWaiting) {
		t.Fatal("waiting")
	}
}

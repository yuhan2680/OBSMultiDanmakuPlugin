package youtube

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/chat"
)

func webFixture(t *testing.T, name string) string {
	t.Helper()
	body, err := os.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return string(body)
}

func TestRunWebChannelContinuationAndEvents(t *testing.T) {
	watch, batch := webFixture(t, "web-watch.html"), webFixture(t, "web-chat.json")
	polls := 0
	var first time.Time
	client := &http.Client{CheckRedirect: webRedirect, Transport: mixRoundTrip(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Host != "www.youtube.com" || r.Header.Get("Cookie") != "" || r.Header.Get("Authorization") != "" {
			t.Fatal("unexpected credential or destination")
		}
		switch r.URL.Path {
		case "/@テスト/live":
			fmt.Fprint(w, `<html><link rel=canonical href="https://www.youtube.com/watch?v=abcdefghijk"></html>`)
		case "/watch":
			if r.URL.Query().Get("v") != "abcdefghijk" {
				t.Fatal("channel resolved to wrong video")
			}
			io.WriteString(w, watch)
		case "/youtubei/v1/live_chat/get_live_chat":
			if r.Method != "POST" || r.Header.Get("X-Youtube-Client-Name") != "1" || r.Header.Get("X-Goog-Visitor-Id") != "anonymous-visit" {
				t.Fatal("missing page context")
			}
			var req struct {
				Context      webClientContext
				Continuation string
			}
			if json.NewDecoder(r.Body).Decode(&req) != nil || req.Context.Client.ClientVersion != "fixture-version" {
				t.Fatal("missing client version")
			}
			switch polls {
			case 0:
				if req.Continuation != "first" {
					t.Fatal("wrong initial token")
				}
				first = time.Now()
				io.WriteString(w, batch)
			case 1:
				if time.Since(first) < time.Second || req.Continuation != "second" {
					t.Fatal("lost continuation or delay")
				}
				io.WriteString(w, `{"continuationContents":{"liveChatContinuation":{"actions":[{"markChatItemsByAuthorAsDeletedAction":{"externalChannelId":"author"}}],"continuations":[]}}}`)
			default:
				t.Fatal("request after end")
			}
			polls++
		default:
			t.Fatalf("unexpected endpoint %v", r.URL.Path)
		}
	})}
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	var states int
	var events []chat.Event
	err := readWeb(ctx, client, "@テスト", func(e chat.Event) { events = append(events, e) }, func(s, detail string) {
		if s != "CONNECTED" {
			t.Fatal(s)
		}
		states++
	})
	if !errors.Is(err, chat.ErrEnded) || polls != 2 || states != 1 || len(events) != 7 {
		t.Fatalf("err=%v polls=%d states=%d events=%#v", err, polls, states, events)
	}
	for _, e := range events {
		if e.Platform != "youtube" || e.RoomID != "abcdefghijk" || e.MixSession != "" {
			t.Fatal(e)
		}
	}
	if e := events[0]; e.Kind != "text" || e.AuthorName != "テスト" || e.PublishedAt.UnixMicro() != 1500000000123456 || e.Text != "hello :wave:" || e.Badges != "Moderator" {
		t.Fatal(e)
	}
	if e := events[1]; e.Kind != "super_chat" || e.SourceUnits != "CA$5.00" || e.Text != "加油" || e.Amount != nil {
		t.Fatal(e)
	}
	if e := events[2]; e.Kind != "super_sticker" || e.SourceUnits != "¥500" || e.Text != "A waving bird" {
		t.Fatal(e)
	}
	if e := events[3]; e.Kind != "membership" || e.Text != "Welcome to Blue!" {
		t.Fatal(e)
	}
	if e := events[4]; e.Kind != "membership" || e.AuthorName != "D" || e.Text != "Gifted 5 memberships" {
		t.Fatal(e)
	}
	if events[5].Kind != "deletion" || events[5].RelatedID != "paid" || events[6].Clear != chat.ClearUser || events[6].AuthorID != "author" {
		t.Fatal(events[5:])
	}
}

func TestWebStopsAtAccessAndFormatBoundaries(t *testing.T) {
	watch := webFixture(t, "web-watch.html")
	cases := []struct {
		name, room, response string
		status               int
		wanted               error
	}{
		{"restricted", "abcdefghijk", strings.Replace(watch, `"status":"OK"`, `"status":"LOGIN_REQUIRED"`, 1), 200, chat.ErrAction},
		{"unlisted", "abcdefghijk", strings.Replace(watch, `"isUnlisted":false`, `"isUnlisted":true`, 1), 200, chat.ErrAction},
		{"other-video", "zzzzzzzzzzz", watch, 200, chat.ErrAction},
		{"other-channel", "channel/UCbbbbbbbbbbbbbbbbbbbbbb", watch, 200, chat.ErrAction},
		{"offline-channel", "@owner", `<script>var ytInitialData={"metadata":{"channelMetadataRenderer":{"externalId":"channel"}}};</script>`, 200, chat.ErrWaiting},
		{"challenge", "abcdefghijk", "<html>Sign in</html>", 200, chat.ErrAction},
		{"forbidden", "abcdefghijk", "private provider message", 403, chat.ErrAction},
		{"limited", "abcdefghijk", "private provider message", 429, chat.ErrLimited},
		{"foreign redirect", "abcdefghijk", "", 302, chat.ErrAction},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			n := 0
			client := &http.Client{CheckRedirect: webRedirect, Transport: mixRoundTrip(func(w http.ResponseWriter, r *http.Request) {
				n++
				if n > 1 {
					t.Fatal("unexpected followup")
				}
				if tc.status == 302 {
					w.Header().Set("Location", "https://accounts.google.com/login")
				}
				w.WriteHeader(tc.status)
				io.WriteString(w, tc.response)
			})}
			err := readWeb(t.Context(), client, tc.room, func(chat.Event) { t.Fatal("unexpected event") }, func(string, string) { t.Fatal("unexpected connection") })
			if !errors.Is(err, tc.wanted) || strings.Contains(err.Error(), "private provider") || n != 1 {
				t.Fatal(err, n)
			}
		})
	}
}

func TestWebRoomAndCancellation(t *testing.T) {
	for _, r := range []string{"abcdefghijk", "UCaaaaaaaaaaaaaaaaaaaaaa", "@阿明", "c/test-name", "user/test_name", "channel/UCaaaaaaaaaaaaaaaaaaaaaa"} {
		if !ValidWebRoom(r) {
			t.Fatal(r)
		}
	}
	for _, r := range []string{"", "http://local/live", "c/../user", "@..", "user/test?x", "channel/abc", "evil:8080"} {
		if ValidWebRoom(r) {
			t.Fatal(r)
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	client := &http.Client{Transport: mixRoundTrip(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/watch" {
			io.WriteString(w, webFixture(t, "web-watch.html"))
			return
		}
		io.WriteString(w, `{"continuationContents":{"liveChatContinuation":{"continuations":[{"timedContinuationData":{"continuation":"later","timeoutMs":600000}}]}}}`)
	})}
	err := readWeb(ctx, client, "abcdefghijk", func(chat.Event) { t.Fatal("unexpected event") }, func(string, string) { cancel() })
	if !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}

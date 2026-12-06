package youtube

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/chat"
	yt "google.golang.org/api/youtube/v3"
)

func TestOwnedIngest(t *testing.T) {
	for _, streamOwner := range []string{"mine", "foreign"} {
		api := testAPI(t, func(w http.ResponseWriter, r *http.Request) {
			switch r.URL.Path {
			case "/youtube/v3/channels":
				fmt.Fprint(w, `{"items":[{"id":"mine"}]}`)
			case "/youtube/v3/liveBroadcasts":
				if r.URL.Query().Get("id") != "aaaaaaaaaaa" {
					t.Error("wrong broadcast lookup")
				}
				fmt.Fprint(w, `{"items":[{"id":"aaaaaaaaaaa","snippet":{"channelId":"mine"},"contentDetails":{"boundStreamId":"stream1"}}]}`)
			case "/youtube/v3/liveStreams":
				if r.URL.Query().Get("id") != "stream1" {
					t.Error("wrong stream lookup")
				}
				fmt.Fprintf(w, `{"items":[{"id":"stream1","snippet":{"channelId":"%s"},"cdn":{"ingestionType":"rtmp","ingestionInfo":{"ingestionAddress":"rtmp://a.rtmp.youtube.com/live2","rtmpsIngestionAddress":"rtmps://a.rtmps.youtube.com/live2","streamName":"private-fixture"}}}]}`, streamOwner)
			default:
				t.Fatal("unexpected lookup")
			}
		})
		u, k, err := ingestFor(t.Context(), api, "aaaaaaaaaaa")
		if streamOwner == "mine" {
			if err != nil || u != "rtmps://a.rtmps.youtube.com/live2" || k != "private-fixture" {
				t.Fatal("bad owned stream")
			}
		} else if !errors.Is(err, chat.ErrAction) || k != "" || u != "" || strings.Contains(err.Error(), "private-fixture") {
			t.Fatal("foreign stream/credential exposure")
		}
	}
}
func TestPublicRequiresVisibleOwnedVideo(t *testing.T) {
	api := testAPI(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/youtube/v3/channels" {
			fmt.Fprint(w, `{"items":[{"id":"mine"}]}`)
			return
		}
		privacy := "public"
		owner := "mine"
		switch r.URL.Query().Get("id") {
		case "unlisted":
			privacy = "unlisted"
		case "other":
			owner = "other"
		}
		fmt.Fprintf(w, `{"items":[{"id":%q,"snippet":{"channelId":"%s"},"status":{"privacyStatus":"%s"},"liveStreamingDetails":{"activeLiveChatId":"room"}}]}`, r.URL.Query().Get("id"), owner, privacy)
	})
	for _, id := range []string{"owned", "other", "unlisted"} {
		room, err := resolve(t.Context(), api, id, true)
		if id == "owned" {
			if room != "room" || err != nil {
				t.Fatal(room, err)
			}
		} else if room != "" || !errors.Is(err, chat.ErrAction) {
			t.Fatal("unexpected access")
		}
	}
	req, _ := http.NewRequest("GET", "https://example.invalid/api", nil)
	if _, err := (apiKeyTransport{"private-fixture"}).RoundTrip(req); err == nil || strings.Contains(err.Error(), "private-fixture") {
		t.Fatal("key transport host check")
	}
}
func TestSendExplicitConsentAndWire(t *testing.T) {
	if err := Run(t.Context(), chat.Config{Mode: "web"}, nil, nil); !errors.Is(err, chat.ErrAction) {
		t.Fatal("unexpected web adapter access")
	}
	if _, _, err := Ingest(t.Context(), chat.Config{}, ""); !errors.Is(err, chat.ErrAction) {
		t.Fatal("ingest lookup required opt-in")
	}
	c := chat.Config{Secret: func(string) string { return "" }}
	if err := Send(t.Context(), c, "hello"); !errors.Is(err, chat.ErrAction) {
		t.Fatal("send required consent")
	}
	if g := config(c).Scopes; len(g) != 1 || g[0] != yt.YoutubeReadonlyScope {
		t.Fatal("read-only scope changed")
	}
	c.SendEnabled = true
	if g := config(c).Scopes; len(g) != 1 || g[0] != yt.YoutubeForceSslScope {
		t.Fatal("missing write scope")
	}
	if err := Send(t.Context(), c, strings.Repeat("猫", 201)); !errors.Is(err, chat.ErrAction) {
		t.Fatal("accepted long message")
	}
	calls := 0
	api := testAPI(t, func(w http.ResponseWriter, r *http.Request) {
		calls++
		if r.Method != "POST" || r.URL.Path != "/youtube/v3/liveChat/messages" || r.URL.Query().Get("part") != "snippet" {
			t.Error("wrong method")
		}
		var msg yt.LiveChatMessage
		if json.NewDecoder(r.Body).Decode(&msg) != nil || msg.Snippet == nil || msg.Snippet.LiveChatId != "room" || msg.Snippet.Type != "textMessageEvent" || msg.Snippet.TextMessageDetails == nil || msg.Snippet.TextMessageDetails.MessageText != "你好" {
			t.Error("wrong message")
		}
		fmt.Fprint(w, `{"id":"sent"}`)
	})
	if err := insertText(t.Context(), api, "room", "你好"); err != nil || calls != 1 {
		t.Fatal("unexpected delivery attempts")
	}
}

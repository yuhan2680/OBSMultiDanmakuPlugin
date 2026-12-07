package youtube

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/chat"
	pb "github.com/yuhan2680/OBSMultiDanmakuPlugin/proto/youtube"
	"golang.org/x/oauth2"
	yt "google.golang.org/api/youtube/v3"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
)

func testAPI(t *testing.T, handler http.HandlerFunc) *yt.Service {
	t.Helper()
	s := httptest.NewServer(handler)
	t.Cleanup(s.Close)
	api, err := yt.New(s.Client())
	if err != nil {
		t.Fatal(err)
	}
	api.BasePath = s.URL + "/"
	return api
}
func TestDiscoveryPagesAndOwnership(t *testing.T) {
	api := testAPI(t, func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		switch r.URL.Path {
		case "/youtube/v3/channels":
			if q.Get("mine") != "true" {
				t.Error("missing own-channel filter")
			}
			fmt.Fprint(w, `{"items":[{"id":"mine"}]}`)
		case "/youtube/v3/liveBroadcasts":
			if q.Has("mine") {
				t.Error("incompatible filters")
			}
			switch {
			case q.Get("broadcastStatus") == "upcoming":
				fmt.Fprint(w, `{"items":[{"id":"bbbbbbbbbbb","snippet":{"channelId":"mine","title":"Next"}}]}`)
			case q.Get("pageToken") == "next":
				fmt.Fprint(w, `{"items":[{"id":"aaaaaaaaaaa","snippet":{"channelId":"mine","title":"Live"}}]}`)
			case q.Get("broadcastStatus") == "active":
				fmt.Fprint(w, `{"items":[{"id":"ddddddddddd","snippet":{"channelId":"foreign","title":"private"}}],"nextPageToken":"next"}`)
			default:
				t.Error("unexpected query")
			}
		default:
			t.Errorf("unexpected path %s", r.URL.Path)
		}
	})
	got, err := broadcastList(t.Context(), api, []string{"active", "upcoming"})
	if err != nil || len(got) != 2 || got[0].Title != "Live" || got[1].Status != "upcoming" {
		t.Fatal(got, err)
	}
}

type failedStream struct{ err error }

func TestIngestBeforeGoLiveRequiresOneOwnedBroadcast(t *testing.T) {
	upcoming := `{"id":"aaaaaaaaaaa","snippet":{"channelId":"mine"}}`
	api := testAPI(t, func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/youtube/v3/channels":
			fmt.Fprint(w, `{"items":[{"id":"mine"}]}`)
		case r.URL.Query().Get("broadcastStatus") == "upcoming":
			fmt.Fprintf(w, `{"items":[%s]}`, upcoming)
		default:
			fmt.Fprint(w, `{"items":[]}`)
		}
	})
	if id, err := selectVideo(t.Context(), api, "", true); err != nil || id != "aaaaaaaaaaa" {
		t.Fatal(id, err)
	}
	if _, err := selectVideo(t.Context(), api, "", false); !errors.Is(err, chat.ErrWaiting) {
		t.Fatal("chat selected an upcoming video without an explicit binding")
	}
	upcoming += `,{"id":"bbbbbbbbbbb","snippet":{"channelId":"mine"}}`
	if _, err := selectVideo(t.Context(), api, "", true); !errors.Is(err, chat.ErrAction) {
		t.Fatal("ambiguous stream selected")
	}
}

func (f failedStream) StreamList(ctx context.Context, req *pb.LiveChatMessageListRequest, options ...grpc.CallOption) (grpc.ServerStreamingClient[pb.LiveChatMessageListResponse], error) {
	return nil, f.err
}
func TestOnlyTransportFailureFallsBack(t *testing.T) {
	for _, code := range []codes.Code{codes.PermissionDenied, codes.Unauthenticated, codes.Unavailable, codes.Unimplemented} {
		switched := false
		err := follow(t.Context(), failedStream{status.Error(code, "private message")}, bearer(oauth2.StaticTokenSource(&oauth2.Token{AccessToken: "test"})), "video", "room", func(chat.Event) {}, func(string, string) {}, func(string) error { switched = true; return chat.ErrEnded })
		ok := code == codes.Unavailable || code == codes.Unimplemented
		if switched != ok || (ok && !errors.Is(err, chat.ErrEnded)) || (!ok && !errors.Is(err, chat.ErrAction)) {
			t.Fatal(code, switched, err)
		}
	}
}
func TestPollCursorIntervalAndRichEvents(t *testing.T) {
	var start time.Time
	const interval = 80 * time.Millisecond
	api := testAPI(t, func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if r.URL.Path != "/youtube/v3/liveChat/messages" || q.Get("liveChatId") != "room" {
			t.Error("incorrect chat query")
		}
		switch q.Get("pageToken") {
		case "cursor":
			start = time.Now()
			fmt.Fprint(w, `{"pollingIntervalMillis":80,"nextPageToken":"page2","items":[{"id":"p","snippet":{"liveChatId":"room","type":"superChatEvent","superChatDetails":{"amountMicros":"12000001","currency":"CNY","userComment":"你好"}}},{"id":"other","snippet":{"liveChatId":"foreign","type":"chatEndedEvent"}}]}`)
		case "page2":
			if time.Since(start) < interval {
				t.Error("did not honor pollingIntervalMillis")
			}
			fmt.Fprint(w, `{"offlineAt":"2026-01-10","items":[{"id":"del","snippet":{"type":"messageDeletedEvent","messageDeletedDetails":{"deletedMessageId":"p"}}}]}`)
		default:
			t.Error("missing continuation")
			http.Error(w, "", 400)
		}
	})
	var events []chat.Event
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
	defer cancel()
	err := pollChat(ctx, api, "video", "room", "cursor", func(e chat.Event) { events = append(events, e) }, func(string, string) {})
	if !errors.Is(err, chat.ErrEnded) || len(events) != 2 {
		t.Fatal(err, len(events))
	}
	if e := events[0]; e.Amount == nil || e.Amount.Decimal != "12.000001" || e.Amount.Currency != "CNY" || e.Text != "你好" || e.Kind != "super_chat" {
		t.Fatal(e)
	}
	if e := events[1]; e.RelatedID != "p" || e.Kind != "deletion" {
		t.Fatal(e)
	}
}
func TestGRPCSticker(t *testing.T) {
	kind := pb.LiveChatMessageSnippet_TypeWrapper_SUPER_STICKER_EVENT
	item := &pb.LiveChatMessage{Id: proto.String("s"), Snippet: &pb.LiveChatMessageSnippet{Type: &kind, DisplayedContent: &pb.LiveChatMessageSnippet_SuperStickerDetails{SuperStickerDetails: &pb.LiveChatSuperStickerDetails{AmountMicros: proto.Uint64(1000000), Currency: proto.String("JPY")}}}}
	var event chat.Event
	if grpcItem(item, "video", "room", func(e chat.Event) { event = e }) || event.Amount == nil || event.Amount.Decimal != "1" || event.Kind != "super_sticker" {
		b, _ := json.Marshal(event)
		t.Fatal(string(b))
	}
}

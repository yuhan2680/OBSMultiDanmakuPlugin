package youtube

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/chat"
	pb "github.com/yuhan2680/OBSMultiDanmakuPlugin/proto/youtube"
	"golang.org/x/oauth2"
	"google.golang.org/api/googleapi"
	yt "google.golang.org/api/youtube/v3"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/test/bufconn"
	"google.golang.org/protobuf/proto"
)

type testStream struct {
	pb.UnimplementedV3DataLiveChatMessageServiceServer
	t     *testing.T
	calls int
}

func TestProviderErrorsAreRedacted(t *testing.T) {
	for _, tc := range []struct {
		code   int
		reason string
		want   error
	}{
		{403, "forbidden", chat.ErrAction}, {403, "quotaExceeded", chat.ErrAction}, {403, "userRateLimitExceeded", chat.ErrLimited}, {429, "", chat.ErrLimited},
	} {
		raw := &googleapi.Error{Code: tc.code, Message: "private provider details", Body: "private chat", Errors: []googleapi.ErrorItem{{Reason: tc.reason, Message: "private details"}}}
		err := restError(t.Context(), raw)
		if !errors.Is(err, tc.want) || strings.Contains(err.Error(), "private") {
			t.Fatal(err)
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	err := restError(ctx, &googleapi.Error{Code: 429, Header: http.Header{"Retry-After": {"60"}}})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("retry delay ignored, got %v", err)
	}
}

func (s *testStream) StreamList(req *pb.LiveChatMessageListRequest, stream grpc.ServerStreamingServer[pb.LiveChatMessageListResponse]) error {
	md, _ := metadata.FromIncomingContext(stream.Context())
	if len(md["authorization"]) != 1 || md["authorization"][0] != "Bearer fixture" || req.GetLiveChatId() != "chat" || len(req.Part) != 3 {
		s.t.Error("stream request")
	}
	txt := pb.LiveChatMessageSnippet_TypeWrapper_TEXT_MESSAGE_EVENT
	response := &pb.LiveChatMessageListResponse{Items: []*pb.LiveChatMessage{{Id: proto.String("message-id"), Snippet: &pb.LiveChatMessageSnippet{Type: &txt, DisplayMessage: proto.String("弹幕🎉")}, AuthorDetails: &pb.LiveChatMessageAuthorDetails{DisplayName: proto.String("メイ")}}}}
	s.calls++
	if s.calls == 1 {
		if req.PageToken != nil {
			s.t.Error("unexpected initial cursor")
		}
		response.NextPageToken = proto.String("next")
	} else {
		if req.GetPageToken() != "next" {
			s.t.Error("lost cursor")
		}
		response.OfflineAt = proto.String("2026-01-01T00:00:00Z")
	}
	return stream.Send(response)
}

func TestStreamReopensWithCursorAndEnds(t *testing.T) {
	l := bufconn.Listen(1 << 18)
	s := grpc.NewServer()
	pb.RegisterV3DataLiveChatMessageServiceServer(s, &testStream{t: t})
	go s.Serve(l)
	defer s.Stop()
	conn, err := grpc.NewClient("passthrough:///test", grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) { return l.DialContext(ctx) }), grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	b := chat.NewBuffer()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	err = follow(ctx, pb.NewV3DataLiveChatMessageServiceClient(conn), bearer(oauth2.StaticTokenSource(&oauth2.Token{AccessToken: "fixture"})), "video", "chat", b.Publish, func(string, string) {}, nil)
	if !errors.Is(err, chat.ErrEnded) {
		t.Fatal(err)
	}
	history, _, done := b.Subscribe()
	defer done()
	if len(history) != 1 || history[0].Text != "弹幕🎉" || history[0].AuthorName != "メイ" || history[0].RoomID != "video" {
		t.Fatalf("history %#v", history)
	}
}

func TestVideoOwnershipAndInput(t *testing.T) {
	for _, raw := range []string{"abcdefghijk", "https://youtu.be/abcdefghijk", "https://www.youtube.com/watch?v=abcdefghijk", "https://youtube.com/live/abcdefghijk?x=1"} {
		id, err := videoID(raw)
		if err != nil || id != "abcdefghijk" {
			t.Fatal(raw)
		}
	}
	if _, err := videoID("https://example.com/watch?v=abcdefghijk"); !errors.Is(err, chat.ErrAction) {
		t.Fatal("unexpected host")
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/youtube/v3/channels":
			if r.URL.Query().Get("mine") != "true" {
				t.Error("ownership not requested")
			}
			fmt.Fprint(w, `{"items":[{"id":"mine"}]}`)
		case "/youtube/v3/videos":
			if r.URL.Query().Get("id") == "other" {
				fmt.Fprint(w, `{"items":[{"id":"other","snippet":{"channelId":"other"},"liveStreamingDetails":{"activeLiveChatId":"foreign"}}]}`)
			} else {
				fmt.Fprint(w, `{"items":[{"id":"mine","snippet":{"channelId":"mine"},"liveStreamingDetails":{"activeLiveChatId":"owned"}}]}`)
			}
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	api, err := yt.New(srv.Client())
	if err != nil {
		t.Fatal(err)
	}
	api.BasePath = srv.URL + "/"
	if room, channel, err := resolveSource(t.Context(), api, "mine", false); err != nil || room != "owned" || channel != "mine" {
		t.Fatal(room, channel, err)
	}
	for _, id := range []string{"other", "wrong-video"} {
		if _, ch, err := resolveSource(t.Context(), api, id, false); !errors.Is(err, chat.ErrAction) || ch != "" {
			t.Fatal("foreign source accepted")
		}
	}
}

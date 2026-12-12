package youtube

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/chat"
	pb "github.com/yuhan2680/OBSMultiDanmakuPlugin/proto/youtube"
	"golang.org/x/oauth2"
	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/durationpb"
)

type readGrant struct {
	t        *testing.T
	attempts int
	fail     bool
}

func (g *readGrant) Token() (*oauth2.Token, error) {
	v := "expired"
	if g.attempts > 0 {
		v = "renewed"
	}
	return &oauth2.Token{AccessToken: v}, nil
}
func (g *readGrant) Refresh(rejected string) (*oauth2.Token, error) {
	g.attempts++
	if rejected != "expired" || g.attempts != 1 {
		g.t.Fatal("duplicate renewal or wrong access token")
	}
	if g.fail {
		return nil, chat.ErrAction
	}
	return g.Token()
}

type checkedRead func(*http.Request) (*http.Response, error)

func (f checkedRead) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

type testReadBody struct {
	io.Reader
	closed bool
}

func (b *testReadBody) Close() error { b.closed = true; return nil }

func TestYouTubeReadRetry(t *testing.T) {
	for _, tc := range []struct {
		name, method                       string
		initial, want, refreshes, requests int
	}{
		{"normal", "GET", 200, 200, 0, 1}, {"get", "GET", 401, 200, 1, 2}, {"rejected twice", "GET", 401, 401, 1, 2},
		{"forbidden", "GET", 403, 403, 0, 1}, {"quota", "GET", 429, 429, 0, 1}, {"send once", "POST", 401, 401, 0, 1},
		{"body", "GET", 401, 401, 0, 1}, {"invalid grant", "GET", 401, 0, 1, 1}, {"cancel", "GET", 401, 0, 0, 1}, {"host", "GET", 401, 0, 0, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			target := "https://youtube.googleapis.com/youtube/v3/liveChat/messages?pageToken=next"
			if tc.name == "host" {
				target = "https://youtube.googleapis.com.invalid/watch"
			}
			var body io.Reader
			if tc.method == "POST" || tc.name == "body" {
				body = strings.NewReader("write")
			}
			req, err := http.NewRequestWithContext(ctx, tc.method, target, body)
			if err != nil {
				t.Fatal(err)
			}
			grant := &readGrant{t: t, fail: tc.name == "invalid grant"}
			var count int
			var first *testReadBody
			transport := youtubeTransport{source: grant, base: checkedRead(func(r *http.Request) (*http.Response, error) {
				count++
				if r.Body != nil {
					defer r.Body.Close()
				}
				code := tc.initial
				expected := "Bearer expired"
				if count == 2 {
					if !first.closed {
						t.Error("first response left open")
					}
					if tc.name != "rejected twice" {
						code = 200
					}
					expected = "Bearer renewed"
				}
				if r.URL.String() != target || r.Header.Get("Authorization") != expected || r.Method != tc.method {
					t.Fatal("request changed")
				}
				if tc.name == "cancel" {
					cancel()
				}
				b := &testReadBody{Reader: strings.NewReader("fixture")}
				if count == 1 {
					first = b
				}
				return &http.Response{StatusCode: code, Header: make(http.Header), Body: b}, nil
			})}
			res, err := transport.RoundTrip(req)
			got := 0
			if res != nil {
				got = res.StatusCode
				res.Body.Close()
			}
			if (tc.want == 0) != (err != nil) || got != tc.want || grant.attempts != tc.refreshes || count != tc.requests || req.Header.Get("Authorization") != "" || first != nil && !first.closed {
				t.Fatal("unexpected request outcome", got, err, count, grant.attempts)
			}
		})
	}
}

type pageScript func(context.Context, *pb.LiveChatMessageListRequest) (grpc.ServerStreamingClient[pb.LiveChatMessageListResponse], error)

func (f pageScript) StreamList(ctx context.Context, r *pb.LiveChatMessageListRequest, _ ...grpc.CallOption) (grpc.ServerStreamingClient[pb.LiveChatMessageListResponse], error) {
	return f(ctx, r)
}

type pageThenError struct {
	grpc.ServerStreamingClient[pb.LiveChatMessageListResponse]
	next    *pb.LiveChatMessageListResponse
	problem error
}

func (s *pageThenError) Recv() (*pb.LiveChatMessageListResponse, error) {
	if s.next == nil {
		return nil, s.problem
	}
	p := s.next
	s.next = nil
	return p, nil
}

func TestGRPCRefreshAndCursor(t *testing.T) {
	for _, test := range []string{"renew", "rejected twice", "forbidden", "denied grant", "public", "quota"} {
		t.Run(test, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
			defer cancel()
			source := &readGrant{t: t, fail: test == "denied grant"}
			auth := bearer(source)
			if test == "public" {
				auth = streamAuth{publicKey: "public-key"}
			}
			var attempts int
			state := ""
			client := pageScript(func(ctx context.Context, r *pb.LiveChatMessageListRequest) (grpc.ServerStreamingClient[pb.LiveChatMessageListResponse], error) {
				attempts++
				md, _ := metadata.FromOutgoingContext(ctx)
				if test == "public" {
					if strings.Join(md.Get("x-goog-api-key"), "") != "public-key" || len(md.Get("authorization")) > 0 {
						t.Fatal("public authorization mixed")
					}
				} else {
					want := "Bearer expired"
					if attempts > 1 {
						want = "Bearer renewed"
					}
					if strings.Join(md.Get("authorization"), "") != want {
						t.Fatal("stale credential")
					}
				}
				failure := status.New(codes.Unauthenticated, "private reason")
				if test == "forbidden" {
					failure = status.New(codes.PermissionDenied, "private reason")
				}
				if test == "quota" {
					failure, _ = failure.WithDetails(&errdetails.ErrorInfo{Reason: "quotaExceeded"})
				}
				if attempts == 1 {
					return &pageThenError{next: &pb.LiveChatMessageListResponse{NextPageToken: proto.String("continue")}, problem: failure.Err()}, nil
				}
				if attempts > 2 || r.GetPageToken() != "continue" || state != "RETRY_WAIT" {
					t.Fatal("lost cursor or unbounded renewal", state)
				}
				if test == "rejected twice" {
					return nil, failure.Err()
				}
				return &pageThenError{next: &pb.LiveChatMessageListResponse{OfflineAt: proto.String("closed")}}, nil
			})
			err := follow(ctx, client, auth, "video", "room", func(chat.Event) {}, func(s, _ string) { state = s }, func(string) error { t.Fatal("did not expect REST fallback"); return nil })
			want, requests, renewals := chat.ErrAction, 1, 0
			switch test {
			case "renew":
				want, requests, renewals = chat.ErrEnded, 2, 1
			case "rejected twice":
				requests, renewals = 2, 1
			case "denied grant":
				renewals = 1
			}
			if !errors.Is(err, want) || strings.Contains(err.Error(), "private reason") || attempts != requests || source.attempts != renewals {
				t.Fatal(err, attempts, source.attempts)
			}
		})
	}
}

func TestGRPCInactiveBeforeDelay(t *testing.T) {
	for _, test := range []string{"fallback", "empty eof"} {
		t.Run(test, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
			defer cancel()
			problem := error(io.EOF)
			want := "RETRY_WAIT"
			if test == "fallback" {
				st, _ := status.New(codes.Unavailable, "fixture").WithDetails(&errdetails.RetryInfo{RetryDelay: durationpb.New(time.Second)})
				problem = st.Err()
				want = "CONNECTING"
			}
			state := "CONNECTED"
			start := time.Now()
			err := follow(ctx, failedStream{problem}, bearer(&readGrant{t: t}), "video", "room", func(chat.Event) {}, func(s, _ string) { state = s; cancel() }, func(string) error { t.Fatal("fell back after cancellation"); return nil })
			if !errors.Is(err, context.Canceled) || time.Since(start) >= time.Second || state != want {
				t.Fatal("still counted as connected", err, state)
			}
		})
	}
}

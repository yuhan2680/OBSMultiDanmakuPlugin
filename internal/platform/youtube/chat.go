package youtube

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"math/rand/v2"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/chat"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/platform/oauth"
	pb "github.com/yuhan2680/OBSMultiDanmakuPlugin/proto/youtube"
	"golang.org/x/oauth2"
	"google.golang.org/api/googleapi"
	yt "google.golang.org/api/youtube/v3"
	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
)

var idPattern = regexp.MustCompile("^[A-Za-z0-9_-]{11}$")

func videoID(s string) (string, error) {
	s = strings.TrimSpace(s)
	if idPattern.MatchString(s) {
		return s, nil
	}
	u, err := url.Parse(s)
	if err == nil && u.Scheme == "https" && u.User == nil && u.Port() == "" {
		path := strings.Trim(u.Path, "/")
		var id string
		switch strings.ToLower(u.Hostname()) {
		case "youtu.be":
			id = path
		case "youtube.com", "www.youtube.com", "m.youtube.com":
			if path == "watch" {
				id = u.Query().Get("v")
			} else if strings.HasPrefix(path, "live/") {
				id = strings.TrimPrefix(path, "live/")
			}
		}
		if idPattern.MatchString(id) {
			return id, nil
		}
	}
	return "", fmt.Errorf("请填写 YouTube 直播视频 ID 或直播链接：%w", chat.ErrAction)
}

func resolve(ctx context.Context, api *yt.Service, id string) (string, error) {
	owners, err := api.Channels.List([]string{"id"}).Mine(true).MaxResults(50).Context(ctx).Do()
	if err != nil {
		return "", restError(ctx, err)
	}
	videos, err := api.Videos.List([]string{"snippet", "liveStreamingDetails"}).Id(id).Context(ctx).Do()
	if err != nil {
		return "", restError(ctx, err)
	}
	if len(videos.Items) != 1 || videos.Items[0] == nil || videos.Items[0].Snippet == nil {
		return "", fmt.Errorf("未找到该直播视频，请检查视频 ID 和账户：%w", chat.ErrAction)
	}
	video := videos.Items[0]
	owned := false
	for _, ch := range owners.Items {
		if ch != nil && ch.Id != "" && ch.Id == video.Snippet.ChannelId {
			owned = true
			break
		}
	}
	if !owned {
		return "", fmt.Errorf("该视频不属于当前授权频道，请切换账户或视频：%w", chat.ErrAction)
	}
	d := video.LiveStreamingDetails
	switch {
	case d != nil && d.ActualEndTime != "":
		return "", fmt.Errorf("直播已结束：%w", chat.ErrEnded)
	case d != nil && d.ActiveLiveChatId != "":
		return d.ActiveLiveChatId, nil
	case video.Snippet.LiveBroadcastContent == "upcoming":
		return "", fmt.Errorf("直播尚未开始，正在等待聊天室：%w", chat.ErrWaiting)
	case d == nil && video.Snippet.LiveBroadcastContent != "live":
		return "", fmt.Errorf("该视频没有直播聊天室：%w", chat.ErrAction)
	default:
		return "", fmt.Errorf("聊天室不可用，请检查 YouTube Studio 直播聊天设置：%w", chat.ErrAction)
	}
}

func restError(ctx context.Context, err error) error {
	var e *googleapi.Error
	if errors.As(err, &e) {
		limited := e.Code == 429
		for _, detail := range e.Errors {
			if detail.Reason == "userRateLimitExceeded" || detail.Reason == "rateLimitExceeded" {
				limited = true
			}
			if detail.Reason == "quotaExceeded" || detail.Reason == "dailyLimitExceeded" {
				return fmt.Errorf("YouTube API 配额不足，请在 Google Cloud 检查配额：%w", chat.ErrAction)
			}
		}
		if limited {
			hint := e.Header.Get("Retry-After")
			var delay time.Duration
			if seconds, err := strconv.ParseUint(hint, 10, 31); err == nil {
				delay = time.Duration(seconds) * time.Second
			} else if until, err := http.ParseTime(hint); err == nil {
				delay = time.Until(until)
			}
			if delay > 0 {
				select {
				case <-ctx.Done():
					return ctx.Err()
				case <-time.After(delay):
				}
			}
			return fmt.Errorf("YouTube 请求受限，稍后重试：%w", chat.ErrLimited)
		}
		if e.Code == 401 || e.Code == 403 {
			return fmt.Errorf("请检查 YouTube Data API 权限并重新授权：%w", chat.ErrAction)
		}
	}
	if errors.Is(err, chat.ErrAction) {
		return fmt.Errorf("无法读取授权凭据，请检查凭据库并重新授权：%w", chat.ErrAction)
	}
	return errors.New("暂时无法读取 YouTube 直播信息")
}

type metadataTransport struct{}

func (metadataTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	resp, err := http.DefaultTransport.RoundTrip(req)
	if err == nil {
		resp.Body = http.MaxBytesReader(nil, resp.Body, 1<<20)
	}
	return resp, err
}

func Run(ctx context.Context, c chat.Config, emit func(chat.Event), state func(string, string)) error {
	id, err := videoID(c.Room)
	if err != nil {
		return err
	}
	source := &oauth.Source{Ctx: ctx, Settings: c, Config: config(c)}
	if _, err = source.Token(); err != nil {
		return err
	}
	// The provided credentialed HTTP client suppresses redirects and bounds REST
	// I/O. No discovery or metadata-server credentials are consulted.
	client := *oauth.HTTP
	client.Transport = &oauth2.Transport{Source: source, Base: metadataTransport{}}
	api, err := yt.New(&client)
	if err != nil {
		return errors.New("无法初始化 YouTube 客户端")
	}
	room, err := resolve(ctx, api, id)
	if err != nil {
		return err
	}
	conn, err := grpc.NewClient("dns:///youtube.googleapis.com:443", grpc.WithTransportCredentials(credentials.NewTLS(&tls.Config{MinVersion: tls.VersionTLS12})), grpc.WithDefaultCallOptions(grpc.MaxCallRecvMsgSize(4<<20)))
	if err != nil {
		return errors.New("无法初始化 YouTube 聊天连接")
	}
	defer conn.Close()
	return follow(ctx, pb.NewV3DataLiveChatMessageServiceClient(conn), source, id, room, emit, state)
}

func follow(ctx context.Context, client pb.V3DataLiveChatMessageServiceClient, source oauth2.TokenSource, video, room string, emit func(chat.Event), state func(string, string)) error {
	request := &pb.LiveChatMessageListRequest{LiveChatId: proto.String(room), Part: []string{"id", "snippet", "authorDetails"}}
	backoff := time.Second
	for ctx.Err() == nil {
		token, err := source.Token()
		if err != nil {
			return err
		}
		rpc, cancel := context.WithTimeout(metadata.AppendToOutgoingContext(ctx, "authorization", "Bearer "+token.AccessToken), 30*time.Second)
		start := time.Now()
		stream, err := client.StreamList(rpc, request)
		progress := false
		for err == nil {
			var res *pb.LiveChatMessageListResponse
			res, err = stream.Recv()
			if err != nil {
				break
			}
			state("CONNECTED", "")
			if next := res.GetNextPageToken(); next != "" {
				progress = progress || next != request.GetPageToken()
				request.PageToken = proto.String(next)
			}
			ended := res.GetOfflineAt() != ""
			for _, item := range res.GetItems() {
				s := item.GetSnippet()
				if s == nil {
					continue
				}
				if s.GetType() == pb.LiveChatMessageSnippet_TypeWrapper_CHAT_ENDED_EVENT {
					ended = true
					continue
				}
				if item.GetId() == "" || s.GetLiveChatId() != "" && s.GetLiveChatId() != room {
					continue
				}
				text, kind := s.GetDisplayMessage(), "unknown"
				if s.GetType() == pb.LiveChatMessageSnippet_TypeWrapper_TEXT_MESSAGE_EVENT {
					kind = "text"
					if msg := s.GetTextMessageDetails().GetMessageText(); msg != "" {
						text = msg
					}
				}
				if text == "" {
					continue
				}
				a := item.GetAuthorDetails()
				published, _ := time.Parse(time.RFC3339Nano, s.GetPublishedAt())
				emit(chat.Event{Platform: "youtube", RoomID: video, EventID: item.GetId(), Kind: kind, AuthorID: a.GetChannelId(), AuthorName: a.GetDisplayName(), Text: text, PublishedAt: published, ReceivedAt: time.Now().UTC()})
			}
			if ended {
				cancel()
				return fmt.Errorf("YouTube 聊天已结束：%w", chat.ErrEnded)
			}
		}
		cancel()
		if ctx.Err() != nil {
			return ctx.Err()
		}
		delay := 250 * time.Millisecond
		normal := errors.Is(err, io.EOF) || status.Code(err) == codes.DeadlineExceeded && progress
		var minimumDelay time.Duration
		if !normal {
			for _, detail := range status.Convert(err).Details() {
				switch d := detail.(type) {
				case *errdetails.RetryInfo:
					minimumDelay = max(minimumDelay, d.GetRetryDelay().AsDuration())
				case *errdetails.ErrorInfo:
					switch strings.ToLower(d.GetReason()) {
					case "livechatended", "live_chat_ended":
						return fmt.Errorf("YouTube 聊天已结束：%w", chat.ErrEnded)
					case "livechatdisabled", "live_chat_disabled":
						return fmt.Errorf("请在 YouTube Studio 中启用直播聊天：%w", chat.ErrAction)
					case "quotaexceeded", "quota_exceeded":
						return fmt.Errorf("YouTube API 配额不足，请在 Google Cloud 检查配额：%w", chat.ErrAction)
					}
				}
			}
			switch status.Code(err) {
			case codes.Unauthenticated, codes.PermissionDenied:
				return fmt.Errorf("请检查直播聊天权限与配额并重新授权：%w", chat.ErrAction)
			case codes.NotFound, codes.FailedPrecondition:
				return fmt.Errorf("YouTube 聊天已关闭或不再可用：%w", chat.ErrEnded)
			case codes.InvalidArgument:
				return fmt.Errorf("YouTube 拒绝请求，请检查视频并重新连接：%w", chat.ErrAction)
			}
			state("RETRY_WAIT", "YouTube 聊天连接中断或请求受限，正在重连")
		}
		if !normal || !progress && time.Since(start) < time.Second {
			delay = backoff + time.Duration(rand.Int64N(int64(backoff)/4))
			backoff = min(backoff*2, 24*time.Second)
		} else {
			backoff = time.Second
		}
		delay = max(delay, minimumDelay)
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(delay):
		}
	}
	return ctx.Err()
}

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

func resolve(ctx context.Context, api *yt.Service, id string, publicOnly bool) (string, error) {
	room, _, err := resolveSource(ctx, api, id, publicOnly)
	return room, err
}
func resolveSource(ctx context.Context, api *yt.Service, id string, publicOnly bool) (room, channel string, err error) {
	owners, err := ownedChannels(ctx, api)
	if err != nil {
		return "", "", err
	}
	videos, err := api.Videos.List([]string{"snippet", "liveStreamingDetails", "status"}).Id(id).Context(ctx).Do()
	if err != nil {
		return "", "", restError(ctx, err)
	}
	if len(videos.Items) != 1 || videos.Items[0] == nil || videos.Items[0].Id != id || videos.Items[0].Snippet == nil {
		return "", "", fmt.Errorf("未找到该直播视频，请检查视频 ID 和账户：%w", chat.ErrAction)
	}
	video := videos.Items[0]
	if !owners[video.Snippet.ChannelId] {
		return "", "", fmt.Errorf("该视频不属于当前授权频道，请切换账户或视频：%w", chat.ErrAction)
	}
	if publicOnly && (video.Status == nil || video.Status.PrivacyStatus != "public") {
		return "", "", fmt.Errorf("公开 API Key 读取仅适用于授权频道的公开直播，请检查场次可见性：%w", chat.ErrAction)
	}
	d := video.LiveStreamingDetails
	switch {
	case d != nil && d.ActualEndTime != "":
		return "", "", fmt.Errorf("直播已结束：%w", chat.ErrEnded)
	case d != nil && d.ActiveLiveChatId != "":
		return d.ActiveLiveChatId, video.Snippet.ChannelId, nil
	case video.Snippet.LiveBroadcastContent == "upcoming":
		return "", "", fmt.Errorf("直播尚未开始，正在等待聊天室：%w", chat.ErrWaiting)
	case d == nil && video.Snippet.LiveBroadcastContent != "live":
		return "", "", fmt.Errorf("该视频没有直播聊天室：%w", chat.ErrAction)
	default:
		return "", "", fmt.Errorf("聊天室不可用，请检查 YouTube Studio 直播聊天设置：%w", chat.ErrAction)
	}
}

func restError(ctx context.Context, err error) error {
	var e *googleapi.Error
	if errors.As(err, &e) {
		limited := e.Code == 429
		for _, detail := range e.Errors {
			if detail.Reason == "liveChatEnded" {
				return fmt.Errorf("YouTube 聊天已结束：%w", chat.ErrEnded)
			}
			if detail.Reason == "liveChatDisabled" {
				return fmt.Errorf("请在 YouTube Studio 启用直播聊天：%w", chat.ErrAction)
			}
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
		if e.Code == 400 || e.Code == 404 {
			return fmt.Errorf("YouTube 拒绝了房间或续页参数，请检查直播状态后重新连接：%w", chat.ErrAction)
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

func authorizedAPI(ctx context.Context, c chat.Config) (*yt.Service, *oauth.Source, error) {
	source := &oauth.Source{Ctx: ctx, Settings: c, Config: config(c)}
	if _, err := source.Token(); err != nil {
		return nil, nil, err
	}
	// The provided credentialed HTTP client suppresses redirects and bounds REST
	// I/O. No discovery or metadata-server credentials are consulted.
	client := *oauth.HTTP
	client.Transport = &oauth2.Transport{Source: source, Base: metadataTransport{}}
	api, err := yt.New(&client)
	if err != nil {
		return nil, nil, errors.New("无法初始化 YouTube 客户端")
	}
	return api, source, nil
}
func Run(ctx context.Context, c chat.Config, emit func(chat.Event), state func(string, string)) error {
	if c.Mode != "" && c.Mode != "official" {
		return fmt.Errorf("当前项目缺少 YouTube 授权的网页聊天接口，请选择官方协议：%w", chat.ErrAction)
	}
	api, source, err := authorizedAPI(ctx, c)
	if err != nil {
		return err
	}
	// Only a reviewed distributor's client requests a fresh provider-bound
	// credential before resolving channel ownership with that same credential.
	verifiedClient := false
	if c.VerifiedYouTubeSource != nil && !c.PublicAPIKey && chat.ReviewedMixClient(c.ClientID) {
		if current, e := source.Token(); e == nil {
			_, e = source.Refresh(current.AccessToken)
			verifiedClient = e == nil
		}
	}
	id, err := selectVideo(ctx, api, c.Room)
	if err != nil {
		return err
	}
	room, channel, err := resolveSource(ctx, api, id, c.PublicAPIKey)
	if err != nil {
		return err
	}
	if c.VerifiedYouTubeSource != nil {
		c.VerifiedYouTubeSource(channel, id, verifiedClient)
	}
	auth := bearer(source)
	if c.PublicAPIKey {
		key := c.Secret("apiKey")
		if key == "" || strings.ContainsAny(key, "\r\n") {
			return fmt.Errorf("请填写用于公开直播聊天的 API Key：%w", chat.ErrAction)
		}
		client := *oauth.HTTP
		client.Transport = apiKeyTransport{key: key}
		api, err = yt.New(&client)
		if err != nil {
			return errors.New("无法初始化 YouTube 公开聊天客户端")
		}
		auth = func(ctx context.Context) (context.Context, error) {
			return metadata.AppendToOutgoingContext(ctx, "x-goog-api-key", key), nil
		}
	}
	conn, err := grpc.NewClient("dns:///youtube.googleapis.com:443", grpc.WithTransportCredentials(credentials.NewTLS(&tls.Config{MinVersion: tls.VersionTLS12})), grpc.WithDefaultCallOptions(grpc.MaxCallRecvMsgSize(4<<20)))
	if err != nil {
		return errors.New("无法初始化 YouTube 聊天连接")
	}
	defer conn.Close()
	var fallback func(string) error
	if c.RESTFallback {
		fallback = func(cursor string) error { return pollChat(ctx, api, id, room, cursor, emit, state) }
	}
	return follow(ctx, pb.NewV3DataLiveChatMessageServiceClient(conn), auth, id, room, emit, state, fallback)
}

type apiKeyTransport struct{ key string }

func (t apiKeyTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	if r.URL.Scheme != "https" || !(r.URL.Hostname() == "youtube.googleapis.com" || r.URL.Hostname() == "www.googleapis.com") {
		return nil, errors.New("公开聊天 API 地址无效")
	}
	request := r.Clone(r.Context())
	request.Header.Set("X-Goog-Api-Key", t.key)
	return (metadataTransport{}).RoundTrip(request)
}

type streamAuth func(context.Context) (context.Context, error)

func bearer(s oauth2.TokenSource) streamAuth {
	return func(ctx context.Context) (context.Context, error) {
		token, err := s.Token()
		if err != nil {
			return nil, err
		}
		return metadata.AppendToOutgoingContext(ctx, "authorization", "Bearer "+token.AccessToken), nil
	}
}
func follow(ctx context.Context, client pb.V3DataLiveChatMessageServiceClient, auth streamAuth, video, room string, emit func(chat.Event), state func(string, string), fallback func(string) error) error {
	request := &pb.LiveChatMessageListRequest{LiveChatId: proto.String(room), Part: []string{"id", "snippet", "authorDetails"}}
	backoff := time.Second
	for ctx.Err() == nil {
		authCtx, err := auth(ctx)
		if err != nil {
			return err
		}
		rpc, cancel := context.WithTimeout(authCtx, 30*time.Second)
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
				if grpcItem(item, video, room, emit) {
					ended = true
				}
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
			restricted := false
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
					case "ratelimitexceeded", "userratelimitexceeded", "rate_limit_exceeded":
						restricted = true
					}
				}
			}
			switch status.Code(err) {
			case codes.Unavailable, codes.Unimplemented:
				if fallback != nil && !restricted {
					if minimumDelay > 0 {
						select {
						case <-ctx.Done():
							return ctx.Err()
						case <-time.After(minimumDelay):
						}
					}
					state("CONNECTING", "gRPC 暂不可用，切换官方 REST 轮询")
					return fallback(request.GetPageToken())
				}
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

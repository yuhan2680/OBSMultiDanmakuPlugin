package youtube

import (
	"context"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/chat"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/media"
	yt "google.golang.org/api/youtube/v3"
)

// Ingest resolves the bound ingestion stream of an owned broadcast. Callers
// store both returned values in the credential vault; never render them.
func Ingest(ctx context.Context, c chat.Config, rawID string) (string, string, error) {
	base, key, _, err := ResolveIngest(ctx, c, rawID)
	return base, key, err
}

// ResolveIngest also identifies the broadcast so a subsequent chat connection
// stays on the same video, including when it was selected before going live.
func ResolveIngest(ctx context.Context, c chat.Config, rawID string) (string, string, string, error) {
	if !c.IngestAccess {
		return "", "", "", fmt.Errorf("请先允许获取此频道的推流设置：%w", chat.ErrAction)
	}
	api, _, err := authorizedAPI(ctx, c)
	if err != nil {
		return "", "", "", err
	}
	if strings.TrimSpace(rawID) == "" {
		rawID = c.Room
	}
	id, err := selectVideo(ctx, api, rawID, true)
	if err != nil {
		return "", "", "", err
	}
	base, key, err := ingestFor(ctx, api, id)
	return base, key, id, err
}
func ingestFor(ctx context.Context, api *yt.Service, id string) (string, string, error) {
	owners, err := ownedChannels(ctx, api)
	if err != nil {
		return "", "", err
	}
	list, err := api.LiveBroadcasts.List([]string{"id", "snippet", "contentDetails"}).Id(id).Context(ctx).Do()
	if err != nil {
		return "", "", restError(ctx, err)
	}
	if len(list.Items) != 1 {
		return "", "", fmt.Errorf("未找到授权频道的直播场次：%w", chat.ErrAction)
	}
	b := list.Items[0]
	if b == nil || b.Id != id || b.Snippet == nil || !owners[b.Snippet.ChannelId] || b.ContentDetails == nil || b.ContentDetails.BoundStreamId == "" {
		return "", "", fmt.Errorf("请先在自己的 YouTube Studio 直播场次绑定串流密钥：%w", chat.ErrAction)
	}
	streams, err := api.LiveStreams.List([]string{"id", "snippet", "cdn"}).Id(b.ContentDetails.BoundStreamId).Context(ctx).Do()
	if err != nil {
		return "", "", restError(ctx, err)
	}
	if len(streams.Items) != 1 {
		return "", "", fmt.Errorf("YouTube 未返回该直播已绑定的推流配置：%w", chat.ErrAction)
	}
	stream := streams.Items[0]
	if stream == nil || stream.Id != b.ContentDetails.BoundStreamId || stream.Snippet == nil || stream.Snippet.ChannelId != b.Snippet.ChannelId || stream.Cdn == nil || stream.Cdn.IngestionType != "rtmp" || stream.Cdn.IngestionInfo == nil {
		return "", "", fmt.Errorf("该场次缺少同一频道的 RTMP 推流配置：%w", chat.ErrAction)
	}
	info := stream.Cdn.IngestionInfo
	server := info.RtmpsIngestionAddress
	if server == "" {
		server = info.IngestionAddress
	}
	if info.StreamName == "" || media.ValidateTarget("youtube", server, info.StreamName) != nil {
		return "", "", fmt.Errorf("YouTube 返回的推流地址或串流名不适用，请检查 Studio：%w", chat.ErrAction)
	}
	return server, info.StreamName, nil
}

// VerifyPrivateSource obtains a fresh grant for the configured Google client
// before checking the currently connected video against the OAuth account.
func VerifyPrivateSource(ctx context.Context, c chat.Config, expected chat.MixCandidate) error {
	if c.PublicAPIKey || c.ClientID != expected.Client || expected.Connection == "" {
		return chat.ErrMixSource
	}
	api, source, err := authorizedAPI(ctx, c)
	if err != nil {
		return err
	}
	current, err := source.Token()
	if err != nil {
		return err
	}
	if _, err = source.Refresh(current.AccessToken); err != nil {
		return err
	}
	_, owner, err := resolveSource(ctx, api, expected.Video, false)
	if err != nil {
		return err
	}
	if owner != expected.Channel {
		return chat.ErrMixSource
	}
	return nil
}

// Send is invoked only for an operator-initiated message. A delivery attempt
// is never retried; after a timeout the server may already have accepted it.
func Send(ctx context.Context, c chat.Config, text string) error {
	if !c.SendEnabled {
		return fmt.Errorf("请先启用 YouTube 消息发送并重新授权：%w", chat.ErrAction)
	}
	if strings.TrimSpace(text) == "" || !utf8.ValidString(text) || utf8.RuneCountInString(text) > 200 {
		return fmt.Errorf("YouTube 消息需要 1 到 200 个字符：%w", chat.ErrAction)
	}
	api, _, err := authorizedAPI(ctx, c)
	if err != nil {
		return err
	}
	id, err := selectVideo(ctx, api, c.Room, false)
	if err != nil {
		return err
	}
	room, err := resolve(ctx, api, id, false)
	if err != nil {
		return err
	}
	return insertText(ctx, api, room, text)
}
func insertText(ctx context.Context, api *yt.Service, room, text string) error {
	msg := &yt.LiveChatMessage{Snippet: &yt.LiveChatMessageSnippet{LiveChatId: room, Type: "textMessageEvent", TextMessageDetails: &yt.LiveChatTextMessageDetails{MessageText: text}}}
	_, err := api.LiveChatMessages.Insert([]string{"snippet"}, msg).Context(ctx).Do()
	if err != nil {
		return restError(ctx, err)
	}
	return nil
}

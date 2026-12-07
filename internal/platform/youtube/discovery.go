package youtube

import (
	"context"
	"fmt"
	"strings"

	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/chat"
	yt "google.golang.org/api/youtube/v3"
)

type Broadcast struct {
	ID     string `json:"id"`
	Title  string `json:"title"`
	Status string `json:"status"`
}

func selectVideo(ctx context.Context, api *yt.Service, room string, upcoming bool) (string, error) {
	if strings.TrimSpace(room) != "" {
		return videoID(room)
	}
	statuses := []string{"active"}
	if upcoming {
		statuses = append(statuses, "upcoming")
	}
	list, err := broadcastList(ctx, api, statuses)
	if err != nil {
		return "", err
	}
	switch len(list) {
	case 0:
		if upcoming {
			return "", fmt.Errorf("请先在 YouTube Studio 创建直播并绑定串流密钥：%w", chat.ErrAction)
		}
		return "", fmt.Errorf("当前授权频道尚未开播：%w", chat.ErrWaiting)
	case 1:
		return list[0].ID, nil
	default:
		return "", fmt.Errorf("频道有多场直播，请在设置中选择场次：%w", chat.ErrAction)
	}
}

// Broadcasts returns live then upcoming broadcasts on the authorized channel.
func Broadcasts(ctx context.Context, c chat.Config) ([]Broadcast, error) {
	api, _, err := authorizedAPI(ctx, c)
	if err != nil {
		return nil, err
	}
	return broadcastList(ctx, api, []string{"active", "upcoming"})
}
func ownedChannels(ctx context.Context, api *yt.Service) (map[string]bool, error) {
	page, err := api.Channels.List([]string{"id"}).Mine(true).MaxResults(50).Context(ctx).Do()
	if err != nil {
		return nil, restError(ctx, err)
	}
	owners := make(map[string]bool, len(page.Items))
	for _, ch := range page.Items {
		if ch != nil && ch.Id != "" {
			owners[ch.Id] = true
		}
	}
	if len(owners) == 0 {
		return nil, fmt.Errorf("授权账号没有可用的 YouTube 频道：%w", chat.ErrAction)
	}
	return owners, nil
}
func broadcastList(ctx context.Context, api *yt.Service, statuses []string) ([]Broadcast, error) {
	owners, err := ownedChannels(ctx, api)
	if err != nil {
		return nil, err
	}
	out := []Broadcast{}
	seen := map[string]bool{}
	for _, status := range statuses {
		// The API allows exactly one filter (broadcastStatus, id or mine).
		// Filter returned channel IDs against channels.list(mine=true) before
		// exposing any metadata in the private console.
		request := api.LiveBroadcasts.List([]string{"id", "snippet"}).BroadcastStatus(status).BroadcastType("all").MaxResults(50).Context(ctx)
		for page := 0; ; page++ {
			if page >= 5 {
				return nil, fmt.Errorf("频道场次过多，请手动填写视频 ID：%w", chat.ErrAction)
			}
			res, err := request.Do()
			if err != nil {
				return nil, restError(ctx, err)
			}
			for _, b := range res.Items {
				if b == nil || b.Snippet == nil || !idPattern.MatchString(b.Id) || !owners[b.Snippet.ChannelId] || seen[b.Id] {
					continue
				}
				out = append(out, Broadcast{ID: b.Id, Title: b.Snippet.Title, Status: status})
				seen[b.Id] = true
			}
			if res.NextPageToken == "" {
				break
			}
			request.PageToken(res.NextPageToken)
		}
	}
	return out, nil
}

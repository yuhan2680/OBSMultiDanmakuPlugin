package youtube

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/chat"
	"google.golang.org/api/googleapi"
	yt "google.golang.org/api/youtube/v3"
)

func pollChat(ctx context.Context, api *yt.Service, video, room, cursor string, emit func(chat.Event), state func(string, string)) error {
	backoff := time.Second
	for {
		call := api.LiveChatMessages.List(room, []string{"id", "snippet", "authorDetails"}).MaxResults(200).Context(ctx)
		if cursor != "" {
			call.PageToken(cursor)
		}
		page, err := call.Do()
		if err != nil {
			var apiError *googleapi.Error
			if cursor != "" && errors.As(err, &apiError) && len(apiError.Errors) > 0 && apiError.Errors[0].Reason == "invalidPageToken" {
				// A page token can expire or be rejected after a transport
				// switch. The session buffer deduplicates a new initial page.
				cursor = ""
			} else {
				err = restError(ctx, err)
				if ctx.Err() != nil {
					return ctx.Err()
				}
				if errors.Is(err, chat.ErrAction) || errors.Is(err, chat.ErrEnded) {
					return err
				}
			}
			state("RETRY_WAIT", "官方 REST 轮询暂时无法读取，正在等待重连")
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(backoff):
			}
			backoff = min(backoff*2, 30*time.Second)
			continue
		}
		backoff = time.Second
		state("CONNECTED", "使用官方 REST 轮询")
		ended := page.OfflineAt != ""
		for _, item := range page.Items {
			if restItem(item, video, room, emit) {
				ended = true
			}
		}
		if ended {
			return fmt.Errorf("YouTube 聊天已结束：%w", chat.ErrEnded)
		}
		cursor = page.NextPageToken
		interval := page.PollingIntervalMillis
		if interval <= 0 {
			interval = 5000
		}
		if interval > int64(24*time.Hour/time.Millisecond) {
			return fmt.Errorf("YouTube 要求长时间暂停轮询，请稍后手动连接：%w", chat.ErrAction)
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(time.Duration(interval) * time.Millisecond):
		}
	}
}

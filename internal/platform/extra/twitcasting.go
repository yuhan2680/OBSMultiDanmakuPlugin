package extra

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/chat"
)

const tcBase = "https://apiv2.twitcasting.tv"

var tcID = regexp.MustCompile("^[1-9][0-9]{0,31}$")

type tcReader struct {
	http                            *http.Client
	id, secret, room, movie, cursor string
	grant                           *TwitGrant
	giftCursor                      string
	recentGifts                     map[string]struct{}
}

func (t *tcReader) get(ctx context.Context, path string, v any) error {
	req, err := http.NewRequestWithContext(ctx, "GET", tcBase+path, nil)
	if err != nil {
		return protocolError
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("X-Api-Version", "2.0")
	if t.grant != nil {
		if !time.Now().Before(t.grant.expires) {
			return chat.ErrCreatorInvalid
		}
		req.Header.Set("Authorization", "Bearer "+t.grant.token)
	} else {
		req.SetBasicAuth(t.id, t.secret)
	}
	res, err := t.http.Do(req)
	if err != nil {
		return errors.New("TwitCasting 暂时无法连接")
	}
	defer res.Body.Close()
	switch {
	case res.StatusCode == 404:
		if path == "/gifts" || strings.HasPrefix(path, "/gifts?") || path == "/verify_credentials" || path == "/rtmp_url" {
			return fmt.Errorf("TwitCasting 未找到对应的授权资源，请核对权限：%w", chat.ErrAction)
		}
		if t.movie != "" {
			return chat.ErrEnded
		}
		return chat.ErrWaiting
	case res.StatusCode == 429:
		return fmt.Errorf("TwitCasting 配额已用尽，请稍后重试或手动选择浏览器扩展：%w", chat.ErrAction)
	case res.StatusCode == 401 && t.grant != nil:
		return chat.ErrCreatorInvalid
	case res.StatusCode == 403 && path == "/rtmp_url":
		return fmt.Errorf("TwitCasting 无法获取推流信息，请检查 Broadcast 权限和直播资格：%w", chat.ErrAction)
	case res.StatusCode == 401 || res.StatusCode == 403:
		return fmt.Errorf("请核对 TwitCasting 应用凭据和读取权限：%w", chat.ErrAction)
	case res.StatusCode >= 500:
		return errors.New("TwitCasting 服务暂不可用")
	case res.StatusCode != 200:
		return protocolError
	}
	raw, err := io.ReadAll(io.LimitReader(res.Body, (2<<20)+1))
	if err != nil || len(raw) > 2<<20 || json.Unmarshal(raw, v) != nil {
		return protocolError
	}
	return nil
}

func (t *tcReader) status(ctx context.Context) error {
	var reply struct {
		Movie struct {
			ID        string
			Owner     string `json:"user_id"`
			Live      bool   `json:"is_live"`
			Protected bool   `json:"is_protected"`
		}
	}
	if err := t.get(ctx, "/users/"+url.PathEscape(t.room)+"/current_live", &reply); err != nil {
		return err
	}
	if reply.Movie.Protected {
		return fmt.Errorf("仅支持公开的 TwitCasting 直播间：%w", chat.ErrAction)
	}
	if t.grant != nil && reply.Movie.Live && reply.Movie.Owner != t.grant.owner {
		return fmt.Errorf("TwitCasting 授权账号或应用与当前频道不一致，请核对后重试：%w", chat.ErrAction)
	}
	if t.movie != "" && (!reply.Movie.Live || t.movie != reply.Movie.ID) {
		return chat.ErrEnded
	}
	if !reply.Movie.Live {
		return chat.ErrWaiting
	}
	if !tcID.MatchString(reply.Movie.ID) {
		return protocolError
	}
	t.movie = reply.Movie.ID
	return nil
}

func (t *tcReader) comments(ctx context.Context, emit Emit) error {
	var reply struct {
		Movie    string `json:"movie_id"`
		Comments *[]struct {
			ID, Message string
			Created     int64
			User        struct{ ID, Name string } `json:"from_user"`
		}
	}
	path := "/movies/" + t.movie + "/comments?limit=50"
	if t.cursor != "" {
		path += "&slice_id=" + t.cursor
	}
	if err := t.get(ctx, path, &reply); err != nil {
		return err
	}
	if reply.Movie != t.movie || reply.Comments == nil || len(*reply.Comments) > 50 {
		return protocolError
	}
	page := *reply.Comments
	// Responses are newest first. IDs are opaque decimal strings and may
	// exceed JavaScript's integer precision. Never infer a deletion from absence.
	for i := len(page) - 1; i >= 0; i-- {
		c := page[i]
		if !tcID.MatchString(c.ID) || !tcNewer(c.ID, t.cursor) {
			continue
		}
		t.cursor = c.ID
		if strings.TrimSpace(c.Message) == "" {
			continue
		}
		e := chat.Event{RoomID: t.room, EventID: t.movie + "/" + c.ID, Kind: "text", AuthorName: c.User.Name, AuthorID: c.User.ID, Text: c.Message}
		if c.Created > 0 {
			e.PublishedAt = time.Unix(c.Created, 0).UTC()
		}
		emit(e)
	}
	return nil
}

// TwitCasting uses app-level Basic authentication for public API v2 reads.
// No tokens in query strings and no reuse of another platform's account.
func TwitCasting(ctx context.Context, c chat.Config, emit Emit, report Report) error {
	if c.ClientID == "" || c.Secret == nil || c.Secret("credential") == "" {
		return fmt.Errorf("请配置 TwitCasting 只读应用：%w", chat.ErrAction)
	}
	t := tcReader{http: client, id: c.ClientID, secret: c.Secret("credential"), room: c.Room}
	return t.poll(ctx, emit, report)
}

func tcNewer(id, previous string) bool {
	return len(id) > len(previous) || len(id) == len(previous) && id > previous
}

// Authorization is optional and separate from the Basic application read.
// 30 comment, 15 gift and 3 live-status requests per minute, before
// accounting for network time. Stop on 429 instead of retrying aggressively.
func (t *tcReader) poll(ctx context.Context, emit Emit, report Report) error {
	for n := 0; ; n++ {
		if n%10 == 0 {
			if err := t.status(ctx); err != nil {
				return err
			}
		}
		if err := t.comments(ctx, emit); err != nil {
			return err
		}
		if t.grant != nil && n%2 == 0 {
			if err := t.gifts(ctx, emit); err != nil {
				return err
			}
		}
		if n == 0 {
			detail := ""
			if t.grant != nil {
				detail = "TwitCasting · 主播授权评论和礼物"
			}
			report("CONNECTED", detail)
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(2 * time.Second):
		}
	}
}

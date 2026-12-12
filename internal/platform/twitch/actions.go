package twitch

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"unicode/utf8"

	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/chat"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/emotes"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/media"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/platform/oauth"
)

// GlobalEmotes uses the registered user's existing OAuth grant.
// The application never forwards Twitch credentials to an image CDN.
func GlobalEmotes(ctx context.Context, c chat.Config) ([]emotes.Item, error) {
	a := newAPI(ctx, c)
	var response struct{ Data []emotes.Item }
	if err := a.request(ctx, http.MethodGet, a.helix+"/chat/emotes/global", nil, &response); err != nil {
		return nil, err
	}
	return response.Data, nil
}

// ChannelEmotes resolves only the authorized broadcaster. The user's
// channel ID is sent back to Helix, never to a third-party directory.
func ChannelEmotes(ctx context.Context, c chat.Config) ([]emotes.Item, error) {
	a := newAPI(ctx, c)
	return a.channelEmotes(ctx, c)
}

func (a *api) channelEmotes(ctx context.Context, c chat.Config) ([]emotes.Item, error) {
	user, err := a.ownerScoped(ctx, c.Room, scopeFor(c))
	if err != nil {
		return nil, err
	}
	var response struct{ Data []emotes.Item }
	path := a.helix + "/chat/emotes?" + url.Values{"broadcaster_id": {user.ID}}.Encode()
	if err := a.request(ctx, http.MethodGet, path, nil, &response); err != nil {
		return nil, err
	}
	return response.Data, nil
}

func Send(ctx context.Context, c chat.Config, text, replyID string) error {
	if !c.SendEnabled {
		return fmt.Errorf("请先启用发送并重新授权：%w", chat.ErrAction)
	}
	if strings.TrimSpace(text) == "" || utf8.RuneCountInString(text) > 500 || len(replyID) > 512 {
		return errors.New("Twitch 消息限 1 至 500 字符")
	}
	a := newAPI(ctx, c)
	user, err := a.ownerScoped(ctx, c.Room, "user:write:chat")
	if err != nil {
		return err
	}
	return a.send(ctx, user.ID, text, replyID)
}
func (a *api) send(ctx context.Context, id, text, parent string) error {
	message := map[string]string{"broadcaster_id": id, "sender_id": id, "message": text}
	if parent != "" {
		message["reply_parent_message_id"] = parent
	}
	data, _ := json.Marshal(message)
	var reply struct {
		Data []struct {
			Sent bool `json:"is_sent"`
		}
	}
	if err := a.request(ctx, http.MethodPost, a.helix+"/chat/messages", data, &reply); err != nil {
		return err
	}
	if len(reply.Data) != 1 || !reply.Data[0].Sent {
		return errors.New("Twitch 未确认发送，可能被房间规则或审核拦截")
	}
	return nil
}

func Ingest(ctx context.Context, c chat.Config) (string, string, error) {
	if !c.IngestAccess {
		return "", "", fmt.Errorf("请先启用读取 Twitch 推流密钥并重新授权：%w", chat.ErrAction)
	}
	a := newAPI(ctx, c)
	user, err := a.ownerScoped(ctx, c.Room, "channel:read:stream_key")
	if err != nil {
		return "", "", err
	}
	return a.ingest(ctx, user.ID, "https://ingest.twitch.tv/ingests")
}
func (a *api) ingest(ctx context.Context, id, service string) (string, string, error) {
	// Twitch's public ingest discovery service never receives a bearer token.
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, service, nil)
	if err != nil {
		return "", "", errors.New("无法创建接入点请求")
	}
	res, err := oauth.HTTP.Do(req)
	if err != nil {
		return "", "", errors.New("Twitch 接入点列表暂时不可用")
	}
	defer res.Body.Close()
	var list struct {
		Ingests []struct {
			Secure    string  `json:"url_template_secure"`
			Available float64 `json:"availability"`
		}
	}
	if res.StatusCode != 200 || json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(&list) != nil {
		return "", "", errors.New("Twitch 接入点响应无效")
	}
	var base string
	for _, node := range list.Ingests {
		u, ok := strings.CutSuffix(strings.TrimSpace(node.Secure), "/{stream_key}")
		if ok && node.Available > 0 && strings.HasPrefix(u, "rtmps://") && media.ValidateTarget("twitch", u, "placeholder") == nil {
			base = u
			break
		}
	}
	if base == "" {
		return "", "", errors.New("Twitch 未提供可用的 RTMPS 节点")
	}
	var r struct {
		Data []struct {
			Key string `json:"stream_key"`
		}
	}
	if err = a.request(ctx, http.MethodGet, a.helix+"/streams/key?broadcaster_id="+url.QueryEscape(id), nil, &r); err != nil {
		return "", "", err
	}
	if len(r.Data) != 1 || r.Data[0].Key == "" || media.ValidateTarget("twitch", base, r.Data[0].Key) != nil {
		return "", "", errors.New("Twitch 未提供有效推流密钥，请检查主播资格")
	}
	return base, r.Data[0].Key, nil
}

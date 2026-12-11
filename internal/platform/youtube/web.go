package youtube

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/chat"
	"golang.org/x/net/html"
)

const webOrigin = "https://www.youtube.com"

var (
	channelIDPattern = regexp.MustCompile(`^UC[A-Za-z0-9_-]{22}$`)
	channelSlug      = regexp.MustCompile(`^[\pL\pM\pN._·-]+$`)
	errWebFormat     = fmt.Errorf("YouTube 公开聊天页格式无法识别，请检查原生聊天室或更新应用：%w", chat.ErrAction)
	errWebAccess     = fmt.Errorf("YouTube 要求登录、同意或限制了网页访问，请在原生页面查看：%w", chat.ErrAction)
	errWebEnded      = fmt.Errorf("YouTube 网页直播聊天已结束：%w", chat.ErrEnded)
)

// ValidWebRoom accepts normalized video IDs and channel references, never arbitrary URLs.
func ValidWebRoom(room string) bool {
	if room == "" || len(room) > 128 {
		return false
	}
	if idPattern.MatchString(room) || channelIDPattern.MatchString(strings.TrimPrefix(room, "channel/")) {
		return true
	}
	for _, prefix := range []string{"@", "c/", "user/"} {
		if slug, ok := strings.CutPrefix(room, prefix); ok {
			return slug != "." && slug != ".." && channelSlug.MatchString(slug)
		}
	}
	return false
}

// RunWeb uses only the public page session. It never reads vault credentials
// or supplies an ownership proof for the official YouTube API.
func RunWeb(ctx context.Context, c chat.Config, emit func(chat.Event), state func(string, string)) error {
	client := &http.Client{Timeout: 20 * time.Second, CheckRedirect: webRedirect}
	return readWeb(ctx, client, c.Room, emit, state)
}

func webRedirect(req *http.Request, via []*http.Request) error {
	u := req.URL
	if len(via) > 3 || len(via) == 0 || via[0].Method != http.MethodGet || u.Scheme != "https" || u.Host != "www.youtube.com" || u.User != nil || u.Fragment != "" {
		return http.ErrUseLastResponse
	}
	// Channels may redirect /live to a watch page or their canonical handle.
	channel := strings.Trim(strings.TrimSuffix(strings.TrimSuffix(u.Path, "/live"), "/streams"), "/")
	if u.Path != "/watch" && !(ValidWebRoom(channel) && !idPattern.MatchString(channel)) {
		return http.ErrUseLastResponse
	}
	return nil
}

type webClientContext struct {
	Client struct {
		ClientName    string `json:"clientName"`
		ClientVersion string `json:"clientVersion"`
		HL            string `json:"hl,omitempty"`
		GL            string `json:"gl,omitempty"`
		VisitorData   string `json:"visitorData,omitempty"`
	} `json:"client"`
}

type webPlayer struct {
	PlayabilityStatus struct{ Status string }
	VideoDetails      struct {
		VideoID, ChannelID               string
		IsLive, IsLiveContent, IsPrivate bool
	}
	Microformat struct {
		PlayerMicroformatRenderer struct {
			IsUnlisted           *bool
			LiveBroadcastDetails struct {
				IsLiveNow                    bool
				StartTimestamp, EndTimestamp string
			}
		}
	}
}

type webContinuation struct {
	Continuation string
	TimeoutMs    int64
}
type webCursors []struct {
	ReloadContinuationData, TimedContinuationData, InvalidationContinuationData *webContinuation
}

func (c webCursors) next() (webContinuation, bool) {
	for _, item := range c {
		for _, token := range []*webContinuation{item.InvalidationContinuationData, item.TimedContinuationData, item.ReloadContinuationData} {
			if token != nil && token.Continuation != "" && len(token.Continuation) <= 32768 && token.TimeoutMs >= 0 && token.TimeoutMs <= int64((24*time.Hour)/time.Millisecond) {
				return *token, true
			}
		}
	}
	return webContinuation{}, false
}

type webInitial struct {
	Contents struct {
		TwoColumnWatchNextResults struct {
			ConversationBar struct {
				LiveChatRenderer struct {
					IsReplay      bool
					Continuations webCursors
				}
			}
		}
	}
	Metadata struct{ ChannelMetadataRenderer struct{ ExternalID string } }
}

type webPage struct {
	player         *webPlayer
	initial        webInitial
	context        webClientContext
	clientNumber   string
	canonicalVideo string
}

// Only decode JSON immediately following bootstrap assignments inside script
// elements. Page markup and scripts are never executed.
var bootAssignment = regexp.MustCompile(`(?:^|[;\s])(?:(?:var\s+)?(ytInitialData|ytInitialPlayerResponse)\s*=|window\[["'](ytInitialData|ytInitialPlayerResponse)["']\]\s*=|ytcfg\.set\()\s*\{`)

func parseWebPage(body []byte) (webPage, error) {
	var page webPage
	z := html.NewTokenizer(bytes.NewReader(body))
	for {
		switch z.Next() {
		case html.ErrorToken:
			if z.Err() != io.EOF {
				return page, errWebFormat
			}
			return page, nil
		case html.StartTagToken, html.SelfClosingTagToken:
			name, _ := z.TagName()
			if string(name) == "link" {
				var rel, href string
				for {
					k, v, more := z.TagAttr()
					switch string(k) {
					case "rel":
						rel = string(v)
					case "href":
						href = string(v)
					}
					if !more {
						break
					}
				}
				if strings.EqualFold(rel, "canonical") {
					if id, err := videoID(href); err == nil {
						page.canonicalVideo = id
					}
				}
			}
			if string(name) != "script" || z.Next() != html.TextToken {
				continue
			}
			s := z.Text()
			// Skip whole decoded JSON values to avoid treating message text or
			// nested script-like strings as another bootstrap declaration.
			for len(s) > 0 {
				m := bootAssignment.FindSubmatchIndex(s)
				if m == nil {
					break
				}
				name := "config"
				if m[2] >= 0 {
					name = string(s[m[2]:m[3]])
				} else if m[4] >= 0 {
					name = string(s[m[4]:m[5]])
				}
				s = s[m[1]-1:]
				dec := json.NewDecoder(bytes.NewReader(s))
				var err error
				switch name {
				case "ytInitialPlayerResponse":
					err = dec.Decode(&page.player)
				case "ytInitialData":
					err = dec.Decode(&page.initial)
				default:
					var cfg struct {
						Context      *webClientContext `json:"INNERTUBE_CONTEXT"`
						ClientNumber json.Number       `json:"INNERTUBE_CONTEXT_CLIENT_NAME"`
					}
					err = dec.Decode(&cfg)
					if cfg.Context != nil {
						page.context = *cfg.Context
					}
					if cfg.ClientNumber != "" {
						page.clientNumber = cfg.ClientNumber.String()
					}
				}
				if err != nil {
					break
				}
				s = s[dec.InputOffset():]
			}
		}
	}
}

func webFetch(ctx context.Context, client *http.Client, req *http.Request, maxBytes int64) ([]byte, error) {
	req.Header.Set("User-Agent", "OBSMultiDanmakuPlugin (public live chat reader)")
	resp, err := client.Do(req.WithContext(ctx))
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, errors.New("YouTube 网页连接暂时不可用")
	}
	defer resp.Body.Close()
	switch {
	case resp.StatusCode == http.StatusTooManyRequests:
		// Honor both HTTP forms of Retry-After before the supervisor backs off.
		h := resp.Header.Get("Retry-After")
		var delay time.Duration
		if n, err := strconv.ParseUint(h, 10, 31); err == nil {
			delay = time.Duration(n) * time.Second
		} else if at, err := http.ParseTime(h); err == nil {
			delay = time.Until(at)
		}
		if delay > 0 {
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(delay):
			}
		}
		return nil, fmt.Errorf("YouTube 网页暂时限流：%w", chat.ErrLimited)
	case resp.StatusCode == 404:
		return nil, fmt.Errorf("未找到 YouTube 频道、直播或聊天页，请检查链接：%w", chat.ErrAction)
	case resp.StatusCode == 400:
		return nil, fmt.Errorf("YouTube 拒绝了网页聊天参数，请检查直播后重新连接：%w", chat.ErrAction)
	case resp.StatusCode >= 300 && resp.StatusCode < 500:
		return nil, errWebAccess
	case resp.StatusCode != 200:
		return nil, errors.New("YouTube 网页服务暂时不可用")
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, maxBytes+1))
	if err != nil || int64(len(b)) > maxBytes {
		return nil, errWebFormat
	}
	return b, nil
}

func getWebPage(ctx context.Context, client *http.Client, path string) (webPage, error) {
	req, err := http.NewRequest(http.MethodGet, webOrigin+path, nil)
	if err != nil {
		return webPage{}, errWebFormat
	}
	b, err := webFetch(ctx, client, req, 12<<20)
	if err != nil {
		return webPage{}, err
	}
	return parseWebPage(b)
}

func readWeb(ctx context.Context, client *http.Client, room string, emit func(chat.Event), state func(string, string)) error {
	if !ValidWebRoom(room) {
		return fmt.Errorf("请填写直播视频 ID 或频道主页：%w", chat.ErrAction)
	}
	video := room
	path := "/watch?v=" + url.QueryEscape(video)
	isChannel := !idPattern.MatchString(room)
	if isChannel {
		video = ""
		if channelIDPattern.MatchString(room) {
			room = "channel/" + room
		}
		path = (&url.URL{Path: "/" + room + "/live"}).EscapedPath()
	}
	page, err := getWebPage(ctx, client, path)
	if err != nil {
		return err
	}
	if isChannel && page.player == nil {
		if page.canonicalVideo == "" {
			if page.initial.Metadata.ChannelMetadataRenderer.ExternalID != "" {
				return fmt.Errorf("频道当前没有可读取的公开直播：%w", chat.ErrWaiting)
			}
			return errWebFormat
		}
		video = page.canonicalVideo
		page, err = getWebPage(ctx, client, "/watch?v="+video)
		if err != nil {
			return err
		}
	}
	player := page.player
	if player == nil {
		return errWebFormat
	}
	live := player.Microformat.PlayerMicroformatRenderer
	if player.PlayabilityStatus.Status == "LIVE_STREAM_OFFLINE" {
		if live.LiveBroadcastDetails.EndTimestamp != "" {
			return errWebEnded
		}
		return fmt.Errorf("频道直播尚未开始：%w", chat.ErrWaiting)
	}
	if player.PlayabilityStatus.Status != "OK" || player.VideoDetails.IsPrivate || live.IsUnlisted == nil || *live.IsUnlisted {
		return errWebAccess
	}
	if !idPattern.MatchString(player.VideoDetails.VideoID) || (video != "" && video != player.VideoDetails.VideoID) {
		return errWebFormat
	}
	if strings.HasPrefix(room, "channel/") && strings.TrimPrefix(room, "channel/") != player.VideoDetails.ChannelID {
		return errWebFormat
	}
	video = player.VideoDetails.VideoID
	renderer := page.initial.Contents.TwoColumnWatchNextResults.ConversationBar.LiveChatRenderer
	if live.LiveBroadcastDetails.EndTimestamp != "" || renderer.IsReplay {
		return errWebEnded
	}
	if !live.LiveBroadcastDetails.IsLiveNow && !player.VideoDetails.IsLive {
		if player.VideoDetails.IsLiveContent {
			return fmt.Errorf("频道当前没有可读取的直播：%w", chat.ErrWaiting)
		}
		return fmt.Errorf("该视频没有直播聊天：%w", chat.ErrAction)
	}
	cursor, ok := renderer.Continuations.next()
	if !ok {
		return fmt.Errorf("公开直播未提供聊天，请检查 YouTube 原生聊天室：%w", chat.ErrAction)
	}
	clientData := page.context.Client
	if clientData.ClientName != "WEB" || clientData.ClientVersion == "" || len(clientData.ClientVersion) > 128 || len(clientData.VisitorData) > 4096 || strings.ContainsAny(clientData.ClientVersion+clientData.VisitorData, "\r\n\x00") {
		return errWebFormat
	}
	return webPoll(ctx, client, page, video, cursor, emit, state)
}

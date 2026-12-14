// Package rooms resolves public sharing links without fetching arbitrary URLs.
package rooms

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"
)

type Room struct {
	Platform string `json:"platform"`
	Room     string `json:"room"`
	URL      string `json:"url"`
}

var (
	videoID   = regexp.MustCompile(`^[a-zA-Z0-9_-]{11}$`)
	login     = regexp.MustCompile(`^[a-zA-Z0-9_]{1,25}$`)
	shortID   = regexp.MustCompile(`^/[a-zA-Z0-9]{2,32}/?$`)
	linkStart = regexp.MustCompile(`(?i)https?://`)
	// Count bare host/path pairs only at text boundaries, never the host
	// after :// or a domain mentioned in a tracking value.
	bareLink = regexp.MustCompile(`(?i)(?:^|[\s\p{Z}<>"'“‘「『《〈【（(,，、；;])(?:[a-z0-9-]+\.)+[a-z]{2,}(?::[0-9]+)?/`)
	errLink  = errors.New("无法识别这个直播间，请检查平台和观看链接")
)

// URL tracking parameters are discarded. Preserve case-sensitive room IDs.
func parse(raw string) (*url.URL, error) {
	raw = strings.ReplaceAll(strings.TrimSpace(raw), "\r\n", "\n")
	if len(raw) > 8192 || strings.ContainsAny(raw, "\x00\r") {
		return nil, errLink
	}
	// Count schemes before extracting the URL. Two links can be adjacent,
	// in which case the second may otherwise look like a tracking parameter.
	found := linkStart.FindAllStringIndex(raw, 2)
	if len(found)+len(bareLink.FindAllStringIndex(raw, 2)) > 1 {
		return nil, errors.New("分享文本里有多个网址，请一次只粘贴一个直播间链接")
	}
	if len(found) == 1 {
		raw = raw[found[0][0]:]
		if end := strings.IndexFunc(raw, func(r rune) bool {
			return unicode.IsSpace(r) || strings.ContainsRune(`<>"'”’」』》〉】`, r)
		}); end >= 0 {
			raw = raw[:end]
		}
	} else if !strings.ContainsAny(raw, " \t\n") {
		raw = "https://" + raw
	}
	raw = strings.TrimRight(raw, "，。；！、）)】]>}")
	u, err := url.Parse(raw)
	if err != nil || u.User != nil || (u.Scheme != "https" && u.Scheme != "http") || (u.Port() != "" && u.Port() != "443") || u.Opaque != "" || strings.Contains(u.Path, "\\") {
		return nil, errLink
	}
	// A room ID must never introduce new path segments after URL decoding.
	if _, err := url.ParseQuery(u.RawQuery); err != nil || strings.Contains(strings.ToLower(u.EscapedPath()), "%2f") {
		return nil, errLink
	}
	u.Scheme = "https"
	u.Host = strings.ToLower(u.Hostname())
	return u, nil
}

// Some share links repeat the path ID in a query. Never pick the first
// value of a duplicate parameter or let a query override another room.
func linkID(u *url.URL, key, pathID string) string {
	ids := u.Query()[key]
	if len(ids) == 0 {
		return pathID
	}
	if len(ids) != 1 || pathID != "" && ids[0] != pathID {
		return ""
	}
	return ids[0]
}

func direct(u *url.URL) (Room, error) {
	path := strings.Trim(u.Path, "/")
	parts := strings.Split(path, "/")
	switch u.Host {
	case "youtube.com", "www.youtube.com", "m.youtube.com", "music.youtube.com", "youtu.be":
		id := ""
		if u.Host == "youtu.be" && len(parts) == 1 {
			id = linkID(u, "v", path)
		} else if u.Host != "youtu.be" {
			if path == "watch" || path == "live_chat" {
				id = linkID(u, "v", "")
			} else if len(parts) == 2 && (parts[0] == "live" || parts[0] == "shorts" || parts[0] == "embed") {
				id = linkID(u, "v", parts[1])
			}
		}
		if u.Host != "youtu.be" && id == "" && !u.Query().Has("v") {
			channel := strings.TrimSuffix(path, "/live")
			if YouTubeChannel(channel) {
				canonical := &url.URL{Scheme: "https", Host: "www.youtube.com", Path: "/" + channel + "/live"}
				return Room{"youtube", channel, canonical.String()}, nil
			}
		}
		if !videoID.MatchString(id) {
			return Room{}, errors.New("请复制 YouTube 直播视频或频道链接")
		}
		return Room{"youtube", id, "https://www.youtube.com/watch?v=" + id}, nil
	case "twitch.tv", "www.twitch.tv", "m.twitch.tv":
		room := ""
		if len(parts) == 1 || len(parts) == 2 && parts[1] == "chat" {
			room = parts[0]
		} else if len(parts) == 3 && parts[0] == "popout" && parts[2] == "chat" {
			room = parts[1]
		}
		room = strings.ToLower(room)
		switch room {
		case "", "directory", "downloads", "jobs", "p", "settings", "subscriptions", "videos", "wallet", "inventory", "drops", "search", "login", "signup", "turbo":
			return Room{}, errLink
		}
		if !login.MatchString(room) {
			return Room{}, errLink
		}
		return Room{"twitch", room, "https://www.twitch.tv/" + room}, nil
	case "live.bilibili.com":
		if len(parts) == 2 && parts[0] == "blanc" {
			path = parts[1]
		} else if path == "h5" || path == "h5/index" || path == "h5/index.html" {
			path = ""
		} else if path == "" {
			return Room{}, errLink
		}
		path = linkID(u, "room_id", path)
		if path == "" || strings.Trim(path, "0123456789") != "" {
			return Room{}, errLink
		}
		id, err := strconv.ParseInt(path, 10, 64)
		if err != nil || id <= 0 {
			return Room{}, errLink
		}
		room := strconv.FormatInt(id, 10)
		return Room{"bilibili", room, "https://live.bilibili.com/" + room}, nil
	default:
		return extraURL(u, path, parts)
	}
}

// YouTubeID normalizes a settings field using the same URL rules as paste.
// Never expand a short URL while validating a configuration file.
func YouTubeID(raw string) string {
	u, err := parse(raw)
	if err == nil {
		if r, err := direct(u); err == nil && r.Platform == "youtube" {
			return r.Room
		}
	}
	return raw
}

func Resolve(ctx context.Context, raw string) (Room, error) {
	return resolve(ctx, raw, &http.Client{Timeout: 8 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }})
}

func resolve(ctx context.Context, raw string, client *http.Client) (Room, error) {
	u, err := parse(raw)
	if err != nil {
		return Room{}, err
	}
	if (u.Host == "rumble.com" || u.Host == "www.rumble.com") && rumbleWatch.MatchString(u.Path) {
		return resolveRumbleVideo(ctx, client, u)
	}
	// Only Bilibili's known sharing host can expand a short URL. Redirects are examined
	// before following them; loopback, arbitrary hosts and ports never run.
	for hop := 0; u.Host == "b23.tv"; hop++ {
		if hop == 3 || !shortID.MatchString(u.Path) {
			return Room{}, errors.New("哔哩哔哩短链接无效，请复制完整直播间地址")
		}
		address := "https://b23.tv" + u.EscapedPath()
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
		if err != nil {
			return Room{}, errLink
		}
		resp, err := client.Do(req)
		if err != nil {
			return Room{}, errors.New("暂时无法展开哔哩哔哩短链接，请重试或粘贴完整直播间地址")
		}
		resp.Body.Close()
		if resp.StatusCode < 300 || resp.StatusCode > 399 {
			return Room{}, errors.New("该短链接未指向可用直播间，请复制完整直播间地址")
		}
		next, err := url.Parse(resp.Header.Get("Location"))
		if err != nil || resp.Header.Get("Location") == "" {
			return Room{}, errLink
		}
		u, err = parse(u.ResolveReference(next).String())
		if err != nil || u.Host != "b23.tv" && u.Host != "live.bilibili.com" {
			return Room{}, errLink
		}
	}
	return direct(u)
}

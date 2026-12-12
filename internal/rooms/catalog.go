package rooms

import (
	"net/url"
	"regexp"
	"strconv"
	"strings"
)

// Descriptors contain only public identifiers and canonical viewing URLs.
// Keep extensions separate from the original three account/relay targets.
type Site struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Prefix  string `json:"prefix"`
	Example string `json:"example"`
	Browser bool   `json:"browser,omitempty"`
	pattern *regexp.Regexp
}

var Sites = []Site{
	{"acfun", "AcFun", "https://live.acfun.cn/live/", "123456", false, regexp.MustCompile("^[1-9][0-9]{0,17}$")},
	{"niconico", "ニコニコ生放送", "https://live.nicovideo.jp/watch/", "lv123456789", false, regexp.MustCompile("^lv[1-9][0-9]{0,17}$")},
	{"showroom", "SHOWROOM", "https://www.showroom-live.com/r/", "room_name", false, regexp.MustCompile("^[a-zA-Z0-9_-]{1,100}$")},
	{"kick", "Kick", "https://kick.com/", "channel", false, regexp.MustCompile("^[a-z0-9_][a-z0-9_-]{0,59}$")},
	{"vklive", "VK Video Live", "https://live.vkvideo.ru/", "streamer", false, regexp.MustCompile("^[a-z0-9_][a-z0-9_-]{0,63}$")},
	{"soop", "SOOP · 숲", "https://play.sooplive.com/", "channel", false, regexp.MustCompile("^[a-z0-9][a-z0-9_]{0,24}(/[1-9][0-9]{0,17})?$")},
	{"picarto", "Picarto", "https://picarto.tv/", "Artist", false, regexp.MustCompile("^[A-Za-z0-9_][A-Za-z0-9_-]{0,39}$")},
	{"rumble", "Rumble", "https://rumble.com/chat/popup/", "60729383", false, regexp.MustCompile("^[1-9][0-9]{0,15}$")},
	{"altstream", "Altstream", "https://altstream.online/", "channel", false, regexp.MustCompile("^[a-z0-9_-]{1,64}$")},
	{"owncast", "Owncast", "https://", "stream.example.org", false, regexp.MustCompile(`^(?:[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?\.)+[a-z]{2,63}$`)},
	{"chzzk", "CHZZK · 치지직", "https://chzzk.naver.com/live/", "0123456789abcdef0123456789abcdef", false, regexp.MustCompile("^[a-f0-9]{32}$")},
	{"cime", "CiMe · 씨미", "https://ci.me/@", "channel", false, regexp.MustCompile("^[a-zA-Z0-9_][a-zA-Z0-9_-]{0,63}$")},
	{"live17", "17LIVE", "https://17.live/en/live/", "12345678", true, regexp.MustCompile("^[1-9][0-9]{0,17}$")},
	{"douyu", "斗鱼", "https://www.douyu.com/", "123456", false, regexp.MustCompile("^[1-9][0-9]{0,12}$")},
	{"showlive", "ShowLive.tw", "https://showlive.tw/2024/viewfile.php?id=", "123456", true, regexp.MustCompile("^[1-9][0-9]{0,14}$")},
	{"douyin", "抖音", "https://live.douyin.com/", "123456", true, regexp.MustCompile("^[1-9][0-9]{0,19}$")},
	{"huya", "虎牙", "https://www.huya.com/", "123456", true, regexp.MustCompile("^[0-9a-zA-Z_-]{1,50}$")},
	{"tiktok", "TikTok", "https://www.tiktok.com/@", "channel", true, regexp.MustCompile("^[0-9a-zA-Z_][a-zA-Z0-9._]{0,39}$")},
	{"twitcasting", "TwitCasting", "https://twitcasting.tv/", "channel", true, regexp.MustCompile("^[0-9a-zA-Z_][a-zA-Z0-9_:-]{0,63}$")},
	{"kuaishou", "快手", "https://live.kuaishou.com/u/", "channel", true, regexp.MustCompile("^[a-zA-Z0-9_-]{1,64}$")},
}

func Lookup(platform string) (Site, bool) {
	for _, s := range Sites {
		if s.ID == platform {
			return s, true
		}
	}
	return Site{}, false
}

func Extra(platform, room string) (Room, error) {
	s, ok := Lookup(platform)
	if !ok || !s.pattern.MatchString(room) {
		return Room{}, errLink
	}
	if platform == "huya" {
		switch strings.ToLower(room) {
		case "g", "l", "u", "search", "download", "login", "register", "category", "directory", "activity", "help", "about", "0":
			return Room{}, errLink
		}
	}
	if platform == "kick" {
		switch room {
		case "categories", "directory", "browse", "following", "search", "video", "settings", "dashboard", "auth", "login", "signup", "account", "subscriptions", "clips", "popout", "store", "terms-of-service", "creator-dashboard":
			return Room{}, errLink
		}
	}
	if platform == "vklive" {
		switch room {
		case "api", "auth", "login", "signup", "logout", "settings", "profile", "channels", "channel", "catalog", "directory", "categories", "category", "following", "subscriptions", "clips", "videos", "video", "stream", "search", "terms", "support", "about", "help", "embed", "app", "apps", "docs", "oauth", "dashboard", "studio", "chat", "player", "donate", "events":
			return Room{}, errLink
		}
	}
	if platform == "rumble" {
		if _, err := strconv.ParseUint(room, 10, 53); err != nil {
			return Room{}, errLink
		}
	}
	if platform == "altstream" {
		switch room {
		case "api", "documentation", "support", "terms", "guidelines", "privacy", "login", "register", "signup", "logout", "auth", "oauth", "dashboard", "settings", "account", "profile", "browse", "discover", "following", "directory", "category", "categories", "search", "teams", "notifications", "clips", "videos", "admin", "blog", "about", "help", "chat", "embed", "contact", "status", "partners", "rules":
			return Room{}, errLink
		}
	}
	if platform == "picarto" {
		switch strings.ToLower(room) {
		case "site", "chatpopout", "user", "login", "signup", "account", "register", "settings", "dashboard", "profile", "browse", "explore", "search", "categories", "directory", "following", "premium", "shop", "store", "help", "support", "oauth", "auth", "privacy", "terms", "logout", "videos", "video", "clips", "embed", "multistream", "about", "api", "contact":
			return Room{}, errLink
		}
	}
	if platform == "showroom" && strings.HasPrefix(room, "id_") {
		if n, err := strconv.ParseInt(strings.TrimPrefix(room, "id_"), 10, 64); err == nil && n > 0 {
			return Room{platform, room, "https://www.showroom-live.com/room/profile?room_id=" + strconv.FormatInt(n, 10)}, nil
		}
	}
	address := s.Prefix + room
	if platform == "owncast" {
		// A server is the room. Never reuse a query, path, port or IP
		// supplied by a link as a destination or as a credential.
		if len(room) > 96 || strings.HasSuffix(room, ".local") || strings.HasSuffix(room, ".localhost") || strings.HasSuffix(room, ".onion") || strings.HasSuffix(room, ".internal") || strings.HasSuffix(room, ".home.arpa") || strings.HasSuffix(room, ".lan") {
			return Room{}, errLink
		}
		address += "/embed/chat/readonly"
	}
	switch platform {
	case "showlive":
		address += "&webhost=showlive"
	case "tiktok", "cime":
		address += "/live"
	}
	return Room{platform, room, address}, nil
}

func extraURL(u *url.URL, path string, parts []string) (Room, error) {
	switch u.Host {
	case "live.vkvideo.ru", "live.vkplay.ru", "vkplay.live":
		if u.Fragment != "" {
			return Room{}, errLink
		}
		for name := range u.Query() {
			n := strings.ToLower(name)
			if strings.Contains(n, "token") || strings.Contains(n, "code") || strings.Contains(n, "password") || strings.Contains(n, "secret") || strings.Contains(n, "key") {
				return Room{}, errLink
			}
		}
		if len(parts) == 1 {
			return Extra("vklive", strings.ToLower(path))
		}
	case "showlive.tw", "www.showlive.tw":
		if path == "2024/viewfile.php" && len(u.Query()["id"]) == 1 && len(u.Query()["webhost"]) <= 1 && (u.Query().Get("webhost") == "" || u.Query().Get("webhost") == "showlive") {
			return Extra("showlive", u.Query().Get("id"))
		}
	case "live.douyin.com":
		return Extra("douyin", path)
	case "www.huya.com", "huya.com":
		return Extra("huya", path)
	case "www.tiktok.com", "tiktok.com":
		if len(parts) == 2 && parts[1] == "live" && strings.HasPrefix(parts[0], "@") {
			return Extra("tiktok", parts[0][1:])
		}
	case "ci.me":
		if (len(parts) == 1 || len(parts) == 2 && parts[1] == "live") && strings.HasPrefix(parts[0], "@") {
			return Extra("cime", parts[0][1:])
		}
	case "17.live":
		if len(parts) == 3 && parts[1] == "live" {
			switch parts[0] {
			case "en", "ja", "zh-Hant", "zh-Hans", "ko", "th", "id", "vi":
				return Extra("live17", parts[2])
			}
		}
	case "twitcasting.tv":
		return Extra("twitcasting", path)
	case "play.sooplive.com", "play.sooplive.co.kr", "play.afreecatv.com":
		return Extra("soop", strings.ToLower(path))
	case "altstream.online":
		if len(parts) == 1 || len(parts) == 2 && parts[1] == "chat" {
			return Extra("altstream", strings.ToLower(parts[0]))
		}
	case "rumble.com", "www.rumble.com":
		if !rumblePublicURL(u) {
			return Room{}, errLink
		}
		if len(parts) == 3 && parts[0] == "chat" && parts[1] == "popup" {
			return Extra("rumble", parts[2])
		}
		if len(parts) == 2 && parts[0] == "embed" && strings.HasPrefix(parts[1], "v") {
			return Extra("rumble", RumbleVideoID(parts[1][1:]))
		}
	case "picarto.tv", "www.picarto.tv":
		if len(parts) == 2 && parts[0] == "chatpopout" {
			return Extra("picarto", parts[1])
		}
		return Extra("picarto", path)
	case "chzzk.naver.com", "m.chzzk.naver.com":
		if len(parts) == 2 && parts[0] == "live" {
			return Extra("chzzk", strings.ToLower(parts[1]))
		}
	case "live.kuaishou.com":
		if len(parts) == 2 && parts[0] == "u" {
			return Extra("kuaishou", parts[1])
		}
	case "live.acfun.cn", "m.live.acfun.cn":
		if len(parts) == 2 && parts[0] == "live" {
			return Extra("acfun", parts[1])
		}
		if u.Host == "live.acfun.cn" && len(parts) == 2 && parts[0] == "room" {
			return acFunWidget(u, parts[1])
		}
	case "live.nicovideo.jp", "live2.nicovideo.jp", "sp.live.nicovideo.jp":
		if len(parts) == 2 && parts[0] == "watch" {
			return Extra("niconico", parts[1])
		}
	case "nico.ms":
		return Extra("niconico", path)
	case "www.showroom-live.com", "showroom-live.com":
		if len(parts) == 2 && parts[0] == "r" {
			return Extra("showroom", parts[1])
		}
		if path == "room/profile" || path == "room" {
			id := linkID(u, "room_id", "")
			if n, err := strconv.ParseInt(id, 10, 64); err == nil && n > 0 && len(id) <= 18 && strconv.FormatInt(n, 10) == id {
				return Extra("showroom", "id_"+id)
			}
		}
		if len(parts) == 1 {
			switch path {
			case "r", "api", "room", "ranking", "event", "mypage", "login", "live", "timetable", "onlive", "premium_live":
				return Room{}, errLink
			}
			return Extra("showroom", path)
		}
	case "kick.com", "www.kick.com":
		if len(parts) == 3 && parts[0] == "popout" && parts[2] == "chat" {
			path = parts[1]
		}
		return Extra("kick", strings.ToLower(path))
	case "www.douyu.com", "m.douyu.com", "douyu.com":
		switch {
		case len(parts) == 3 && parts[0] == "room" && parts[1] == "share":
			path = parts[2]
		case path == "topic" || len(parts) == 2 && parts[0] == "topic" && topicSlug.MatchString(parts[1]):
			path = ""
		case path == "":
			return Room{}, errLink
		}
		return Extra("douyu", linkID(u, "rid", path))
	default:
		// Only the dedicated Owncast chat embed identifies this self-hosted
		// service. An arbitrary website or video page never selects it.
		if (u.EscapedPath() == "/embed/chat/readonly" || u.EscapedPath() == "/embed/chat/readonly/") && u.RawQuery == "" && !u.ForceQuery && u.Fragment == "" {
			return Extra("owncast", u.Host)
		}
	}
	return Room{}, errLink
}

var topicSlug = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,100}$`)
var channelPattern = regexp.MustCompile(`^(?:channel/UC[a-zA-Z0-9_-]{22}|(?:@|c/|user/)[\p{L}\p{N}\p{M}._·-]+)$`)

func YouTubeChannel(id string) bool {
	if len(id) > 128 || !channelPattern.MatchString(id) {
		return false
	}
	_, slug, _ := strings.Cut(id, "/")
	if slug == "" {
		slug = strings.TrimPrefix(id, "@")
	}
	return slug != "." && slug != ".."
}

package rooms

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"

	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/jsoncheck"
)

var (
	rumbleWatch     = regexp.MustCompile(`^/v[a-zA-Z0-9]{1,13}-[a-zA-Z0-9._~-]{1,512}\.html$`)
	rumbleIframe    = regexp.MustCompile(`^<iframe\s+src="https://rumble\.com/embed/v([a-zA-Z0-9]{1,13})/?"\s`)
	rumbleEncodedID = regexp.MustCompile(`^[a-zA-Z0-9]{1,13}$`)
	errRumbleWatch  = errors.New("未能取得 Rumble 聊天室编号，请复制弹出聊天室或嵌入播放器链接")
)

// RumbleVideoID converts an embed or API identifier (base 36, without
// the embed prefix "v") to a popup's decimal chat ID. All-digit string
// identifiers are still base 36. The watch-page slug is unrelated.
func RumbleVideoID(value string) string {
	if !rumbleEncodedID.MatchString(value) {
		return ""
	}
	id, err := strconv.ParseUint(value, 36, 53)
	if err != nil || id == 0 {
		return ""
	}
	return strconv.FormatUint(id, 10)
}

func rumblePublicURL(u *url.URL) bool {
	for key := range u.Query() {
		if strings.EqualFold(key, "key") {
			return false
		}
	}
	return !strings.Contains(strings.ToLower(u.Fragment), "key=")
}

func resolveRumbleVideo(ctx context.Context, client *http.Client, u *url.URL) (Room, error) {
	if !rumblePublicURL(u) {
		return Room{}, errLink
	}
	// Submit only a canonical public watch path to Rumble's own oEmbed.
	// Never fetch the page, execute HTML or follow an embedded URL.
	endpoint := "https://rumble.com/api/Media/oembed.json?url=" + url.QueryEscape("https://rumble.com"+u.Path)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return Room{}, errRumbleWatch
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "OBSMultiDanmakuPlugin/preview (+https://github.com/yuhan2680/OBSMultiDanmakuPlugin)")
	fixed := *client
	fixed.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	resp, err := fixed.Do(req)
	if err != nil {
		return Room{}, errRumbleWatch
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return Room{}, errRumbleWatch
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, (64<<10)+1))
	var result struct {
		Type     string `json:"type"`
		Provider string `json:"provider_url"`
		HTML     string `json:"html"`
	}
	if err != nil || len(raw) > 64<<10 || !jsoncheck.Valid(raw) || json.Unmarshal(raw, &result) != nil || result.Type != "video" || result.Provider != "https://rumble.com/" {
		return Room{}, errRumbleWatch
	}
	match := rumbleIframe.FindStringSubmatch(strings.TrimSpace(result.HTML))
	if len(match) != 2 {
		return Room{}, errRumbleWatch
	}
	return Extra("rumble", RumbleVideoID(match[1]))
}

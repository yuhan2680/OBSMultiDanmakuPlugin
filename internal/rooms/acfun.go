package rooms

import (
	"net/url"
	"regexp"
	"strings"
)

// https://live.acfun.cn/settings/help documents the official OBS browser
// source. It can display only fan club comments. Import the user's selected
// visible area through the extension, never silently widen it to all chat.
const widgetPrefix = "https://live.acfun.cn/room/"

var widgetTheme = regexp.MustCompile(`^[A-Za-z0-9_-]{1,20}$`)

func (r Room) AcFunWidget() bool {
	return r.Platform == "acfun" && strings.HasPrefix(r.URL, widgetPrefix)
}

func acFunWidget(u *url.URL, uid string) (Room, error) {
	room, err := Extra("acfun", uid)
	if err != nil {
		return Room{}, err
	}
	clean := url.Values{}
	for key, values := range u.Query() {
		switch strings.ToLower(key) {
		case "uid", "userid", "roomid":
			if len(values) != 1 || values[0] != uid {
				return Room{}, errLink
			}
		case "theme":
			if key != "theme" || len(values) != 1 || !widgetTheme.MatchString(values[0]) {
				return Room{}, errLink
			}
			clean.Set(key, values[0])
		case "showauthorclubonly", "showavatar":
			if key != "showAuthorclubOnly" && key != "showAvatar" || len(values) != 1 ||
				(values[0] != "true" && values[0] != "false") {
				return Room{}, errLink
			}
			clean.Set(key, values[0])
		}
	}
	room.URL = widgetPrefix + uid
	if len(clean) != 0 {
		room.URL += "?" + clean.Encode()
	}
	return room, nil
}

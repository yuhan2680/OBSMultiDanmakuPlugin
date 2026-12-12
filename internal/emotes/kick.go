package emotes

import (
	"context"
	"errors"
	"regexp"
	"strings"

	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/chat"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/rooms"
)

// The desktop accepts a channel, never a URL or a list of image IDs from
// the browser. The only outbound input is a numeric, first-party emote ID.
var (
	kickNumber   = regexp.MustCompile(`^[1-9][0-9]{0,17}$`)
	kickTag      = regexp.MustCompile(`^([A-Za-z0-9_+-]{1,64})\(([1-9][0-9]{0,17})\)$`)
	noKickEmotes = errors.New("请先通过 Kick 官方事件或只读直连接收带原生表情的聊天")
)

const maxKickIcons = 24

func kickIcons(events []chat.Event, room, mode string) []Item {
	if _, err := rooms.Extra("kick", room); err != nil || (mode != "official" && mode != "web") {
		return nil
	}
	seen := make(map[string]bool)
	var items []Item
	for i := len(events) - 1; i >= 0; i-- {
		e := events[i]
		if e.Platform != "kick" || e.RoomID != room || e.Protocol != mode || e.Kind != "text" || e.Emotes == "" {
			continue
		}
		for _, tag := range strings.Split(e.Emotes, ",") {
			match := kickTag.FindStringSubmatch(tag)
			if match == nil || seen[match[2]] {
				continue
			}
			id := match[2]
			code := "[emote:" + id + ":" + match[1] + "]"
			if !strings.Contains(e.Text, code) {
				continue
			}
			seen[id] = true
			items = append(items, Item{ID: id, Name: code, RoomID: room})
			if len(items) == maxKickIcons {
				return items
			}
		}
	}
	return items
}

// SyncKick runs only on explicit operator action. An empty room must not
// consume the rate limit while the broadcaster is waiting for a message.
func (c *Cache) SyncKick(ctx context.Context, room, mode string, events []chat.Event) (Result, error) {
	items := kickIcons(events, room, mode)
	if len(items) == 0 {
		return Result{}, noKickEmotes
	}
	return c.syncPack(ctx, "kick", "kick", true, func(context.Context) ([]Item, error) { return items, nil })
}

package emotes

import (
	"context"
	"errors"
	"regexp"

	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/chat"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/platform/acicon"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/platform/czicon"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/platform/gifticon"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/platform/sricon"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/platform/yticon"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/rooms"
)

const RecentIconLimit = 24
const biliIconOrigin = "https://i0.hdslb.com/bfs/live/"

var (
	biliIconFile     = regexp.MustCompile(`^[a-f0-9]{40}\.(?:png|webp|gif)$`)
	biliIconRoom     = regexp.MustCompile(`^[1-9][0-9]{0,18}$`)
	ErrAcFunIcons    = errors.New("请先接收当前 AcFun 直播间的富文本表情或带图礼物")
	ErrDouyuIcons    = errors.New("请先在当前斗鱼直播间收到带图礼物")
	ErrChzzkIcons    = errors.New("请先接收当前 CHZZK 频道的原生表情")
	ErrShowroomIcons = errors.New("请先在当前 SHOWROOM 房间收到带图礼物")
	ErrBiliIcons     = errors.New("请先接收当前哔哩哔哩房间的表情弹幕或带图礼物")
	ErrYouTubeIcons  = errors.New("请先在本场 YouTube 网页聊天中接收自定义表情")
)

// The desktop selects icons from previously received messages. Neither
// raw URLs nor user-supplied file names are accepted by the HTTP handler.
func (c *Cache) SyncBilibili(ctx context.Context, room string, icons []chat.NativeIcon) (Result, error) {
	if !biliIconRoom.MatchString(room) {
		return Result{}, ErrBiliIcons
	}
	return c.syncRecentIcons(ctx, "bilibili", room, icons, func(v chat.NativeIcon) bool {
		return biliIconFile.MatchString(v.File) && validName(v.Code) || giftImage("bilibili", v)
	}, ErrBiliIcons)
}

func (c *Cache) SyncYouTube(ctx context.Context, video string, icons []chat.NativeIcon) (Result, error) {
	if !yticon.ValidVideo(video) {
		return Result{}, ErrYouTubeIcons
	}
	return c.syncRecentIcons(ctx, "youtube", video, icons, func(v chat.NativeIcon) bool {
		return yticon.Valid(v.Code, v.File)
	}, ErrYouTubeIcons)
}

func (c *Cache) SyncAcFun(ctx context.Context, room string, icons []chat.NativeIcon) (Result, error) {
	if _, err := rooms.Extra("acfun", room); err != nil {
		return Result{}, ErrAcFunIcons
	}
	return c.syncRecentIcons(ctx, "acfun", room, icons, func(v chat.NativeIcon) bool {
		return acicon.Valid(v.File) && validName(v.Code) || giftImage("acfun", v)
	}, ErrAcFunIcons)
}

func giftImage(platform string, v chat.NativeIcon) bool {
	if v.Offset != 0 || gifticon.URL(platform, v.File) == "" {
		return false
	}
	if platform == "bilibili" {
		return gifticon.ValidName(v.Code)
	}
	return gifticon.ValidCaption(v.Code)
}

func (c *Cache) SyncDouyu(ctx context.Context, room string, icons []chat.NativeIcon) (Result, error) {
	if _, err := rooms.Extra("douyu", room); err != nil {
		return Result{}, ErrDouyuIcons
	}
	return c.syncRecentIcons(ctx, "douyu", room, icons, func(v chat.NativeIcon) bool { return giftImage("douyu", v) }, ErrDouyuIcons)
}

func (c *Cache) SyncChzzk(ctx context.Context, room string, icons []chat.NativeIcon) (Result, error) {
	return c.syncRecentIcons(ctx, "chzzk", room, icons, func(v chat.NativeIcon) bool {
		return czicon.URL(room, v.Code, v.File) != ""
	}, ErrChzzkIcons)
}

func (c *Cache) SyncShowroom(ctx context.Context, room string, icons []chat.NativeIcon) (Result, error) {
	if _, err := rooms.Extra("showroom", room); err != nil {
		return Result{}, ErrShowroomIcons
	}
	return c.syncRecentIcons(ctx, "showroom", room, icons, func(v chat.NativeIcon) bool { return v.Offset == 0 && sricon.Valid(v.File) }, ErrShowroomIcons)
}

func validPackLabel(src, name string) bool {
	switch src {
	case "bilibili":
		return gifticon.ValidName(name)
	case "showroom":
		return sricon.ValidLabel(name)
	case "douyu":
		return gifticon.ValidCaption(name)
	case "acfun":
		return validName(name) || gifticon.ValidCaption(name)
	}
	return validName(name)
}

func (c *Cache) syncRecentIcons(ctx context.Context, platform, room string, icons []chat.NativeIcon, valid func(chat.NativeIcon) bool, empty error) (Result, error) {
	items := make([]Item, 0, min(len(icons), RecentIconLimit))
	for _, v := range icons[:min(RecentIconLimit, len(icons))] {
		if !idPattern.MatchString(v.ID) || !validPackLabel(platform, v.Code) || !valid(v) {
			continue
		}
		gift := platform == "showroom" || giftImage(platform, v)
		items = append(items, Item{ID: v.ID, Name: v.Code, RoomID: room, Gift: gift, stickerPath: v.File})
	}
	if len(items) == 0 {
		return Result{}, empty
	}
	return c.syncPack(ctx, platform, platform, true, func(context.Context) ([]Item, error) { return items, nil })
}

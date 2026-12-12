package emotes

import (
	"context"
	"errors"
	"regexp"

	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/chat"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/platform/acicon"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/platform/czicon"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/rooms"
)

const BiliIconLimit = 24
const AcFunIconLimit = 24
const ChzzkIconLimit = 24
const biliIconOrigin = "https://i0.hdslb.com/bfs/live/"

var (
	biliIconFile  = regexp.MustCompile(`^[a-f0-9]{40}\.(?:png|webp|gif)$`)
	biliIconRoom  = regexp.MustCompile(`^[1-9][0-9]{0,18}$`)
	ErrAcFunIcons = errors.New("请先接收当前 AcFun 直播间的富文本表情")
	ErrChzzkIcons = errors.New("请先接收当前 CHZZK 频道的原生表情")
	ErrBiliIcons  = errors.New("请先接收当前哔哩哔哩房间的表情弹幕")
)

// The desktop selects icons from previously received messages. Neither
// raw URLs nor user-supplied file names are accepted by the HTTP handler.
func (c *Cache) SyncBilibili(ctx context.Context, room string, icons []chat.NativeIcon) (Result, error) {
	if !biliIconRoom.MatchString(room) {
		return Result{}, ErrBiliIcons
	}
	return c.syncRecentIcons(ctx, "bilibili", room, icons, BiliIconLimit, func(v chat.NativeIcon) bool { return biliIconFile.MatchString(v.File) }, ErrBiliIcons)
}

func (c *Cache) SyncAcFun(ctx context.Context, room string, icons []chat.NativeIcon) (Result, error) {
	if _, err := rooms.Extra("acfun", room); err != nil {
		return Result{}, ErrAcFunIcons
	}
	return c.syncRecentIcons(ctx, "acfun", room, icons, AcFunIconLimit, func(v chat.NativeIcon) bool { return acicon.Valid(v.File) }, ErrAcFunIcons)
}

func (c *Cache) SyncChzzk(ctx context.Context, room string, icons []chat.NativeIcon) (Result, error) {
	return c.syncRecentIcons(ctx, "chzzk", room, icons, ChzzkIconLimit, func(v chat.NativeIcon) bool {
		return czicon.URL(room, v.Code, v.File) != ""
	}, ErrChzzkIcons)
}

func (c *Cache) syncRecentIcons(ctx context.Context, platform, room string, icons []chat.NativeIcon, limit int, valid func(chat.NativeIcon) bool, empty error) (Result, error) {
	items := make([]Item, 0, min(len(icons), limit))
	for _, v := range icons[:min(limit, len(icons))] {
		if !idPattern.MatchString(v.ID) || !validName(v.Code) || !valid(v) {
			continue
		}
		items = append(items, Item{ID: v.ID, Name: v.Code, RoomID: room, stickerPath: v.File})
	}
	if len(items) == 0 {
		return Result{}, empty
	}
	return c.syncPack(ctx, platform, platform, true, func(context.Context) ([]Item, error) { return items, nil })
}

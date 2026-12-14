package app

import (
	"context"
	"errors"

	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/emotes"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/platform/twitch"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/platform/youtube"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/platform/yticon"
)

// Both operator commands and a completed OAuth exchange invalidate old readers.
func (a *App) resetEmotes() {
	a.emoteCache.Swap(emotes.New()).Close()
}
func (a *App) EmoteCache() *emotes.Cache {
	a.op.Lock()
	defer a.op.Unlock()
	return a.emoteCache.Load()
}

// Only load the selected Owncast site's own images. Replacing a room
// invalidates this cache and cancels an in-progress directory request.
func (a *App) OwncastRoomMatches(cache *emotes.Cache, domain string) bool {
	a.op.Lock()
	defer a.op.Unlock()
	return domain != "" && a.emoteCache.Load() == cache && a.store.Settings().Extra["owncast"] == domain
}

// The room and events come from the same profile snapshot. Do not hold
// the application lock while requesting the individual public images.
func (a *App) KickEmotes(ctx context.Context, cache *emotes.Cache, expected string) (emotes.Result, error) {
	a.op.Lock()
	cfg := a.store.Settings()
	if expected == "" || a.emoteCache.Load() != cache || cfg.Extra["kick"] != expected {
		a.op.Unlock()
		return emotes.Result{}, errors.New("请先添加对应的 Kick 频道")
	}
	events := a.Events.Snapshot("kick")
	a.op.Unlock()
	return cache.SyncKick(ctx, expected, cfg.ExtraMode("kick"), events)
}

// Match the resolved room from the latest event too. A web link may be
// a short alias, while an approved project can omit its room altogether.
func (a *App) BiliEmotes(ctx context.Context, cache *emotes.Cache, room string) (emotes.Result, error) {
	a.op.Lock()
	t := a.store.Settings().Get("bilibili")
	mode := t.Mode
	if mode == "" {
		mode = "official"
	}
	match := (mode == "official" && t.Approved && (t.Room == "" || t.Room == room)) ||
		(mode == "web" && t.DirectReadApproved && t.Room != "")
	if !match || room == "" || a.emoteCache.Load() != cache {
		a.op.Unlock()
		return emotes.Result{}, emotes.ErrBiliIcons
	}
	icons := a.Events.RecentIcons("bilibili", room, mode, emotes.RecentIconLimit)
	a.op.Unlock()
	return cache.SyncBilibili(ctx, room, icons)
}

// Channel links resolve to a video at connection time. RecentIcons stops
// at the first video or protocol change, including a new live on a channel.
func (a *App) YouTubeEmotes(ctx context.Context, cache *emotes.Cache, video string) (emotes.Result, error) {
	a.op.Lock()
	t := a.store.Settings().Get("youtube")
	if t.Mode != "web" || !youtube.ValidWebRoom(t.Room) || !yticon.ValidVideo(video) ||
		(yticon.ValidVideo(t.Room) && t.Room != video) || a.emoteCache.Load() != cache {
		a.op.Unlock()
		return emotes.Result{}, emotes.ErrYouTubeIcons
	}
	icons := a.Events.RecentIcons("youtube", video, "web", emotes.RecentIconLimit)
	a.op.Unlock()
	return cache.SyncYouTube(ctx, video, icons)
}

// The room, protocol and profile must be current. RecentIcons accepts
// only typed artwork from the corresponding protocol adapter.
func (a *App) ExtraEmotes(ctx context.Context, cache *emotes.Cache, platform, room string) (emotes.Result, error) {
	load := cache.SyncAcFun
	missing := emotes.ErrAcFunIcons
	switch platform {
	case "acfun":
	case "douyu":
		load, missing = cache.SyncDouyu, emotes.ErrDouyuIcons
	case "chzzk":
		load, missing = cache.SyncChzzk, emotes.ErrChzzkIcons
	case "showroom":
		load, missing = cache.SyncShowroom, emotes.ErrShowroomIcons
	default:
		return emotes.Result{}, errors.New("表情集链接或公开编号不正确")
	}
	a.op.Lock()
	cfg := a.store.Settings()
	mode := cfg.ExtraMode(platform)
	if room == "" || cfg.Extra[platform] != room || (mode != "web" && !(platform == "chzzk" && mode == "official")) || a.emoteCache.Load() != cache {
		a.op.Unlock()
		return emotes.Result{}, missing
	}
	icons := a.Events.RecentIcons(platform, room, mode, emotes.RecentIconLimit)
	a.op.Unlock()
	return load(ctx, room, icons)
}

func (a *App) TwitchEmotes(ctx context.Context, cache *emotes.Cache, channel bool) ([]emotes.Item, error) {
	a.op.Lock()
	defer a.op.Unlock()
	if a.emoteCache.Load() != cache {
		return nil, errors.New("当前直播方案已更改，请重新打开设置")
	}
	c := a.credentials(ctx, a.store.Settings().Get("twitch"), a.store.Temporary("twitch/token"))
	if channel {
		return twitch.ChannelEmotes(ctx, c)
	}
	return twitch.GlobalEmotes(ctx, c)
}

package app

import (
	"context"
	"errors"

	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/emotes"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/platform/twitch"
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
	icons := a.Events.RecentIcons("bilibili", room, mode, emotes.BiliIconLimit)
	a.op.Unlock()
	return cache.SyncBilibili(ctx, room, icons)
}

// Only images from the SDK's typed rich-text segments can be loaded.
// A browser, relay or text-only message cannot request a file by name.
func (a *App) AcFunEmotes(ctx context.Context, cache *emotes.Cache, room string) (emotes.Result, error) {
	a.op.Lock()
	cfg := a.store.Settings()
	if room == "" || cfg.Extra["acfun"] != room || cfg.ExtraMode("acfun") != "web" || a.emoteCache.Load() != cache {
		a.op.Unlock()
		return emotes.Result{}, emotes.ErrAcFunIcons
	}
	icons := a.Events.RecentIcons("acfun", room, "web", emotes.AcFunIconLimit)
	a.op.Unlock()
	return cache.SyncAcFun(ctx, room, icons)
}

func (a *App) ChzzkEmotes(ctx context.Context, cache *emotes.Cache, room string) (emotes.Result, error) {
	a.op.Lock()
	cfg := a.store.Settings()
	mode := cfg.ExtraMode("chzzk")
	if room == "" || cfg.Extra["chzzk"] != room || (mode != "official" && mode != "web") || a.emoteCache.Load() != cache {
		a.op.Unlock()
		return emotes.Result{}, emotes.ErrChzzkIcons
	}
	icons := a.Events.RecentIcons("chzzk", room, mode, emotes.ChzzkIconLimit)
	a.op.Unlock()
	return cache.SyncChzzk(ctx, room, icons)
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

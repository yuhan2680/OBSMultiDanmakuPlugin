package emotes

import (
	"context"
	"encoding/json"
	"errors"
	"net/url"
	"regexp"
	"strconv"
	"strings"

	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/rooms"
)

var (
	notFound       = errors.New("没有找到表情目录，请核对公开编号或频道")
	noPublicEmotes = errors.New("这个目录没有可显示的公开表情")
	invalidRef     = errors.New("表情集链接或公开编号不正确")
	sevenSet       = regexp.MustCompile(`^(?:[a-f0-9]{24}|[0-7][0-9A-HJKMNP-TV-Z]{25})$`)
	ffzRoom        = regexp.MustCompile(`^[a-zA-Z0-9_]{1,25}$`)
	ytChannel      = regexp.MustCompile(`^UC[A-Za-z0-9_-]{22}$`)
	bttvID         = regexp.MustCompile(`^[1-9][0-9]{0,18}$`)
)

func channelKey(src, platform string) string {
	return src + "-channel-" + platform
}

// Resolve operator-supplied public references locally. Neither chat content,
// credentials, nor IDs obtained from an authenticated API are lookup inputs.
// The URL itself is never requested.
func channelReference(src, platform, input string) (string, error) {
	ref := strings.TrimSpace(input)
	if len(ref) > 256 || strings.ContainsAny(ref, "?#%\\") {
		return "", invalidRef
	}
	if strings.Contains(ref, ":") {
		u, err := url.Parse(ref)
		if err != nil || u.Scheme != "https" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || u.Opaque != "" {
			return "", invalidRef
		}
		host := strings.ToLower(u.Host)
		var prefix string
		switch {
		case src == "altstream" && platform == "altstream" && host == "altstream.online":
			prefix = "/"
		case src == "7tv" && (host == "7tv.app" || host == "7tv.io"):
			prefix = "/emote-sets/"
		case src == "ffz" && platform == "twitch" && (host == "www.frankerfacez.com" || host == "frankerfacez.com" || host == "www2.frankerfacez.com"):
			prefix = "/channel/"
		default:
			return "", invalidRef
		}
		id, ok := strings.CutPrefix(u.Path, prefix)
		if !ok {
			return "", invalidRef
		}
		ref = strings.TrimSuffix(id, "/")
	}
	switch {
	case src == "owncast" && platform == "owncast":
		if _, err := rooms.Extra("owncast", ref); err == nil {
			return ref, nil
		}
	case src == "altstream" && platform == "altstream":
		ref = strings.ToLower(ref)
		if _, err := rooms.Extra("altstream", ref); err == nil {
			return ref, nil
		}
	case src == "twitch" && platform == "twitch" && ref == "":
		return "", nil
	case src == "7tv" && supported(src, platform) && sevenSet.MatchString(ref):
		return ref, nil
	case (src == "bttv" || src == "ffz") && platform == "youtube" && ytChannel.MatchString(ref):
		return ref, nil
	case src == "bttv" && platform == "twitch" && bttvID.MatchString(ref):
		return ref, nil
	case src == "ffz" && platform == "twitch" && ffzRoom.MatchString(ref):
		return strings.ToLower(ref), nil
	}
	return "", invalidRef
}

// SyncChannel installs one set per source and destination. Only Twitch's
// own directory can request the callback that uses Twitch authorization.
func (c *Cache) SyncChannel(ctx context.Context, src, platform, reference string, twitch func(context.Context) ([]Item, error)) (Result, error) {
	ref, err := channelReference(src, platform, reference)
	if err != nil {
		return Result{}, err
	}
	return c.syncPack(ctx, src, platform, true, func(ctx context.Context) ([]Item, error) {
		if src == "twitch" {
			if twitch == nil {
				return nil, unavailable
			}
			items, err := twitch(ctx)
			if err == nil && len(items) == 0 {
				err = noPublicEmotes
			}
			return items, err
		}
		return c.channelDirectory(ctx, src, platform, ref)
	})
}

func (c *Cache) channelDirectory(ctx context.Context, src, platform, ref string) ([]Item, error) {
	var address string
	switch src {
	case "owncast":
		return c.owncastDirectory(ctx, ref)
	case "altstream":
		return c.altstreamDirectory(ctx, ref)
	case "7tv":
		address = "https://7tv.io/v3/emote-sets/" + ref
	case "bttv":
		address = "https://api.betterttv.net/3/cached/users/" + platform + "/" + ref
	case "ffz":
		address = "https://api.frankerfacez.com/v1/room/"
		if platform == "youtube" {
			address += "yt/"
		}
		address += ref
	default:
		return nil, invalidRef
	}
	raw, err := c.get(ctx, address, 4<<20)
	if err != nil {
		return nil, err
	}
	var items []Item
	switch src {
	case "7tv":
		var r struct {
			ID     string
			Emotes []struct {
				ID, Name string
				Data     struct {
					ID     string
					Listed bool
				}
			}
		}
		if json.Unmarshal(raw, &r) != nil || r.ID != ref {
			return nil, unavailable
		}
		for _, e := range r.Emotes {
			if e.Data.Listed && e.Data.ID == e.ID {
				items = append(items, Item{ID: e.ID, Name: e.Name})
			}
		}
	case "bttv":
		type entry struct {
			ID, Code     string
			Modifier     bool
			Restrictions *json.RawMessage
		}
		var r struct {
			ChannelEmotes, SharedEmotes []entry
			ProviderID                  string
		}
		if json.Unmarshal(raw, &r) != nil || (r.ProviderID != "" && r.ProviderID != ref) {
			return nil, unavailable
		}
		for _, list := range [][]entry{r.ChannelEmotes, r.SharedEmotes} {
			for _, e := range list {
				if !e.Modifier && e.Restrictions == nil {
					items = append(items, Item{ID: e.ID, Name: e.Code})
				}
			}
		}
	case "ffz":
		var r struct {
			Room struct {
				ID      string
				Youtube string `json:"youtube_id"`
				Set     int64
			}
			Sets map[string]struct {
				Emoticons []struct {
					ID                       int64
					Name                     string
					Public, Hidden, Modifier bool
					Status                   int
				}
			}
		}
		if json.Unmarshal(raw, &r) != nil || r.Room.Set <= 0 ||
			(platform == "twitch" && !strings.EqualFold(r.Room.ID, ref)) ||
			(platform == "youtube" && r.Room.Youtube != ref) {
			return nil, unavailable
		}
		set, ok := r.Sets[strconv.FormatInt(r.Room.Set, 10)]
		if !ok {
			return nil, unavailable
		}
		for _, e := range set.Emoticons {
			if e.ID > 0 && e.Public && e.Status == 1 && !e.Hidden && !e.Modifier {
				items = append(items, Item{ID: strconv.FormatInt(e.ID, 10), Name: e.Name})
			}
		}
	}
	if len(items) == 0 {
		return nil, noPublicEmotes
	}
	return items, nil
}

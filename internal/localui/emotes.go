package localui

import (
	"context"
	"net/http"
	"strings"

	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/emotes"
)

func (s *Server) emoteRead(w http.ResponseWriter, path string) bool {
	if path == "/api/emotes" {
		cache := s.app.EmoteCache()
		items, revision := cache.Snapshot()
		jsonOut(w, 200, map[string]any{"items": items, "session": cache.Session, "revision": revision})
		return true
	}
	rest, ok := strings.CutPrefix(path, "/api/emotes/image/")
	if !ok {
		return false
	}
	cache := s.app.EmoteCache()
	session, pathID, ok := strings.Cut(rest, "/")
	if !ok || cache.Session != session {
		w.WriteHeader(http.StatusNotFound)
		return true
	}
	src, id, ok := strings.Cut(pathID, "/")
	if !ok {
		w.WriteHeader(http.StatusNotFound)
		return true
	}
	a, ok := cache.Image(src, id)
	if !ok {
		w.WriteHeader(http.StatusNotFound)
		return true
	}
	w.Header().Set("Content-Type", a.MIME)
	w.Write(a.Data)
	return true
}
func (s *Server) emoteCommand(w http.ResponseWriter, r *http.Request, path string) bool {
	if r.Method != "POST" {
		return false
	}
	if path != "/api/emotes/import" && path != "/api/emotes/sync" && path != "/api/emotes/clear" {
		return false
	}
	cache := s.app.EmoteCache()
	if r.Header.Get("X-Emote-Session") != cache.Session {
		fail(w, 409, "当前直播方案已更改，请重新打开设置")
		return true
	}
	switch path {
	case "/api/emotes/import":
		var data struct {
			Platform, Name string
			Data           []byte
		}
		if body(w, r, &data, false) {
			items, err := cache.Import(data.Platform, data.Name, data.Data)
			if err != nil {
				reply(w, err)
			} else {
				jsonOut(w, 200, items)
			}
		}
	case "/api/emotes/sync":
		var data struct {
			Provider       string `json:"provider"`
			Platform       string `json:"platform"`
			Confirm        bool   `json:"confirm"`
			Channel        bool   `json:"channel"`
			Reference      string `json:"reference"`
			ShareReference bool   `json:"shareReference"`
		}
		if body(w, r, &data, false) {
			if !data.Confirm {
				fail(w, 400, "请先确认加载表情包")
				return true
			}
			if data.Platform == "" {
				data.Platform = "twitch"
			}
			if data.Provider == "owncast" && !s.app.OwncastRoomMatches(cache, data.Reference) {
				fail(w, 400, "请先添加对应的 Owncast 房间")
				return true
			}
			thirdParty := data.Channel && data.Provider != "twitch"
			if data.ShareReference != thirdParty || (!thirdParty && data.Reference != "") {
				fail(w, 400, "请确认向所选服务提供公开表情编号")
				return true
			}
			lookup := func(ctx context.Context) ([]emotes.Item, error) {
				return s.app.TwitchEmotes(ctx, cache, data.Channel)
			}
			var pack emotes.Result
			var err error
			if data.Provider == "bilibili" {
				if !data.Channel || data.Platform != "bilibili" || data.Reference == "" {
					fail(w, 400, "请先接收当前哔哩哔哩房间的表情弹幕")
					return true
				}
				pack, err = s.app.BiliEmotes(r.Context(), cache, data.Reference)
			} else if data.Provider == "youtube" {
				if !data.Channel || data.Platform != "youtube" || data.Reference == "" {
					fail(w, 400, emotes.ErrYouTubeIcons.Error())
					return true
				}
				pack, err = s.app.YouTubeEmotes(r.Context(), cache, data.Reference)
			} else if data.Provider == "acfun" || data.Provider == "chzzk" || data.Provider == "showroom" || data.Provider == "douyu" {
				if !data.Channel || data.Platform != data.Provider || data.Reference == "" {
					fail(w, 400, "表情集链接或公开编号不正确")
					return true
				}
				pack, err = s.app.ExtraEmotes(r.Context(), cache, data.Provider, data.Reference)
			} else if data.Provider == "kick" {
				if !data.Channel || data.Platform != "kick" || data.Reference == "" {
					fail(w, 400, "请先添加对应的 Kick 频道")
					return true
				}
				pack, err = s.app.KickEmotes(r.Context(), cache, data.Reference)
			} else if data.Channel {
				pack, err = cache.SyncChannel(r.Context(), data.Provider, data.Platform, data.Reference, lookup)
			} else {
				pack, err = cache.SyncFor(r.Context(), data.Provider, data.Platform, lookup)
			}
			if err != nil {
				reply(w, err)
			} else {
				jsonOut(w, 200, pack)
			}
		}
	case "/api/emotes/clear":
		var data struct{}
		if body(w, r, &data, false) {
			reply(w, cache.Clear())
		}
	default:
		return false
	}
	return true
}

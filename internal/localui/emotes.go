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
			Provider string `json:"provider"`
			Platform string `json:"platform"`
			Confirm  bool   `json:"confirm"`
		}
		if body(w, r, &data, false) {
			if !data.Confirm {
				fail(w, 400, "请先确认加载表情包")
				return true
			}
			if data.Platform == "" {
				data.Platform = "twitch"
			}
			pack, err := cache.SyncFor(r.Context(), data.Provider, data.Platform, func(ctx context.Context) ([]emotes.Item, error) { return s.app.TwitchGlobalEmotes(ctx, cache) })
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

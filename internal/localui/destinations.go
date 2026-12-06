package localui

import (
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/app"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/config"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/media"
	"net/http"
	"slices"
	"strings"
)

// Called only after the standard session cookie, Host, Origin, and CSRF checks.
func (s *Server) destinationCommand(w http.ResponseWriter, r *http.Request, p string) bool {
	name, ok := strings.CutPrefix(p, "/api/destinations/")
	if !ok {
		return false
	}
	switch {
	case name == "save" && r.Method == "POST":
		var in app.DestinationEdit
		if !body(w, r, &in, false) {
			return true
		}
		id, err := s.app.SaveDestination(in)
		if err != nil {
			reply(w, err)
		} else {
			jsonOut(w, 200, map[string]string{"id": id})
		}
	case name == "split" && r.Method == "POST":
		var in struct{ ID, URL string }
		if !body(w, r, &in, false) {
			return true
		}
		if !slices.Contains(config.IDs, in.ID) && !config.IsCustomID(in.ID) && in.ID != "generic" {
			fail(w, 400, "未知的推流目标")
			return true
		}
		base, key, err := media.SplitIngest(in.ID, in.URL, true)
		if err != nil {
			reply(w, err)
		} else {
			jsonOut(w, 200, map[string]string{"base": base, "key": key})
		}
	case strings.HasSuffix(name, "/probe") && r.Method == "POST":
		if !body(w, r, &struct{}{}, true) {
			return true
		}
		result, err := s.app.ProbeDestination(r.Context(), strings.TrimSuffix(name, "/probe"))
		if err != nil {
			reply(w, err)
		} else {
			jsonOut(w, 200, result)
		}
	case config.IsCustomID(name) && r.Method == "DELETE":
		if !body(w, r, &struct{}{}, true) {
			return true
		}
		reply(w, s.app.DeleteDestination(name))
	default:
		fail(w, 404, "未知的目标操作")
	}
	return true
}

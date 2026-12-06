package localui

import (
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/config"
	"net/http"
)

func (s *Server) profileCommand(w http.ResponseWriter, r *http.Request, p string) bool {
	if r.Method != "POST" {
		return false
	}
	switch p {
	case "/api/profiles/new":
		var in struct {
			Name     string           `json:"name"`
			Settings *config.Settings `json:"settings,omitempty"`
		}
		if body(w, r, &in, false) {
			v, err := s.app.CreateProfile(in.Name, in.Settings)
			if err != nil {
				reply(w, err)
			} else {
				jsonOut(w, 201, v)
			}
		}
	case "/api/profiles/select":
		var in struct {
			ID string `json:"id"`
		}
		if body(w, r, &in, false) {
			reply(w, s.app.SelectProfile(in.ID))
		}
	default:
		return false
	}
	return true
}

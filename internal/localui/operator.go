package localui

import (
	"context"
	"net/http"
	"strings"
	"time"

	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/app"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/config"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/desktop"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/obs"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/overlay"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/release"
)

func (s *Server) operatorCommand(w http.ResponseWriter, r *http.Request, p string) bool {
	if r.Method != "POST" {
		return false
	}
	switch p {
	case "/api/overlay/groups":
		var group struct {
			Mode  string         `json:"mode"`
			Style *overlay.Style `json:"style"`
		}
		if body(w, r, &group, false) {
			reply(w, s.app.Overlay.Group(group.Mode, group.Style))
		}
		return true
	case "/api/obs/qr":
		readObsQR(w, r)
		return true
	case "/api/dock/ticket":
		if body(w, r, &struct{}{}, true) {
			jsonOut(w, 200, map[string]string{"url": s.BrowserURL()})
		}
		return true
	case "/api/release/check":
		if body(w, r, &struct{}{}, true) {
			v, err := release.Check(r.Context())
			if err != nil {
				reply(w, err)
			} else {
				jsonOut(w, 200, v)
			}
		}
		return true
	case "/api/desktop/startup":
		if !s.primary {
			fail(w, 400, "登录启动选项仅适用于默认控制台实例")
			return true
		}
		var f struct {
			Enabled bool `json:"enabled"`
		}
		if body(w, r, &f, false) {
			reply(w, desktop.SetStartup(f.Enabled))
		}
		return true
	}
	if id, ok := strings.CutPrefix(p, "/api/overlay/"); ok {
		var opts overlay.Options
		if body(w, r, &opts, false) {
			reply(w, s.app.Overlay.Set(id, opts))
		}
		return true
	}
	if p == "/api/automation" {
		var prefs config.Automation
		if body(w, r, &prefs, false) {
			reply(w, s.app.SetAutomation(prefs))
		}
		return true
	}
	if !strings.HasPrefix(p, "/api/obs/") {
		return false
	}
	ctx, cancel := context.WithTimeout(r.Context(), 8*time.Second)
	defer cancel()
	switch p {
	case "/api/obs/pair":
		var form app.PairRequest
		if body(w, r, &form, false) {
			reply(w, s.app.Pair(ctx, form))
		}
	case "/api/obs/profile/write":
		var form struct {
			ID string `json:"id"`
		}
		if body(w, r, &form, false) {
			name, err := s.app.WriteProfile(form.ID)
			if err != nil {
				reply(w, err)
			} else {
				jsonOut(w, 200, map[string]string{"backup": name})
			}
		}
	default:
		if !body(w, r, &struct{}{}, true) {
			return true
		}
		switch p {
		case "/api/obs/unpair":
			s.app.Unpair()
			reply(w, nil)
		case "/api/obs/configure":
			reply(w, s.app.ConfigureStudio(ctx))
		case "/api/obs/inspect":
			report, err := s.app.InspectStudio(ctx)
			if err != nil {
				reply(w, err)
			} else {
				jsonOut(w, 200, report)
			}
		case "/api/obs/profile/preview":
			profile, err := obs.CurrentProfile()
			if err != nil {
				reply(w, err)
			} else {
				jsonOut(w, 200, profile)
			}
		default:
			http.NotFound(w, r)
		}
	}
	return true
}

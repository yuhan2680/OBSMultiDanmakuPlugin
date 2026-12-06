package localui

import (
	"context"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/chat"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/config"
	"net/http"
	"slices"
	"time"
)

func (s *Server) sourceCommand(w http.ResponseWriter, r *http.Request, p string) bool {
	if r.Method != "POST" {
		return false
	}
	ctx, cancel := context.WithTimeout(r.Context(), 12*time.Second)
	defer cancel()
	switch p {
	case "/api/chat/export":
		var in struct {
			Platform string `json:"platform"`
			Format   string `json:"format"`
			Confirm  bool   `json:"confirm"`
		}
		if !body(w, r, &in, false) {
			return true
		}
		mt := map[string]string{"json": "application/json", "csv": "text/csv; charset=utf-8", "txt": "text/plain; charset=utf-8"}[in.Format]
		if !in.Confirm || !slices.Contains(config.IDs, in.Platform) || mt == "" {
			fail(w, 400, "请选择单个平台、文件格式并确认导出")
			return true
		}
		w.Header().Set("Content-Type", mt)
		w.Header().Set("Content-Disposition", `attachment; filename="`+in.Platform+"-chat."+in.Format+`"`)
		_ = chat.WriteExport(w, in.Format, s.app.Events.Snapshot(in.Platform))
	case "/api/youtube/broadcasts":
		if !body(w, r, &struct{}{}, true) {
			return true
		}
		list, err := s.app.Broadcasts(ctx)
		if err != nil {
			reply(w, err)
		} else {
			jsonOut(w, 200, list)
		}
	case "/api/platform/ingest":
		var in struct {
			Platform    string `json:"platform"`
			Video       string `json:"video"`
			SessionOnly bool   `json:"sessionOnly"`
		}
		if body(w, r, &in, false) {
			reply(w, s.app.FetchIngest(ctx, in.Platform, in.Video, in.SessionOnly))
		}
	case "/api/platform/send":
		var in struct {
			ProfileID     string `json:"profileID"`
			Platform      string `json:"platform"`
			Text          string `json:"text"`
			ReplyID       string `json:"replyID"`
			OnlyConnected bool   `json:"onlyConnected"`
		}
		if body(w, r, &in, false) {
			reply(w, s.app.SendChat(ctx, in.ProfileID, in.Platform, in.Text, in.ReplyID, in.OnlyConnected))
		}
	default:
		return false
	}
	return true
}

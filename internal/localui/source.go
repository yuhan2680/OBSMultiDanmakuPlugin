package localui

import (
	"context"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/app"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/chat"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/config"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/rooms"
	"net/http"
	"slices"
	"strings"
	"time"
)

func extraSite(id string) bool { _, ok := rooms.Lookup(id); return ok }

func (s *Server) sourceCommand(w http.ResponseWriter, r *http.Request, p string) bool {
	if r.Method != "POST" {
		return false
	}
	ctx, cancel := context.WithTimeout(r.Context(), 12*time.Second)
	defer cancel()
	switch p {
	case "/api/rooms/approved-web":
		var in struct {
			Platform          string `json:"platform"`
			Room              string `json:"room"`
			WrittenPermission bool   `json:"writtenPermission"`
		}
		if body(w, r, &in, false) {
			reply(w, s.app.ConfirmWeb(r.Header.Get("X-Profile-ID"), r.Header.Get("X-Config-Revision"), in.Platform, in.Room, in.WrittenPermission))
		}
	case "/api/rooms/obs17":
		var in struct {
			Room  string         `json:"room"`
			Ports chat.DockPorts `json:"ports"`
		}
		if body(w, r, &in, false) {
			reply(w, s.app.ConfirmOBS17(r.Header.Get("X-Profile-ID"), r.Header.Get("X-Config-Revision"), in.Room, in.Ports))
		}
	case "/api/rooms/kick":
		var cmd app.KickCommand
		if body(w, r, &cmd, false) {
			reply(w, s.app.KickAction(r.Header.Get("X-Profile-ID"), r.Header.Get("X-Config-Revision"), cmd))
		}
	case "/api/rooms/twitcasting", "/api/rooms/chzzk", "/api/rooms/cime", "/api/rooms/vklive":
		var cmd app.CreatorCommand
		if body(w, r, &cmd, false) {
			reply(w, s.app.CreatorAction(ctx, strings.TrimPrefix(p, "/api/rooms/"), r.Header.Get("X-Profile-ID"), r.Header.Get("X-Config-Revision"), cmd))
		}
	case "/api/rooms/resolve", "/api/rooms/connect":
		var in struct {
			Link        string              `json:"link"`
			Web         bool                `json:"web"`
			Choice      *app.ProtocolChoice `json:"choice,omitempty"`
			SessionOnly bool                `json:"sessionOnly"`
		}
		if !body(w, r, &in, false) {
			return true
		}
		if p == "/api/rooms/resolve" {
			room, err := rooms.Resolve(ctx, in.Link)
			if err != nil {
				reply(w, err)
			} else {
				jsonOut(w, 200, room)
			}
		} else {
			room, err := s.app.ConnectSelectedRoom(ctx, r.Header.Get("X-Profile-ID"), in.Link, in.SessionOnly, in.Web, in.Choice)
			if err != nil {
				reply(w, err)
			} else {
				jsonOut(w, 200, room)
			}
		}
	case "/api/rooms/protocol":
		var in app.ProtocolEdit
		if body(w, r, &in, false) {
			reply(w, s.app.SetProtocol(r.Header.Get("X-Profile-ID"), in))
		}
	case "/api/rooms/local-pair":
		var in struct{ Platform, Room, Mode string }
		if body(w, r, &in, false) {
			pair, err := s.app.LocalPair(r.Header.Get("X-Profile-ID"), in.Platform, in.Room, in.Mode)
			if err != nil {
				reply(w, err)
			} else {
				jsonOut(w, 200, pair)
			}
		}
	case "/api/rooms/browser":
		var in struct {
			Platform, Room, Session string
			Entries                 []app.BrowserEntry
		}
		if body(w, r, &in, false) {
			key, err := s.app.BrowserChat(r.Header.Get("X-Profile-ID"), in.Platform, in.Room, in.Session, in.Entries)
			if err != nil {
				reply(w, err)
			} else {
				jsonOut(w, 200, map[string]string{"session": key})
			}
		}
	case "/api/rooms/action":
		var in struct{ Platform, Room, Action string }
		if body(w, r, &in, false) {
			reply(w, s.app.ExtraAction(r.Header.Get("X-Profile-ID"), in.Platform, in.Room, in.Action))
		}
	case "/api/platform/setup":
		var in struct {
			Platform    string  `json:"platform"`
			Room        *string `json:"room"`
			Ingest      bool    `json:"ingest"`
			Connect     bool    `json:"connect"`
			SessionOnly bool    `json:"sessionOnly"`
		}
		if body(w, r, &in, false) {
			if in.Room == nil {
				fail(w, 400, "请重新打开平台设置并确认直播间")
				return true
			}
			reply(w, s.app.BeginRoomSetupAt(r.Header.Get("X-Profile-ID"), r.Header.Get("X-Config-Revision"), in.Platform, *in.Room, in.Ingest, in.Connect, in.SessionOnly))
		}
	case "/api/youtube/private-mix":
		var in struct {
			Candidate      chat.MixCandidate `json:"candidate"`
			OwnerAgreement bool              `json:"ownerAgreement"`
			PrivateUse     bool              `json:"privateUse"`
			EndSession     string            `json:"endSession"`
		}
		if !body(w, r, &in, false) {
			return true
		}
		if in.EndSession != "" {
			reply(w, s.app.EndPrivateMix(r.Header.Get("X-Profile-ID"), in.EndSession))
		} else {
			reply(w, s.app.ConfirmPrivateMix(ctx, r.Header.Get("X-Profile-ID"), in.Candidate, in.OwnerAgreement, in.PrivateUse))
		}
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
		if !in.Confirm || !(slices.Contains(config.IDs, in.Platform) || extraSite(in.Platform)) || mt == "" {
			fail(w, 400, "请选择单个平台、文件格式并确认导出")
			return true
		}
		events, err := s.app.ChatExport(r.Header.Get("X-Profile-ID"), r.Header.Get("X-Config-Revision"), in.Platform)
		if err != nil {
			reply(w, err)
			return true
		}
		w.Header().Set("Content-Type", mt)
		w.Header().Set("Content-Disposition", `attachment; filename="`+in.Platform+"-chat."+in.Format+`"`)
		_ = chat.WriteExport(w, in.Format, events)
	case "/api/youtube/broadcasts":
		if !body(w, r, &struct{}{}, true) {
			return true
		}
		list, err := s.app.Broadcasts(ctx, r.Header.Get("X-Profile-ID"))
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
			reply(w, s.app.FetchIngestAt(ctx, r.Header.Get("X-Profile-ID"), r.Header.Get("X-Config-Revision"), in.Platform, in.Video, in.SessionOnly))
		}
	case "/api/platform/send":
		var in struct {
			ProfileID     string `json:"profileID"`
			Recipient     string `json:"recipient"`
			Platform      string `json:"platform"`
			Text          string `json:"text"`
			ReplyID       string `json:"replyID"`
			OnlyConnected bool   `json:"onlyConnected"`
		}
		if body(w, r, &in, false) {
			reply(w, s.app.SendChat(ctx, in.ProfileID, in.Platform, in.Recipient, in.Text, in.ReplyID, in.OnlyConnected))
		}
	default:
		return false
	}
	return true
}

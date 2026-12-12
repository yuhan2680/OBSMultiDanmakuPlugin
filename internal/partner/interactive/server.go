// Package interactive verifies authenticated input from authorized mini-apps.
// Douyin and Kuaishou supply unmodified copies of signed deliveries. The original live game remains responsible for platform
// binding, tasks, processing, acknowledgement and settlement.
package interactive

import (
	"crypto/subtle"
	"errors"
	"io"
	"mime"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/chat"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/partner"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/rooms"
)

type Config struct {
	Platform, WebRoom, PairKey string
	// RoomID is a Douyin broadcast id or a Kuaishou binding code. Neither
	// should be inferred from the public channel identifier on a share link.
	RoomID, AppID, HostID, Secret, ExtUUID string
	Approved                               bool
}

type Server struct {
	cfg  Config
	feed partner.Feed
}

func valid(s string, n int) bool {
	return len(s) > 0 && len(s) <= n && utf8.ValidString(s) && strings.IndexFunc(s, unicode.IsControl) < 0
}

func NewServer(c Config) (*Server, error) {
	invalid := errors.New("请核对应用授权、房间绑定和接收服务器配置")
	if _, err := rooms.Extra(c.Platform, c.WebRoom); err != nil || !c.Approved || !partner.ValidKey(c.PairKey) || !valid(c.Secret, 2048) || !valid(c.RoomID, 200) || c.Secret == c.PairKey {
		return nil, invalid
	}
	switch c.Platform {
	case "douyin":
		n, err := strconv.ParseUint(c.RoomID, 10, 64)
		if err != nil || n == 0 || strconv.FormatUint(n, 10) != c.RoomID {
			return nil, invalid
		}
	case "huya", "kuaishou":
		if c.Platform == "huya" && !valid(c.ExtUUID, 128) {
			return nil, invalid
		}
		if !valid(c.AppID, 128) || !valid(c.HostID, 256) {
			return nil, invalid
		}
	default:
		return nil, invalid
	}
	return &Server{cfg: c, feed: partner.Feed{Platform: c.Platform, Room: c.WebRoom, PairKey: c.PairKey, Passive: true}}, nil
}

func (s *Server) Register(m *http.ServeMux) {
	s.feed.Register(m)
	m.HandleFunc("POST /"+s.cfg.Platform+"/events", s.receive)
}
func (s *Server) Cleanup(shutdown bool) error { return s.feed.Cleanup(shutdown) }

func header(r *http.Request, name string) string {
	v := r.Header.Values(name)
	if len(v) != 1 || !valid(v[0], 256) {
		return ""
	}
	return v[0]
}

func fresh(t, timeNow time.Time) bool {
	return !t.Before(timeNow.Add(-5*time.Minute)) && !t.After(timeNow.Add(5*time.Minute))
}
func equal(a, b string) bool { return subtle.ConstantTimeCompare([]byte(a), []byte(b)) == 1 }

func (s *Server) receive(w http.ResponseWriter, r *http.Request) {
	media, _, err := mime.ParseMediaType(header(r, "Content-Type"))
	if err != nil || media != "application/json" {
		w.WriteHeader(http.StatusUnsupportedMediaType)
		return
	}
	limit := int64(512 << 10)
	if s.cfg.Platform == "huya" {
		limit = 5 << 10
	}
	b, err := io.ReadAll(http.MaxBytesReader(w, r.Body, limit))
	if err != nil {
		w.WriteHeader(http.StatusRequestEntityTooLarge)
		return
	}
	if !utf8.Valid(b) {
		w.WriteHeader(400)
		return
	}
	var events []chat.Event
	var status int
	switch s.cfg.Platform {
	case "huya":
		events, status = s.huya(r, b, time.Now())
	case "douyin":
		events, status = s.douyin(r, b, time.Now())
	case "kuaishou":
		events, status = s.kuaishou(r, b, time.Now())
	}
	if status != 200 {
		w.WriteHeader(status)
		return
	}
	for _, e := range events {
		e.Platform, e.RoomID = s.cfg.Platform, s.cfg.WebRoom
		s.feed.Publish(e)
	}
	if s.cfg.Platform == "huya" {
		partner.JSON(w, http.StatusOK, map[string]int{"received": len(events)})
		return
	}
	// Receipt of a mirrored event is never an acknowledgement of gameplay,
	// delivery to a player, rendering, or an in-game purchase.
	if s.cfg.Platform == "kuaishou" {
		partner.JSON(w, 200, map[string]int{"result": 1})
		return
	}
	w.WriteHeader(200)
}

package localui

import (
	"crypto/subtle"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net"
	"net/http"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/app"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/config"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/desktop"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/platform/oauth"
)

//go:embed assets/*.html assets/*.css assets/*.js assets/icon.* notices.txt privacy.md sbom.json
var content embed.FS

var staticFiles = map[string]string{
	"/oauth/vklive":     "assets/vklive-return.html",
	"/vklive-return.js": "assets/vklive-return.js",
	"/":                 "assets/index.html",
	"/app.js":           "assets/app.js",
	"/livecheck.js":     "assets/livecheck.js",
	"/livecheck.css":    "assets/livecheck.css",
	"/bililive.js":      "assets/bililive.js",
	"/app.css":          "assets/app.css",
	"/views.js":         "assets/views.js",
	"/views.css":        "assets/views.css",
	"/controls.js":      "assets/controls.js",
	"/rooms.js":         "assets/rooms.js",
	"/extended.js":      "assets/extended.js",
	"/creators.js":      "assets/creators.js",
	"/kick-output.js":   "assets/kick-output.js",
	"/extended.css":     "assets/extended.css",
	"/destinations.js":  "assets/destinations.js",
	"/destinations.css": "assets/destinations.css",
	"/emotes.js":        "assets/emotes.js",
	"/i18n.js":          "assets/i18n.js",
	"/locale-en.js":     "assets/locale-en.js",
	"/locale-hant.js":   "assets/locale-hant.js",
	"/theme.css":        "assets/theme.css",
	"/icon.png":         "assets/icon.png",
	"/privacy":          "privacy.md",
	"/licenses":         "notices.txt",
	"/sbom":             "sbom.json",
}

var contentTypes = map[string]string{
	"html": "text/html; charset=utf-8",
	"css":  "text/css; charset=utf-8",
	"js":   "text/javascript; charset=utf-8",
	"png":  "image/png",
	"svg":  "image/svg+xml",
	"md":   "text/plain; charset=utf-8",
	"txt":  "text/plain; charset=utf-8",
	"json": "application/json",
}

type Server struct {
	app           *app.App
	host          string
	exit          func()
	session, csrf string
	cookieName    string
	primary       bool
	mu            sync.Mutex
	ticket        string
	expires       time.Time
	streams       chan struct{}
	statusSerial  atomic.Uint64
}

func New(a *app.App, host string, exit func()) *Server {
	_, port, _ := net.SplitHostPort(host)
	return &Server{app: a, host: host, exit: exit, primary: port == fmt.Sprint(config.UIPort), cookieName: "multistream_session_" + port, session: config.Random(), csrf: config.Random(), streams: make(chan struct{}, 8)}
}
func (s *Server) BrowserURL() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.ticket = config.Random()
	s.expires = time.Now().Add(2 * time.Minute)
	return "http://" + s.host + "/#token=" + s.ticket
}
func equal(a, b string) bool { return a != "" && subtle.ConstantTimeCompare([]byte(a), []byte(b)) == 1 }
func jsonOut(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
func fail(w http.ResponseWriter, status int, msg string) {
	jsonOut(w, status, map[string]string{"error": msg})
}
func body(w http.ResponseWriter, r *http.Request, v any, optional bool) bool {
	if optional && r.ContentLength == 0 {
		return true
	}
	mt, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if mt != "application/json" {
		fail(w, 415, "需要 JSON 请求")
		return false
	}
	d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 96<<10))
	d.DisallowUnknownFields()
	if err := d.Decode(v); err != nil || d.Decode(new(any)) != io.EOF {
		fail(w, 400, "请求内容无效或过大")
		return false
	}
	return true
}
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	h := w.Header()
	h.Set("Cache-Control", "no-store")
	h.Set("Referrer-Policy", "no-referrer")
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("X-Frame-Options", "DENY")
	h.Set("Content-Security-Policy", "default-src 'none'; script-src 'self'; style-src 'self'; img-src 'self'; connect-src 'self'; base-uri 'none'; frame-ancestors 'none'; form-action 'none'")
	p := r.URL.EscapedPath()
	if p == "/oauth/vklive" {
		h.Set("Cross-Origin-Opener-Policy", "same-origin")
		h.Set("Cross-Origin-Resource-Policy", "same-origin")
	}
	_, port, _ := net.SplitHostPort(s.host)
	// Twitch, CHZZK and Kick use HTTP callbacks on the literal localhost name.
	// Only state-protected callbacks accept that alias; console APIs keep their
	// original Host, Origin, session and CSRF checks.
	localCallback := r.Method == "GET" && (p == "/oauth/twitch" || p == "/oauth/kick" || p == "/oauth/chzzk") && r.Host == net.JoinHostPort("localhost", port)
	if r.Host != s.host && !localCallback {
		fail(w, 403, "仅接受本机控制台请求")
		return
	}
	if r.Method == "GET" && (p == "/oauth/twitch" || p == "/oauth/kick" || p == "/oauth/chzzk" || p == "/oauth/youtube" || p == "/oauth/cime" || p == "/oauth/twitcasting") {
		c, valid := oauth.ParseCallback(r.URL.RawQuery)
		if !valid || !s.app.Callback(strings.TrimPrefix(p, "/oauth/"), c) {
			fail(w, 400, "授权回调已失效")
			return
		}
		h.Set("Content-Type", "text/plain; charset=utf-8")
		fmt.Fprint(w, "已收到平台回调，请回到本机控制台查看授权结果。")
		return
	}
	origin := r.Header.Get("Origin")
	if (origin != "" && origin != "http://"+s.host) || (r.Method != "GET" && origin != "http://"+s.host) || (strings.HasPrefix(p, "/api/") && r.Header.Get("Sec-Fetch-Site") == "cross-site") {
		fail(w, 403, "来源校验失败")
		return
	}
	if p == "/oauth/vklive" && r.Method == "POST" {
		// The callback tab need not share the console cookie. Its only
		// capability is the outstanding, single-use state. The fragment is
		// sent in the body after the browser has removed it from history.
		mt, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
		if r.URL.RawQuery != "" || r.URL.ForceQuery || mt != "application/x-www-form-urlencoded" ||
			r.Header.Get("X-VK-Callback") != "1" || r.Header.Get("Sec-Fetch-Site") != "" && r.Header.Get("Sec-Fetch-Site") != "same-origin" {
			fail(w, 403, "来源校验失败")
			return
		}
		raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 16384))
		cb, valid := oauth.ParseVKFragment(string(raw), time.Now().Unix())
		if err != nil || !valid || !s.app.Callback("vklive", cb) {
			fail(w, 400, "授权回调已失效")
			return
		}
		w.WriteHeader(http.StatusNoContent)
		return
	}
	if r.Method == "GET" && !strings.HasPrefix(p, "/api/") {
		f, ok := staticFiles[p]
		if !ok {
			http.NotFound(w, r)
			return
		}
		b, err := content.ReadFile(f)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		h.Set("Content-Type", contentTypes[f[strings.LastIndex(f, ".")+1:]])
		w.Write(b)
		return
	}
	if p == "/api/bootstrap" && r.Method == "POST" {
		var in struct {
			Token string `json:"token"`
		}
		if !body(w, r, &in, false) {
			return
		}
		s.mu.Lock()
		valid := equal(s.ticket, in.Token) && time.Now().Before(s.expires)
		if valid {
			s.ticket = ""
		}
		s.mu.Unlock()
		if !valid {
			fail(w, 401, "登录链接已使用或过期。请在程序窗口按回车重新打开控制台")
			return
		}
		http.SetCookie(w, &http.Cookie{Name: s.cookieName, Value: s.session, Path: "/", HttpOnly: true, SameSite: http.SameSiteStrictMode})
		jsonOut(w, 200, map[string]string{"csrf": s.csrf})
		return
	}
	cookie, err := r.Cookie(s.cookieName)
	if err != nil || !equal(cookie.Value, s.session) {
		fail(w, 401, "请在程序窗口按回车打开已授权的控制台")
		return
	}
	if r.Method == "GET" {
		if s.emoteRead(w, p) {
			return
		}
		switch p {
		case "/api/bili-live/qr":
			s.biliQR(w, r)
		case "/api/rooms/sites":
			jsonOut(w, 200, app.ExtraSites())
		case "/api/status":
			jsonOut(w, 200, s.status())
		case "/api/config":
			jsonOut(w, 200, s.app.Form())
		case "/api/destinations":
			jsonOut(w, 200, s.app.Destinations())
		case "/api/events":
			s.events(w, r)
		case "/api/overlay":
			jsonOut(w, 200, s.app.Overlay.Status())
		case "/api/profiles":
			jsonOut(w, 200, s.app.Profiles())
		case "/api/desktop/startup":
			if !s.primary {
				jsonOut(w, 200, map[string]bool{"supported": false})
				return
			}
			on, err := desktop.StartupEnabled()
			jsonOut(w, 200, map[string]bool{"supported": err == nil, "enabled": on})
		case "/api/profiles/export":
			w.Header().Set("Content-Disposition", `attachment; filename="multistream-profile.json"`)
			jsonOut(w, 200, s.app.ExportSettings())
		case "/api/diagnostics":
			w.Header().Set("Content-Disposition", `attachment; filename="multistream-diagnostics.json"`)
			jsonOut(w, 200, s.app.Diagnostics())
		default:
			http.NotFound(w, r)
		}
		return
	}
	if !equal(r.Header.Get("X-CSRF-Token"), s.csrf) {
		fail(w, 403, "操作校验失败，请刷新控制台")
		return
	}
	if r.Method == "POST" && p == "/api/live-check/mark" && s.app.Check != nil {
		var mark struct {
			Key     string `json:"key"`
			Checked *bool  `json:"checked"`
		}
		if !body(w, r, &mark, false) {
			return
		}
		if mark.Checked == nil || !s.app.Check.Mark(mark.Key, *mark.Checked) {
			fail(w, 400, "无效的验收项目")
			return
		}
		jsonOut(w, 200, s.app.Check.Snapshot())
		return
	}
	if r.Method == "POST" && p == "/api/bili-live" {
		s.biliCommand(w, r)
		return
	}
	if s.emoteCommand(w, r, p) || s.operatorCommand(w, r, p) || s.profileCommand(w, r, p) || s.destinationCommand(w, r, p) || s.sourceCommand(w, r, p) {
		return
	}
	if p == "/api/config" && r.Method == "PUT" {
		var f app.Form
		if !body(w, r, &f, false) {
			return
		}
		revision, err := s.app.SaveForm(f)
		if err != nil {
			reply(w, err)
		} else {
			jsonOut(w, 200, map[string]string{"revision": revision})
		}
		return
	}
	if r.Method != "POST" {
		fail(w, 405, "不支持的操作")
		return
	}
	var opts struct {
		SessionOnly      bool   `json:"sessionOnly"`
		BiliProjectCheck string `json:"biliProjectCheck,omitempty"`
	}
	if !body(w, r, &opts, true) {
		return
	}
	profile, revision := r.Header.Get("X-Profile-ID"), r.Header.Get("X-Config-Revision")
	switch p {
	case "/api/ingest/rotate":
		key, saved, err := s.app.RotateAt(profile, revision, opts.SessionOnly)
		if err != nil {
			reply(w, err)
		} else {
			jsonOut(w, 200, map[string]string{"key": key, "revision": saved})
		}
		return
	case "/api/session/start", "/api/session/stop":
		reply(w, s.app.SessionAt(profile, revision, strings.HasSuffix(p, "/start")))
		return
	case "/api/exit":
		jsonOut(w, 200, struct{}{})
		s.exit()
		return
	}
	parts := strings.Split(strings.TrimPrefix(p, "/api/"), "/")
	if len(parts) != 3 || !strings.HasPrefix(p, "/api/") || !slices.Contains(config.IDs, parts[1]) {
		http.NotFound(w, r)
		return
	}
	layer, id, action := parts[0], parts[1], parts[2]
	switch {
	case layer == "targets" && (action == "start" || action == "stop"):
		err = s.app.TargetAt(profile, revision, id, action == "start")
	case layer == "chat" && id == "bilibili" && action == "resume":
		err = s.app.ResumeBiliProject(profile, revision, opts.BiliProjectCheck)
	case layer == "chat" && slices.Contains([]string{"connect", "disconnect", "clear"}, action):
		err = s.app.Chat(r.Header.Get("X-Profile-ID"), id, action, opts.SessionOnly)
	case layer == "auth" && slices.Contains([]string{"begin", "device", "revoke"}, action):
		err = s.app.ChatAt(profile, revision, id, action, opts.SessionOnly)
	case layer == "secrets" && action == "clear":
		err = s.app.ClearSecretsAt(profile, revision, id)
	default:
		http.NotFound(w, r)
		return
	}
	reply(w, err)
}
func reply(w http.ResponseWriter, err error) {
	if err != nil {
		fail(w, 400, err.Error())
		return
	}
	jsonOut(w, 200, struct{}{})
}
func (s *Server) status() map[string]any {
	// HTTP refreshes and SSE snapshots can arrive in the opposite order.
	// Sequence before collecting so a slow older read cannot win.
	serial := s.statusSerial.Add(1)
	st := s.app.Status()
	st["statusSerial"] = serial
	if s.app.Check != nil {
		st["liveCheck"] = s.app.Check.Snapshot()
	}
	st["csrf"] = s.csrf
	return st
}
func (s *Server) events(w http.ResponseWriter, r *http.Request) {
	select {
	case s.streams <- struct{}{}:
		defer func() { <-s.streams }()
	default:
		fail(w, 429, "已达到控制台连接上限")
		return
	}
	history, events, unsub := s.app.Events.Subscribe()
	defer func() { unsub() }()
	rc := http.NewResponseController(w)
	w.Header().Set("Content-Type", "text/event-stream; charset=utf-8")
	send := func(name string, v any) error {
		if err := rc.SetWriteDeadline(time.Now().Add(5 * time.Second)); err != nil && !errors.Is(err, http.ErrNotSupported) {
			return err
		}
		data, err := json.Marshal(v)
		if err != nil {
			return err
		}
		if _, err = fmt.Fprintf(w, "event: %s\ndata: %s\n\n", name, data); err != nil {
			return err
		}
		return rc.Flush()
	}
	if send("snapshot", history) != nil || send("status", s.status()) != nil {
		return
	}
	t := time.NewTicker(time.Second)
	defer t.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case e, ok := <-events:
			if !ok {
				// Snapshot invalidation (clear, deletion or overflow) should
				// remove old rows without waiting for EventSource reconnect.
				unsub()
				history, events, unsub = s.app.Events.Subscribe()
				if send("status", s.status()) != nil || send("snapshot", history) != nil {
					return
				}
				continue
			}
			if (e.MixSession != "" && e.MixSession != s.app.Events.MixSession()) || send("chat", e) != nil {
				return
			}
		case <-t.C:
			if send("status", s.status()) != nil {
				return
			}
		}
	}
}

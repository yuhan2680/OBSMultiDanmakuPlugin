package bililive

import (
	"context"
	"crypto/rand"
	"crypto/sha1"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"sync"
	"time"

	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/partner"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/platform/bilisign"
)

// Config belongs on one approved operator's server. The area is fixed by
// that operator's agreement, never selected by the browser or a callback.
type Config struct {
	Origin, PairKey, ClientID, Secret, Business string
	Area                                        int
	Approved                                    bool
}

type Server struct {
	api            api
	mu             sync.Mutex
	current        *session
	lastRevocation time.Time
}
type session struct {
	key, state, uuid string
	stage            string
	opened, expires  time.Time
	user             identity
	oauth            tokens
	grantURL, token  string
	live             live
	starting         chan struct{}
}

const (
	Authorizing = "authorizing"
	Scanning    = "scanning"
	Ready       = "ready"
	Starting    = "starting"
	Live        = "live"
	Stopping    = "stopping"
	Failed      = "failed"
	Unknown     = "unknown"
	Ended       = "ended"
)

type reply struct {
	Stage    string `json:"stage"`
	Session  string `json:"session,omitempty"`
	ClientID string `json:"clientID,omitempty"`
	State    string `json:"state,omitempty"`
	GrantURL string `json:"grantURL,omitempty"`
	Account  string `json:"account,omitempty"`
	Area     int    `json:"area,omitempty"`
	PushURL  string `json:"pushURL,omitempty"`
}

func NewServer(cfg Config, rt http.RoundTripper) (*Server, error) {
	origin, err := partner.Origin(cfg.Origin)
	if err != nil || !cfg.Approved || !partner.ValidKey(cfg.PairKey) || cfg.ClientID == "" || cfg.Secret == "" || cfg.Business == "" || cfg.Area < 1 {
		return nil, errors.New("请检查已获批的哔哩哔哩应用、合作业务、分区、回调域与配对密钥")
	}
	cfg.Origin = origin
	return &Server{api: api{cfg, partner.HTTP(rt, 6*time.Second), time.Now}}, nil
}

func (s *Server) Register(m *http.ServeMux) {
	m.HandleFunc("GET "+callbackPath, s.oauth)
	m.HandleFunc("POST /bili/grant", s.confirm)
	m.HandleFunc("POST /bili/events", s.event)
	m.HandleFunc("POST /bili/begin", s.begin)
	m.HandleFunc("POST /bili/status", s.status)
	m.HandleFunc("POST /bili/recover", s.status)
	m.HandleFunc("POST /bili/forget", s.forget)
	m.HandleFunc("POST /bili/start", s.start)
	m.HandleFunc("POST /bili/end", s.end)
}

func (s *Server) expire() {
	if cur := s.current; cur != nil && !s.api.now().Before(cur.expires) && cur.stage != Starting && cur.stage != Stopping {
		s.current = nil
	}
}

func (s *Server) Cleanup() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.expire()
}

func (s *Server) begin(w http.ResponseWriter, r *http.Request) {
	if !partner.Authorized(r, s.api.PairKey) {
		w.WriteHeader(403)
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.expire()
	if s.current != nil && s.current.stage != Failed {
		w.WriteHeader(409)
		return
	}
	var id [16]byte
	rand.Read(id[:])
	now := s.api.now()
	cur := &session{key: partner.Key(), state: partner.Key(), uuid: hex.EncodeToString(id[:]), opened: now, expires: now.Add(10 * time.Minute), stage: Authorizing}
	s.current = cur
	partner.JSON(w, 200, reply{Stage: cur.stage, Session: cur.key, ClientID: s.api.ClientID, State: cur.state, Area: s.api.Area})
}

func (s *Server) oauth(w http.ResponseWriter, r *http.Request) {
	q, err := url.ParseQuery(r.URL.RawQuery)
	if r.Method != http.MethodGet || err != nil || len(q["state"]) != 1 || len(q["code"]) > 1 || len(q.Get("code")) > 4096 {
		w.WriteHeader(400)
		return
	}
	s.mu.Lock()
	s.expire()
	cur := s.current
	if cur == nil || cur.stage != Authorizing || cur.state == "" || subtle.ConstantTimeCompare([]byte(q.Get("state")), []byte(cur.state)) != 1 {
		s.mu.Unlock()
		w.WriteHeader(403)
		return
	}
	cur.state = "" // consume once, before any network operation
	s.mu.Unlock()
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	// The operator still has to scan and confirm locally. Do not leak the
	// grant URL, account, client credentials or a session capability here.
	ctx, cancel := context.WithTimeout(r.Context(), 14*time.Second)
	defer cancel()
	t, u, grant, err := tokens{}, identity{}, "", errDenied
	if code := q.Get("code"); code != "" {
		t, u, grant, err = s.api.grant(ctx, code, cur.uuid)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.expire()
	if s.current != cur {
		w.WriteHeader(410)
		return
	}
	if err != nil || !s.lastRevocation.Before(cur.opened) {
		cur.stage = Failed
		http.Error(w, "授权未完成。请返回本机直播台核对应用权限后重试。", 400)
		return
	}
	cur.oauth, cur.user, cur.grantURL, cur.stage = t, u, grant, Scanning
	_, _ = io.WriteString(w, "授权已完成。请返回本机直播台，用哔哩哔哩手机客户端扫码确认本场直播。")
}

func (s *Server) confirm(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 32<<10))
	now := s.api.now()
	if err != nil || !bilisign.Verify(r.Header, body, s.api.ClientID, s.api.Secret, now) {
		w.WriteHeader(403)
		return
	}
	var b struct {
		Act      string `json:"act"`
		Business string `json:"biz_code"`
		OpenID   string `json:"open_id"`
		UUID     string `json:"third_live_uuid"`
		Token    string `json:"live_token"`
		Expires  int64  `json:"expire_in"`
	}
	if json.Unmarshal(body, &b) != nil || b.Act != "live_token" || b.Business != s.api.Business || b.OpenID == "" || b.Token == "" || b.Expires < 1 || b.Expires > 86400 {
		w.WriteHeader(400)
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.expire()
	cur := s.current
	if cur == nil || cur.uuid != b.UUID || cur.user.OpenID != b.OpenID {
		w.WriteHeader(403)
		return
	}
	// Signed retries acknowledge delivery but cannot replace or extend a grant.
	if cur.stage == Scanning {
		sent, _ := strconv.ParseInt(r.Header.Get("X-Bili-Timestamp"), 10, 64)
		exp := time.Unix(sent+b.Expires, 0)
		if !now.Before(exp) {
			w.WriteHeader(410)
			return
		}
		cur.stage, cur.grantURL, cur.token = Ready, "", b.Token
		if exp.Before(cur.expires) {
			cur.expires = exp
		}
	}
	partner.JSON(w, 200, map[string]int{"code": 0})
}

// The general webhook and the one-click grant callback have distinct
// signature schemes specified by Bilibili. Never accept one at the other.
func (s *Server) event(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 32<<10))
	var b struct {
		Event     string `json:"event"`
		Timestamp string `json:"timestamp"`
		Content   struct {
			Data     *int64 `json:"data"`
			OpenID   string `json:"openid"`
			ClientID string `json:"client_id"`
		} `json:"content"`
	}
	if err != nil || json.Unmarshal(body, &b) != nil {
		w.WriteHeader(400)
		return
	}
	if b.Event == "verify_webhooks" && b.Content.Data != nil {
		partner.JSON(w, 200, map[string]int64{"data": *b.Content.Data})
		return
	}
	digest := sha1.New() // The webhook protocol requires SHA1(secret || body).
	digest.Write([]byte(s.api.Secret))
	digest.Write(body)
	signature, err := hex.DecodeString(r.Header.Get("X-Bilibili-Signature"))
	if err != nil || subtle.ConstantTimeCompare(digest.Sum(nil), signature) != 1 || len(r.Header.Values("X-Bilibili-Signature")) != 1 {
		w.WriteHeader(403)
		return
	}
	if b.Event == "deauthorize" && b.Content.ClientID == s.api.ClientID && b.Content.OpenID != "" {
		at, err := time.ParseInLocation(time.DateTime, b.Timestamp, time.FixedZone("UTC+8", 8*3600))
		now := s.api.now()
		if err != nil || at.Before(now.Add(-10*time.Minute)) || at.After(now.Add(10*time.Minute)) {
			w.WriteHeader(400)
			return
		}
		s.mu.Lock()
		if cur := s.current; cur != nil && !at.Before(cur.opened.Truncate(time.Second)) {
			if cur.user.OpenID == b.Content.OpenID {
				s.current = nil
			}
			// Fail closed if revocation overlaps the code exchange. This private
			// server has only one operator and never keeps a set of revoked IDs.
			if cur.stage == Authorizing && cur.state == "" {
				s.lastRevocation = now
			}
		}
		s.mu.Unlock()
	}
	partner.JSON(w, 200, map[string]int{"code": 0})
}

func (s *Server) attached(w http.ResponseWriter, r *http.Request) *session {
	s.expire()
	if s.current == nil || !partner.Authorized(r, s.current.key) {
		w.WriteHeader(410)
		return nil
	}
	return s.current
}

func (s *Server) snapshot(w http.ResponseWriter, cur *session, includeURL bool) {
	v := reply{Stage: cur.stage, Area: s.api.Area, Account: cur.user.Name, GrantURL: cur.grantURL}
	if cur.stage == Live && includeURL {
		v.PushURL = cur.live.PushURL
	}
	partner.JSON(w, 200, v)
}

func (s *Server) status(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if cur := s.attached(w, r); cur != nil {
		s.snapshot(w, cur, r.URL.Path == "/bili/recover")
	}
}

func (s *Server) start(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	cur := s.attached(w, r)
	if cur == nil {
		s.mu.Unlock()
		return
	}
	if cur.stage != Ready || cur.token == "" {
		// A repeated click must never consume the live token twice.
		s.snapshot(w, cur, true)
		s.mu.Unlock()
		return
	}
	token := cur.token
	cur.token, cur.stage = "", Starting
	cur.starting = make(chan struct{})
	defer close(cur.starting)
	s.mu.Unlock()
	// Finish the one upstream operation even if the desktop loses connectivity.
	// It can recover the result with status; an ambiguous start is never retried.
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	info, err := s.api.start(ctx, cur.oauth.Access, cur.user.OpenID, token)
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.current != cur {
		w.WriteHeader(410)
		return
	}
	switch {
	case errors.Is(err, errDenied):
		cur.stage = Failed
		cur.oauth = tokens{}
	case err != nil:
		cur.stage = Unknown
		cur.oauth = tokens{}
	default:
		cur.live, cur.stage = info, Live
		cur.expires = s.api.now().Add(24 * time.Hour)
	}
	s.snapshot(w, cur, true)
}

// Only an operator who has already confirmed the broadcast was ended
// outside this application may discard an otherwise unrecoverable session.
func (s *Server) forget(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	cur := s.attached(w, r)
	if cur == nil {
		return
	}
	if cur.stage == Starting || cur.stage == Stopping {
		w.WriteHeader(409)
		return
	}
	s.current = nil
	partner.JSON(w, 200, reply{Stage: Ended})
}

func (s *Server) end(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	cur := s.attached(w, r)
	if cur == nil {
		s.mu.Unlock()
		return
	}
	if cur.stage == Starting {
		done := cur.starting
		s.mu.Unlock()
		// A desktop shutdown may overlap a request whose HTTP response was
		// lost. Join it and end the same show, even when the desktop exits.
		<-done
		s.mu.Lock()
		if s.current != cur {
			s.mu.Unlock()
			w.WriteHeader(410)
			return
		}
	}
	if cur.stage == Stopping || cur.stage == Unknown {
		s.mu.Unlock()
		w.WriteHeader(409)
		return
	}
	if cur.stage != Live {
		s.current = nil
		s.mu.Unlock()
		partner.JSON(w, 200, reply{Stage: Ended})
		return
	}
	cur.stage = Stopping
	t := cur.oauth
	s.mu.Unlock()
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	defer cancel()
	var err error
	if t.Expires <= s.api.now().Unix()+60 {
		t, err = s.api.exchange(ctx, "", t.Refresh)
	}
	if err == nil {
		err = s.api.end(ctx, t.Access, cur.user.OpenID, cur.uuid, cur.live.LiveKey)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.current != cur {
		w.WriteHeader(410)
		return
	}
	if err != nil {
		if t.Access != "" {
			cur.oauth = t
		}
		cur.stage = Live
		w.WriteHeader(502)
		return
	}
	s.current = nil
	partner.JSON(w, 200, reply{Stage: Ended})
}

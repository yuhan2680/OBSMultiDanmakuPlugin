package media

import (
	"context"
	"crypto/tls"
	"errors"
	"net"
	"net/url"
	"strconv"
	"sync"
	"time"
)

// Engine owns the loopback listener, authenticated publisher and independent outputs.
type Engine struct {
	lifecycle  sync.Mutex
	mu         sync.Mutex
	session    *session
	format     *streamFormat
	targets    map[string]*target
	input      string
	inputError string
	since      time.Time
	inputRate  meter
	dial       func(context.Context, string, string) (net.Conn, error)
	tlsConfig  *tls.Config
}

type session struct {
	ctx      context.Context
	cancel   context.CancelFunc
	listener net.Listener
	key      string
	wg       sync.WaitGroup
	claimed  bool // guarded by Engine.mu
}

type target struct {
	endpoint *url.URL // nil means disabled
	worker   *outputWorker
	running  bool
	blocked  string
	status   TargetStatus
	rate     meter
}

type Status struct {
	Input        string                  `json:"input"`
	Error        string                  `json:"error,omitempty"`
	Codec        string                  `json:"codec"`
	InputBitrate uint64                  `json:"inputBitrate"`
	Uptime       int64                   `json:"uptime"`
	Targets      map[string]TargetStatus `json:"targets"`
}

type TargetStatus struct {
	State     string `json:"state"`
	Error     string `json:"error,omitempty"`
	BytesSent uint64 `json:"bytesSent"`
	Bitrate   uint64 `json:"bitrate"`
	Retries   int    `json:"retries"`
	PlainRTMP bool   `json:"plainRTMP"`
}

type meter struct {
	since, last time.Time
	bytes, bps  uint64
}

func (m *meter) add(n uint64, now time.Time) {
	if m.since.IsZero() {
		m.since = now
	}
	m.last = now
	m.bytes += n
	if d := now.Sub(m.since); d >= time.Second {
		m.bps = uint64(float64(m.bytes*8) / d.Seconds())
		m.bytes = 0
		m.since = now
	}
}

func (m meter) rate(now time.Time) uint64 {
	if now.Sub(m.last) > 2*time.Second {
		return 0
	}
	return m.bps
}

func New() *Engine {
	e := &Engine{input: "IDLE", targets: make(map[string]*target), dial: dialPublic}
	for _, id := range []string{"youtube", "bilibili", "twitch", "generic"} {
		e.targets[id] = &target{status: TargetStatus{State: "DISABLED"}}
	}
	return e
}

func (e *Engine) Status() Status {
	e.mu.Lock()
	defer e.mu.Unlock()
	now := time.Now()
	s := Status{Input: e.input, Error: e.inputError, Targets: make(map[string]TargetStatus, len(e.targets))}
	if e.format != nil {
		s.Codec = "H.264 / AAC-LC"
		s.Uptime = int64(now.Sub(e.since) / time.Second)
		s.InputBitrate = e.inputRate.rate(now)
	}
	for id, t := range e.targets {
		ts := t.status
		ts.Bitrate = t.rate.rate(now)
		s.Targets[id] = ts
	}
	return s
}

func (e *Engine) Start(port int, key string) error {
	e.lifecycle.Lock()
	defer e.lifecycle.Unlock()
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.session != nil {
		return nil
	}
	if port < 1 || port > 65535 || key == "" {
		return errors.New("需要有效的本机端口与 OBS 密钥")
	}
	l, err := net.Listen("tcp4", net.JoinHostPort("127.0.0.1", strconv.Itoa(port)))
	if err != nil {
		return errors.New("无法监听本机 RTMP 端口，请更换端口或关闭占用程序")
	}
	ctx, cancel := context.WithCancel(context.Background())
	s := &session{ctx: ctx, cancel: cancel, listener: l, key: key}
	e.session = s
	e.input = "LISTENING"
	e.inputError = ""
	s.wg.Go(func() { e.accept(s) })
	return nil
}

func (e *Engine) Stop() {
	e.lifecycle.Lock()
	defer e.lifecycle.Unlock()
	e.mu.Lock()
	s := e.session
	if s == nil {
		e.mu.Unlock()
		return
	}
	e.session = nil
	e.input = "STOPPING"
	e.format = nil
	for _, t := range e.targets {
		e.resetTarget(t)
	}
	e.mu.Unlock()
	s.cancel()
	s.listener.Close()
	s.wg.Wait()
	e.mu.Lock()
	e.input = "IDLE"
	e.inputError = ""
	e.mu.Unlock()
}

func (e *Engine) SetTarget(id, baseURL, key string, enabled bool) error {
	var u *url.URL
	var err error
	if enabled {
		u, err = targetURL(id, baseURL, key)
		if err != nil {
			return err
		}
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	t, ok := e.targets[id]
	if !ok {
		return errEndpoint
	}
	if u != nil && t.endpoint != nil && *u == *t.endpoint && t.status.State != "ACTION_REQUIRED" {
		return nil
	}
	t.endpoint = u
	t.blocked = ""
	e.resetTarget(t)
	if enabled && e.format != nil {
		e.startWorker(t)
	}
	return nil
}

// resetTarget invalidates old callbacks by removing the worker before a new generation starts.
func (e *Engine) resetTarget(t *target) {
	if t.worker != nil {
		t.worker.cancel()
		t.worker = nil
	}
	state := "DISABLED"
	if t.endpoint != nil {
		state = "WAITING_FOR_INPUT"
	}
	t.status = TargetStatus{State: state, PlainRTMP: t.endpoint != nil && t.endpoint.Scheme == "rtmp"}
	if t.blocked != "" {
		t.status.State = "ACTION_REQUIRED"
		t.status.Error = t.blocked
	}
	t.rate = meter{}
}

func (e *Engine) updateFormat(s *session, f *streamFormat, discontinuity bool) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.session != s {
		return
	}
	if previous := e.format; previous != nil && !discontinuity && previous.audio == f.audio && previous.video == f.video {
		// Metadata-only updates should initialize future connections without interrupting current viewers.
		e.format = f
		return
	}
	if e.format == nil {
		e.since = time.Now()
		e.inputRate = meter{}
	}
	e.format = f
	e.input = "RECEIVING"
	e.inputError = ""
	for _, t := range e.targets {
		e.resetTarget(t)
		if t.endpoint != nil && t.blocked == "" {
			e.startWorker(t)
		}
	}
}

func (e *Engine) distribute(s *session, p packet) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.session != s || e.format == nil {
		return
	}
	e.inputRate.add(uint64(p.size), time.Now())
	for _, t := range e.targets {
		if w := t.worker; w != nil && w.queue != nil {
			if !w.queue.offer(p) {
				w.abort(errQueueFull)
				w.queue = nil
			}
		}
	}
}

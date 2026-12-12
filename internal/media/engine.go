package media

import (
	"context"
	"crypto/tls"
	"errors"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/config"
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
	latency  latencyHistogram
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
	// Generation lets local sampling distinguish two different publishers
	// even if a disable/enable cycle fits between successive samples.
	Generation uint64 `json:"-"`
	// Successful media writes, not RTMP headers or connection traffic.
	// Keep these local to the opt-in acceptance sampler.
	VideoFrames  uint64      `json:"-"`
	AudioPackets uint64      `json:"-"`
	QueueBytes   int         `json:"queueBytes"`
	QueueResets  int         `json:"queueResets"`
	LatencyP95Ms int64       `json:"latencyP95Ms"`
	LastRetries  []time.Time `json:"lastRetries,omitempty"`
	State        string      `json:"state"`
	Error        string      `json:"error,omitempty"`
	BytesSent    uint64      `json:"bytesSent"`
	Bitrate      uint64      `json:"bitrate"`
	Retries      int         `json:"retries"`
	PlainRTMP    bool        `json:"plainRTMP"`
}

var latencyBounds = [...]int64{1, 2, 5, 10, 20, 50, 100, 250, 500, 1000, 2000, 5000}

type latencyHistogram struct {
	bins  [len(latencyBounds) + 1]uint64
	total uint64
	maxMs int64
}

func (h *latencyHistogram) add(d time.Duration) {
	ms := (d.Nanoseconds() + 999999) / 1000000
	i := 0
	for i < len(latencyBounds) && ms > latencyBounds[i] {
		i++
	}
	h.bins[i]++
	h.total++
	h.maxMs = max(h.maxMs, ms)
}
func (h *latencyHistogram) p95() int64 {
	if h.total == 0 {
		return 0
	}
	target := (h.total*95 + 99) / 100
	var n uint64
	for i, b := range latencyBounds {
		n += h.bins[i]
		if n >= target {
			return b
		}
	}
	return h.maxMs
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
		ts.LatencyP95Ms = t.latency.p95()
		ts.LastRetries = append([]time.Time(nil), ts.LastRetries...)
		if t.worker != nil && t.worker.queue != nil {
			q := t.worker.queue
			q.mu.Lock()
			ts.QueueBytes = q.bytes
			q.mu.Unlock()
		}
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
	e.stop(false)
}

// StopIfUnpublished releases a standby listener only if a publisher has not
// already claimed it, including the interval before the first decoded frame.
func (e *Engine) StopIfUnpublished() bool { return e.stop(true) }

func (e *Engine) stop(onlyStandby bool) bool {
	e.lifecycle.Lock()
	defer e.lifecycle.Unlock()
	e.mu.Lock()
	s := e.session
	if s == nil || (onlyStandby && s.claimed) {
		e.mu.Unlock()
		return false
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
	return true
}

func temporaryTarget(id string) bool {
	return id == "twitcasting" || id == "kick" || id == "chzzk" || id == "cime" || id == "vklive"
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
		// A creator endpoint never consumes a custom destination slot.
		customCount := 0
		for existing := range e.targets {
			if config.IsCustomID(existing) {
				customCount++
			}
		}
		if !temporaryTarget(id) && (!config.IsCustomID(id) || customCount >= 8) {
			return errEndpoint
		}
		t = &target{status: TargetStatus{State: "DISABLED"}}
		e.targets[id] = t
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

// RemoveTarget invalidates queued media and pending callbacks before a custom
// destination disappears from the operator's list.
func (e *Engine) RemoveTarget(id string) {
	if !config.IsCustomID(id) && !temporaryTarget(id) {
		return
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if t := e.targets[id]; t != nil {
		e.resetTarget(t)
		delete(e.targets, id)
	}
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
	t.status = TargetStatus{Generation: t.status.Generation + 1, State: state, PlainRTMP: t.endpoint != nil && t.endpoint.Scheme == "rtmp"}
	if t.blocked != "" {
		t.status.State = "ACTION_REQUIRED"
		t.status.Error = t.blocked
	}
	t.rate = meter{}
	t.latency = latencyHistogram{}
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
	p.received = time.Now()
	e.inputRate.add(uint64(p.size), p.received)
	for _, t := range e.targets {
		if w := t.worker; w != nil && w.queue != nil {
			if !w.queue.offer(p) {
				t.status.QueueResets++
				w.abort(errQueueFull)
				w.queue = nil
			}
		}
	}
}

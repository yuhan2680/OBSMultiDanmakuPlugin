package partner

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"sync"
	"time"

	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/chat"
)

// Feed connects a single approved webhook receiver to one desktop over
// authenticated HTTPS long polling. No messages are retained between readers.
// Start and Stop are serialized independently of webhook delivery.
type Feed struct {
	Platform, Room, PairKey string
	Start                   func(context.Context) error
	Stop                    func(context.Context) error
	Partial                 func() bool
	// Passive inputs are supplied by an authorized upstream application. The
	// transport alone cannot assert that it is delivering events yet.
	Passive bool

	op       sync.Mutex
	mu       sync.Mutex
	session  string
	lastPoll time.Time
	cursor   uint64
	buffer   []entry
	wake     chan struct{}
	seen     map[string]struct{}
	order    []string
	next     int
}

type entry struct {
	event chat.Event
	size  int
}

type batch struct {
	Cursor  uint64       `json:"cursor"`
	Events  []chat.Event `json:"events,omitempty"`
	Skipped uint64       `json:"skipped,omitempty"`
}

type hello struct {
	Room    string `json:"room"`
	Session string `json:"session,omitempty"`
	Partial bool   `json:"partial,omitempty"`
	Waiting bool   `json:"waiting,omitempty"`
}

const (
	lease    = 75 * time.Second
	maxQueue = 512
	maxEvent = 32 << 10
	maxBatch = 96 << 10
)

func (f *Feed) Register(m *http.ServeMux) {
	base := "POST /" + f.Platform
	m.HandleFunc(base+"/connect", f.connect)
	m.HandleFunc(base+"/poll", f.poll)
	m.HandleFunc(base+"/disconnect", f.disconnect)
}

func (f *Feed) connect(w http.ResponseWriter, r *http.Request) {
	if !Authorized(r, f.PairKey) {
		w.WriteHeader(403)
		return
	}
	var request hello
	if Decode(r.Body, &request) != nil || request.Room == "" || request.Room != f.Room {
		w.WriteHeader(400)
		return
	}
	if !f.op.TryLock() {
		w.WriteHeader(409)
		return
	}
	defer f.op.Unlock()
	f.mu.Lock()
	if f.session != "" && !f.expired() {
		f.mu.Unlock()
		w.WriteHeader(409)
		return
	}
	f.reset()
	f.mu.Unlock()
	// Clean up any subscriptions left by an expired reader before subscribing.
	if f.stop() != nil {
		w.WriteHeader(503)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 14*time.Second)
	defer cancel()
	var err error
	if f.Start != nil {
		err = f.Start(ctx)
	}
	if err != nil || ctx.Err() != nil {
		_ = f.stop()
		if errors.Is(err, ErrRejected) {
			w.WriteHeader(403)
		} else {
			w.WriteHeader(502)
		}
		return
	}
	f.mu.Lock()
	key := Key()
	f.session = key
	f.lastPoll = time.Now()
	f.wake = make(chan struct{}, 1)
	f.mu.Unlock()
	JSON(w, 200, hello{Room: f.Room, Session: key, Partial: f.Partial != nil && f.Partial(), Waiting: f.Passive})
}

func (f *Feed) expired() bool { return time.Since(f.lastPoll) > lease }

func (f *Feed) reset() {
	if f.wake != nil {
		close(f.wake)
	}
	f.wake = nil
	f.session = ""
	f.buffer = nil
	f.cursor = 0
	f.seen, f.order, f.next = nil, nil, 0
}

func (f *Feed) stop() error {
	if f.Stop == nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	return f.Stop(ctx)
}

func (f *Feed) disconnect(w http.ResponseWriter, r *http.Request) {
	f.op.Lock()
	defer f.op.Unlock()
	f.mu.Lock()
	if !Authorized(r, f.session) {
		f.mu.Unlock()
		w.WriteHeader(410)
		return
	}
	f.reset()
	f.mu.Unlock()
	if f.stop() != nil {
		w.WriteHeader(503)
		return
	}
	JSON(w, 200, struct{}{})
}

// Cleanup also retries failed removal of the operator's own subscriptions.
func (f *Feed) Cleanup(shutdown bool) error {
	f.op.Lock()
	defer f.op.Unlock()
	f.mu.Lock()
	if !shutdown && f.session != "" && !f.expired() {
		f.mu.Unlock()
		return nil
	}
	f.reset()
	f.mu.Unlock()
	return f.stop()
}

// Active lets a paired producer stop forwarding when its reader is gone.
// Publish repeats the check under the same lock for every event.
func (f *Feed) Active() bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.session != "" && !f.expired()
}

// Publish only accepts the configured platform and room. An overfull queue
// discards the oldest events and exposes the gap in the next poll.
func (f *Feed) Publish(e chat.Event) {
	if e.RoomID != f.Room || e.Platform != f.Platform {
		return
	}
	data, err := json.Marshal(e)
	if err != nil || len(data) > maxEvent {
		return
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.session == "" || f.expired() {
		return
	}
	if id := e.EventID; id != "" {
		if _, dup := f.seen[id]; dup || len(id) > 512 {
			return
		}
		if f.seen == nil {
			f.seen = map[string]struct{}{}
		}
		const limit = 8192
		if len(f.order) == limit {
			delete(f.seen, f.order[f.next])
			f.order[f.next] = id
			f.next = (f.next + 1) % limit
		} else {
			f.order = append(f.order, id)
		}
		f.seen[id] = struct{}{}
	}
	if len(f.buffer) == maxQueue {
		f.buffer[0] = entry{}
		f.buffer = f.buffer[1:]
	}
	f.buffer = append(f.buffer, entry{e, len(data) + 1})
	f.cursor++
	select {
	case f.wake <- struct{}{}:
	default:
	}
}

func (f *Feed) poll(w http.ResponseWriter, r *http.Request) {
	var v struct {
		Cursor uint64 `json:"cursor"`
	}
	if Decode(r.Body, &v) != nil {
		w.WriteHeader(400)
		return
	}
	timer := time.NewTimer(8 * time.Second)
	defer timer.Stop()
	for {
		f.mu.Lock()
		if !Authorized(r, f.session) || f.expired() {
			f.mu.Unlock()
			w.WriteHeader(410)
			return
		}
		if v.Cursor > f.cursor {
			f.mu.Unlock()
			w.WriteHeader(400)
			return
		}
		f.lastPoll = time.Now()
		first := f.cursor - uint64(len(f.buffer))
		if v.Cursor > first {
			// A successful cursor advance acknowledges these entries. Keep
			// only unacknowledged data so a dropped response can be retried.
			n := v.Cursor - first
			clear(f.buffer[:n])
			f.buffer = f.buffer[n:]
			first = v.Cursor
		}
		if v.Cursor < f.cursor {
			reply := batch{Cursor: max(v.Cursor, first)}
			reply.Skipped = reply.Cursor - v.Cursor
			size := 0
			for _, item := range f.buffer[reply.Cursor-first:] {
				if size+item.size > maxBatch {
					break
				}
				size += item.size
				reply.Events = append(reply.Events, item.event)
				reply.Cursor++
			}
			f.mu.Unlock()
			JSON(w, 200, reply)
			return
		}
		wake := f.wake
		f.mu.Unlock()
		select {
		case <-r.Context().Done():
			return
		case <-timer.C:
			JSON(w, 200, batch{Cursor: v.Cursor})
			return
		case <-wake:
		}
	}
}

// Receive returns only normalized events for the selected room, never a
// partner-provided URL, an account token or a generic browser message.
func Receive(ctx context.Context, platform string, c chat.Config, emit func(chat.Event), report func(string, string)) error {
	return receive(ctx, platform, c, emit, report, nil)
}

func receive(ctx context.Context, platform string, c chat.Config, emit func(chat.Event), report func(string, string), rt http.RoundTripper) error {
	origin, err := Origin(c.ClientID)
	if err != nil || c.Secret == nil || !ValidKey(c.Secret("credential")) {
		return fmt.Errorf("请核对合作服务器和配对密钥：%w", chat.ErrAction)
	}
	base := origin + "/" + platform
	httpClient := HTTP(rt, 18*time.Second)
	var start hello
	err = Post(ctx, httpClient, base+"/connect", c.Secret("credential"), hello{Room: c.Room}, &start)
	if errors.Is(err, ErrRejected) {
		return fmt.Errorf("请核对合作服务器配对、房间授权和现有连接：%w", chat.ErrAction)
	}
	if err != nil {
		return err
	}
	if start.Room != c.Room || !ValidKey(start.Session) {
		return fmt.Errorf("合作服务返回了错误的直播间：%w", chat.ErrAction)
	}
	defer func() {
		stop, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		_ = Post(stop, httpClient, base+"/disconnect", start.Session, struct{}{}, &struct{}{})
	}()
	notice := ""
	if start.Partial {
		notice = "聊天已连接，部分互动事件未获订阅"
	}
	state := "CONNECTED"
	if start.Waiting {
		state = "CONNECTING"
		notice = "已连接接收服务，等待已授权的互动消息"
	}
	report(state, notice)
	var cursor uint64
	retries := 0
	for ctx.Err() == nil {
		var page batch
		err = Post(ctx, httpClient, base+"/poll", start.Session, batch{Cursor: cursor}, &page)
		if err != nil {
			if !errors.Is(err, ErrUnavailable) || retries >= 3 {
				return err
			}
			retries++
			report("RETRY_WAIT", "官方事件连接中断，正在恢复")
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(time.Duration(retries) * time.Second):
			}
			continue
		}
		if page.Skipped > ^uint64(0)-cursor || page.Cursor < cursor+page.Skipped || page.Cursor-cursor-page.Skipped != uint64(len(page.Events)) || len(page.Events) > maxQueue {
			return ErrRejected
		}
		if state == "CONNECTING" && len(page.Events) > 0 {
			state = "CONNECTED"
			notice = "正在接收已授权的互动消息"
			report(state, notice)
		}
		if page.Skipped > 0 {
			report("CONNECTED", "积压过多，已跳过部分旧事件")
		} else if retries > 0 {
			report(state, notice)
		}
		retries = 0
		for _, e := range page.Events {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			if e.Platform != platform || e.RoomID != c.Room {
				return ErrRejected
			}
			e.MixSession = ""
			emit(e)
		}
		cursor = page.Cursor
	}
	return ctx.Err()
}

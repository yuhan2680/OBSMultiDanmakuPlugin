package media

import (
	"context"
	"crypto/tls"
	"errors"
	"math/rand/v2"
	"net/url"
	"strings"
	"sync"
	"time"

	rtmp "github.com/bluenviron/gortmplib"
	"github.com/bluenviron/gortmplib/pkg/amf0"
	"github.com/bluenviron/gortmplib/pkg/codecs"
	"github.com/bluenviron/gortmplib/pkg/message"
)

var errQueueFull = errors.New("目标接收过慢，正在等待新的关键帧重新连接")
var errDenied = errors.New("平台拒绝推流，请更新地址或密钥并检查直播间是否已准备好")

type packetQueue struct {
	mu                 sync.Mutex
	ring               [512]packet
	head, count, bytes int
	started            bool
	notify             chan struct{}
}

func newQueue() *packetQueue { return &packetQueue{notify: make(chan struct{}, 1)} }

func (q *packetQueue) offer(p packet) bool {
	q.mu.Lock()
	defer q.mu.Unlock()
	if !q.started && !p.key {
		return true
	}
	if q.count == len(q.ring) || q.bytes+p.size > 8<<20 || (q.count > 0 && p.dts-q.ring[q.head].dts > 2*time.Second) {
		return false
	}
	q.started = true
	q.ring[(q.head+q.count)%len(q.ring)] = p
	q.bytes += p.size
	q.count++
	select {
	case q.notify <- struct{}{}:
	default:
	}
	return true
}

func (q *packetQueue) take() (packet, bool) {
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.count == 0 {
		return packet{}, false
	}
	p := q.ring[q.head]
	q.ring[q.head] = packet{}
	q.head = (q.head + 1) % len(q.ring)
	q.count--
	q.bytes -= p.size
	return p, true
}

type outputWorker struct {
	ctx      context.Context
	cancel   context.CancelFunc
	format   *streamFormat
	endpoint *url.URL
	queue    *packetQueue
	abort    context.CancelCauseFunc
}

func (e *Engine) startWorker(t *target) {
	ctx, cancel := context.WithCancel(e.session.ctx)
	t.worker = &outputWorker{ctx: ctx, cancel: cancel, format: e.format, endpoint: t.endpoint}
	t.status.State = "CONNECTING"
	if t.running {
		return
	}
	t.running = true
	e.session.wg.Go(func() {
		// A single goroutine per destination coalesces config changes while a
		// previous generation is still closing its socket.
		for {
			e.mu.Lock()
			w := t.worker
			if w == nil {
				t.running = false
				e.mu.Unlock()
				return
			}
			e.mu.Unlock()
			e.supervise(w.ctx, t, w, w.format, w.endpoint)
			w.cancel()
			e.mu.Lock()
			if t.worker == w {
				t.worker = nil
			}
			e.mu.Unlock()
		}
	})
}

func (e *Engine) supervise(ctx context.Context, t *target, w *outputWorker, f *streamFormat, u *url.URL) {
	for failures := 0; ctx.Err() == nil; {
		attempt, abort := context.WithCancelCause(ctx)
		e.mu.Lock()
		if t.worker != w {
			e.mu.Unlock()
			abort(nil)
			return
		}
		t.status.State = "CONNECTING"
		w.abort = abort
		e.mu.Unlock()
		start := time.Now()
		err := e.publish(attempt, t, w, f, u)
		if cause := context.Cause(attempt); cause != nil {
			err = cause
		}
		abort(nil)
		if ctx.Err() != nil {
			return
		}
		action, description := describeFailure(err)
		e.mu.Lock()
		if t.worker != w {
			e.mu.Unlock()
			return
		}
		w.queue = nil
		t.rate = meter{}
		t.status.Error = description
		if action {
			t.blocked = description
			t.status.State = "ACTION_REQUIRED"
			e.mu.Unlock()
			return
		}
		t.status.State = "RETRY_WAIT"
		t.status.Retries++
		t.status.LastRetries = append(t.status.LastRetries, time.Now().UTC())
		if len(t.status.LastRetries) > 8 {
			t.status.LastRetries = t.status.LastRetries[1:]
		}
		e.mu.Unlock()
		if time.Since(start) >= 30*time.Second {
			failures = 0
		}
		delay := time.Second << min(failures, 5)
		delay = min(30*time.Second, time.Duration(float64(delay)*(0.8+rand.Float64()*0.4)))
		failures++
		select {
		case <-ctx.Done():
			return
		case <-time.After(delay):
		}
	}
}

func describeFailure(err error) (bool, string) {
	if errors.Is(err, errQueueFull) {
		return false, errQueueFull.Error()
	}
	if errors.Is(err, errPrivate) {
		return true, errPrivate.Error()
	}
	var cert *tls.CertificateVerificationError
	if errors.As(err, &cert) {
		return true, "RTMPS 证书或主机名验证失败，请核对平台提供的地址"
	}
	var reason string
	if err != nil {
		reason = strings.ToLower(err.Error())
	}
	for _, s := range []string{"denied", "reject", "authentication", "credentials are required", "badname", "unauthorized", "forbidden", "invalid stream", "bad result:"} {
		if strings.Contains(reason, s) {
			return true, errDenied.Error()
		}
	}
	if errors.Is(err, errDenied) {
		return true, errDenied.Error()
	}
	return false, "推流连接中断或超时，请检查网络和平台地址"
}

// Monitor asynchronous publish denials; Writer itself drains acknowledgments and pings.
type monitoredConn struct{ *rtmp.Client }

func (c monitoredConn) Read() (message.Message, error) {
	msg, err := c.Client.Read()
	if cmd, ok := msg.(*message.CommandAMF0); ok {
		if cmd.Name == "_error" {
			return nil, errDenied
		}
		if cmd.Name == "onStatus" && len(cmd.Arguments) > 1 {
			var obj amf0.Object
			switch v := cmd.Arguments[1].(type) {
			case amf0.Object:
				obj = v
			case amf0.ECMAArray:
				obj = amf0.Object(v)
			}
			if level, _ := obj.Get("level"); level == "error" {
				return nil, errDenied
			}
		}
	}
	return msg, err
}

func (e *Engine) publish(ctx context.Context, t *target, w *outputWorker, f *streamFormat, u *url.URL) error {
	client := &rtmp.Client{URL: u, Publish: true, DialContext: e.dial, TLSConfig: e.tlsConfig}
	connect, done := context.WithTimeout(ctx, 8*time.Second)
	err := client.Initialize(connect)
	done()
	if err != nil {
		return err
	}
	defer client.Close()
	stopClose := context.AfterFunc(ctx, client.Close)
	defer stopClose()
	conn := client.NetConn()
	conn.SetWriteDeadline(time.Now().Add(5 * time.Second))
	video := &rtmp.Track{Codec: f.video}
	audio := &rtmp.Track{Codec: &codecs.MPEG4Audio{Config: f.audio}}
	writer := &rtmp.Writer{Conn: monitoredConn{client}, Tracks: []*rtmp.Track{video, audio}}
	if err = writer.Initialize(); err != nil {
		return err
	}
	closed := make(chan struct{})
	var remoteErr error
	go func() { remoteErr = writer.Wait(); close(closed) }()
	defer func() { client.Close(); <-closed }()
	if len(f.metadata) > 0 {
		if err := client.Write(&message.DataAMF0{ChunkStreamID: 4, MessageStreamID: 0x1000000, Payload: amf0.Data{"@setDataFrame", "onMetaData", f.metadata}}); err != nil {
			return err
		}
	}
	q := newQueue()
	e.mu.Lock()
	if t.worker != w || ctx.Err() != nil {
		e.mu.Unlock()
		return context.Canceled
	}
	w.queue = q
	e.mu.Unlock()
	var origin time.Duration
	first := true
	var accounted uint64
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-closed:
			return remoteErr
		default:
		}
		p, ok := q.take()
		if !ok {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-closed:
				return remoteErr
			case <-q.notify:
			}
			continue
		}
		if first {
			origin = p.dts
			first = false
		}
		dts := p.dts - origin
		if dts < 0 {
			continue
		} // Audio with an earlier DTS may arrive just after the first IDR.
		conn.SetWriteDeadline(time.Now().Add(5 * time.Second))
		if p.video != nil {
			err = writer.WriteH264(video, dts+p.offset, dts, p.video)
		} else {
			err = writer.WriteMPEG4Audio(audio, dts, p.audio)
		}
		if err != nil {
			return err
		}
		total := client.BytesSent()
		e.mu.Lock()
		if t.worker == w {
			delta := total - accounted
			t.status.BytesSent += delta
			if p.video != nil {
				t.status.VideoFrames++
			} else {
				t.status.AudioPackets++
			}
			now := time.Now()
			t.rate.add(delta, now)
			t.latency.add(now.Sub(p.received))
			t.status.State = "PUBLISHING"
			t.status.Error = ""
		}
		e.mu.Unlock()
		accounted = total
	}
}

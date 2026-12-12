package extra

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"mime"
	"net/http"
	"time"
)

// readPublicEvents is for the fixed, credential-free HTTPS event sources
// below. Only data fields and comments reach the consumer, never a server-
// supplied retry interval, last-event ID, error body or redirect target.
// The consumer receives nil for a heartbeat and must not retain frame bytes.
func readPublicEvents(ctx context.Context, address string, idle time.Duration, offline error, refused func(int) error, consume func(context.Context, []byte) error) error {
	const limit = 512 << 10
	active, stop := context.WithCancelCause(ctx)
	defer stop(nil)
	// Public SSE headers may not be flushed until the first heartbeat.
	// Bound the initial wait and gaps between frames, not the lifetime.
	timer := time.AfterFunc(idle, func() { stop(offline) })
	defer timer.Stop()
	session := *client
	session.Timeout = 0
	req, err := http.NewRequestWithContext(active, http.MethodGet, address, nil)
	if err != nil {
		return protocolError
	}
	req.Header.Set("Accept", "text/event-stream")
	req.Header.Set("Cache-Control", "no-cache")
	resp, err := session.Do(req)
	if err != nil {
		if cause := context.Cause(active); cause != nil {
			return cause
		}
		return offline
	}
	defer resp.Body.Close()
	media, _, _ := mime.ParseMediaType(resp.Header.Get("Content-Type"))
	if resp.StatusCode >= 500 {
		return offline
	}
	if resp.StatusCode != http.StatusOK {
		return refused(resp.StatusCode)
	}
	if media != "text/event-stream" {
		return protocolError
	}
	sc := bufio.NewScanner(resp.Body)
	sc.Buffer(make([]byte, 4096), limit)
	var data []byte
	for sc.Scan() {
		line := sc.Bytes()
		switch {
		case bytes.HasPrefix(line, []byte("data:")):
			if len(data)+len(line) > limit {
				return protocolError
			}
			data = append(data, bytes.TrimSpace(line[5:])...)
			data = append(data, '\n')
			continue
		case len(line) == 0 && len(data) > 0:
		case bytes.HasPrefix(line, []byte(":")):
		default:
			continue
		}
		if cause := context.Cause(active); cause != nil {
			return cause
		}
		timer.Reset(idle)
		if len(line) == 0 {
			if err := consume(active, data); err != nil {
				return err
			}
			data = data[:0]
		} else if err := consume(active, nil); err != nil {
			return err
		}
	}
	if cause := context.Cause(active); cause != nil {
		return cause
	}
	if errors.Is(sc.Err(), bufio.ErrTooLong) {
		return protocolError
	}
	return offline
}

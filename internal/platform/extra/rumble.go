package extra

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/chat"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/rooms"
)

const rumbleEndpoint = "https://rumble.com/-livestream-api/get-data?key="

var (
	rumbleKey     = regexp.MustCompile(`^[a-zA-Z0-9._~+/=-]+$`)
	rumbleAccess  = fmt.Errorf("请核对 Rumble 直播 API 网址、所选账号和直播间：%w", chat.ErrAction)
	rumbleBusy    = fmt.Errorf("Rumble 请求频率过高，请稍后再连接：%w", chat.ErrAction)
	rumbleOffline = errors.New("Rumble 直播 API 暂时无法访问")
	rumbleClock   = rumblePacer{interval: 10 * time.Second}
)

// Live Stream API URLs are bearer credentials, not links to a web page.
// Require a single key and never use a user-supplied origin or path.
func ValidRumbleGrant(raw string) bool {
	if len(raw) > 2048 || !strings.HasPrefix(raw, rumbleEndpoint) {
		return false
	}
	key := strings.TrimPrefix(raw, rumbleEndpoint)
	decoded, err := url.PathUnescape(key)
	return err == nil && rumbleKey.MatchString(decoded) && !strings.ContainsAny(key, "&;#? \t\r\n")
}

// Limit starts across reconnects and profile switches. No credential,
// account ID or URL is needed in the limiter.
type rumblePacer struct {
	mu       sync.Mutex
	next     time.Time
	interval time.Duration
}

func (p *rumblePacer) wait(ctx context.Context) error {
	for {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		p.mu.Lock()
		delay := time.Until(p.next)
		if delay <= 0 {
			p.next = time.Now().Add(p.interval)
			p.mu.Unlock()
			return nil
		}
		p.mu.Unlock()
		timer := time.NewTimer(delay)
		select {
		case <-ctx.Done():
			timer.Stop()
			return ctx.Err()
		case <-timer.C:
		}
	}
}

func Rumble(ctx context.Context, c chat.Config, emit Emit, report Report) error {
	return rumbleRun(ctx, c, emit, report, &rumbleClock)
}

func rumbleRun(ctx context.Context, c chat.Config, emit Emit, report Report, clock *rumblePacer) error {
	if _, err := rooms.Extra("rumble", c.Room); err != nil || c.ClientID != c.Room || c.Secret == nil {
		return rumbleAccess
	}
	raw := c.Secret("credential")
	if !ValidRumbleGrant(raw) {
		return rumbleAccess
	}
	var cursor rumbleCursor
	for {
		if err := clock.wait(ctx); err != nil {
			return err
		}
		doc, err := rumbleFetch(ctx, raw)
		if err != nil {
			return err
		}
		first := cursor.started.IsZero()
		if err := cursor.update(doc, c.Room, emit); err != nil {
			return err
		}
		if first {
			report("CONNECTED", "")
		}
	}
}

func rumbleFetch(ctx context.Context, raw string) (rumbleDocument, error) {
	var d rumbleDocument
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, raw, nil)
	if err != nil {
		return d, rumbleAccess
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Cache-Control", "no-store")
	// The shared client refuses redirects. No wrapped *url.Error, API body,
	// stream key or server-supplied error text can enter status or diagnostics.
	resp, err := client.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return d, ctx.Err()
		}
		return d, rumbleOffline
	}
	defer resp.Body.Close()
	switch {
	case resp.StatusCode == http.StatusTooManyRequests:
		return d, rumbleBusy
	case resp.StatusCode >= 500:
		return d, rumbleOffline
	case resp.StatusCode != http.StatusOK:
		return d, rumbleAccess
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, (2<<20)+1))
	if err != nil || len(b) > 2<<20 || !viewerDocument(b) || json.Unmarshal(b, &d) != nil || d.Now <= 0 || d.Now > 253402300799 || (d.Type != "user" && d.Type != "channel") || len(d.Live) > 100 {
		return rumbleDocument{}, rumbleAccess
	}
	return d, nil
}

package extra

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"time"

	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/chat"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/rooms"
)

const altBase = "https://altstream.online/api/"

var (
	altAccess  = fmt.Errorf("Altstream 仅能接收允许访问且无年龄限制的公开直播，请在原站核对频道：%w", chat.ErrAction)
	altNetwork = errors.New("Altstream 聊天连接中断")
)

type altChannel struct {
	Username                 string
	IsAdult, AllStreamsAdult *bool
	IsPrivate, Private       bool
	Stream                   *struct {
		IsLive, IsAdult    *bool
		IsPrivate, Private bool
		StartedAt          time.Time
	}
}

func altCheck(ctx context.Context, room string) (time.Time, error) {
	var result struct{ Data altChannel }
	err := requestWithDecoder(ctx, altBase+"v1/channels/"+room, nil, func(raw []byte) error {
		if !viewerDocument(raw) {
			return protocolError
		}
		return json.Unmarshal(raw, &result)
	})
	if ctx.Err() != nil {
		return time.Time{}, ctx.Err()
	}
	if err != nil {
		return time.Time{}, err
	}
	c := result.Data
	if c.Username != room || c.IsAdult == nil || *c.IsAdult || c.AllStreamsAdult == nil || *c.AllStreamsAdult || c.Private || c.IsPrivate {
		return time.Time{}, altAccess
	}
	s := c.Stream
	if s == nil || s.IsLive != nil && !*s.IsLive {
		return time.Time{}, chat.ErrEnded
	}
	if s.IsLive == nil || s.StartedAt.IsZero() || s.StartedAt.After(time.Now().Add(2*time.Minute)) || s.IsAdult == nil || *s.IsAdult || s.Private || s.IsPrivate {
		return time.Time{}, altAccess
	}
	return s.StartedAt, nil
}

func (s *altSession) verify(ctx context.Context) error {
	start, err := altCheck(ctx, s.timeline.room)
	if err != nil {
		return err
	}
	// Different live edges can disagree on the same start by tens of
	// seconds. Compare with the original baseline, never a moving one.
	// Never accept a new start after joining, even during that tolerance.
	if start.UnixMilli() > s.timeline.since || start.Sub(s.started).Abs() > time.Minute {
		return chat.ErrEnded
	}
	return nil
}

func altRecent(ctx context.Context, room string) ([]altLine, error) {
	var rows []altLine
	err := requestWithDecoder(ctx, altBase+"chat?channel="+room+"&limit=50", nil, func(raw []byte) error {
		var err error
		rows, err = altBatch(raw)
		return err
	})
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	return rows, err
}

// Context-specific replay filter. IDs are opaque and do not sort in the
// order of publication. Suppress replayed clear/delete events as well.
type altTimeline struct {
	room  string
	since int64
	seen  map[string]bool
	order [1024]string
	next  int
}

func (a *altTimeline) remember(id string) bool {
	if a.seen[id] {
		return false
	}
	delete(a.seen, a.order[a.next])
	a.order[a.next] = id
	a.next = (a.next + 1) % len(a.order)
	a.seen[id] = true
	return true
}

func (a *altTimeline) deliver(rows []altLine, emit Emit) {
	upper := time.Now().Add(2 * time.Minute).UnixMilli()
	for i := range rows {
		v := &rows[i]
		if v.SentAt < a.since || v.SentAt > upper || !v.public(a.room) || !a.remember(v.ID) {
			continue
		}
		if e, ok := v.event(a.room); ok {
			emit(e)
		}
	}
}

type altSession struct {
	started  time.Time
	cursor   string
	timeline altTimeline
}

func altStart(ctx context.Context, room string) (*altSession, error) {
	if _, err := rooms.Extra("altstream", room); err != nil {
		return nil, altAccess
	}
	start, err := altCheck(ctx, room)
	if err != nil {
		return nil, err
	}
	s := &altSession{started: start, cursor: "none", timeline: altTimeline{room: room, since: max(start.UnixMilli(), time.Now().UnixMilli()), seen: make(map[string]bool)}}
	history, err := altRecent(ctx, room)
	if err != nil {
		return nil, err
	}
	for _, v := range history {
		if v.public(room) {
			s.timeline.remember(v.ID)
			s.cursor = v.ID
		}
	}
	return s, nil
}

// AltstreamPoll is an explicit choice for networks where event streams
// are buffered. It is never used as a fallback after an access refusal.
func AltstreamPoll(ctx context.Context, c chat.Config, emit Emit, report Report) error {
	s, err := altStart(ctx, c.Room)
	if err != nil {
		return err
	}
	report("CONNECTED", "")
	return s.poll(ctx, emit, 3*time.Second)
}
func (s *altSession) poll(ctx context.Context, emit Emit, period time.Duration) error {
	ticker := time.NewTicker(period)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
			if err := s.verify(ctx); err != nil {
				return err
			}
			rows, err := altRecent(ctx, s.timeline.room)
			if err != nil {
				return err
			}
			s.timeline.deliver(rows, emit)
		}
	}
}

func Altstream(ctx context.Context, c chat.Config, emit Emit, report Report) error {
	s, err := altStart(ctx, c.Room)
	if err != nil {
		return err
	}
	return s.stream(ctx, emit, report, 30*time.Second, 48*time.Second)
}

func (s *altSession) stream(ctx context.Context, emit Emit, report Report, recheck, idle time.Duration) error {
	address := altBase + "chat/stream?channel=" + s.timeline.room + "&lastId=" + url.QueryEscape(s.cursor)
	refused := func(status int) error {
		if status == 429 {
			return fmt.Errorf("Altstream 请求过于频繁，请稍后再试：%w", chat.ErrAction)
		}
		return altAccess
	}
	ready := false
	next := time.Now().Add(recheck)
	return readPublicEvents(ctx, address, idle, altNetwork, refused, func(active context.Context, data []byte) error {
		if !time.Now().Before(next) {
			if err := s.verify(active); err != nil {
				return err
			}
			next = time.Now().Add(recheck)
		}
		var rows []altLine
		if data != nil {
			items, err := altBatch(data)
			if err != nil {
				return err
			}
			rows = items
		}
		if !ready {
			report("CONNECTED", "")
			ready = true
		}
		s.timeline.deliver(rows, emit)
		return nil
	})
}

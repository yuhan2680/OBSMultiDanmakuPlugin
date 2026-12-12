package extra

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"time"

	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/chat"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/rooms"
)

// This is a permission-gated, anonymous audience feed. It does not use the
// signed desktop chat, any gameplay application credentials or user cookies.
const ksEndpoint = "https://livev.m.chenzhongtech.com/wap/live/feed"

var (
	errKSRoom = fmt.Errorf("无法核对快手公开直播、频道或访问权限：%w", chat.ErrAction)
	errKSFeed = fmt.Errorf("快手评论未获准、已中断或场次改变，请重新核对许可：%w", chat.ErrAction)
)

type ksReader struct {
	http    *http.Client
	recheck time.Duration
	wait    func(context.Context, time.Duration) error
}

func (r ksReader) get(ctx context.Context, address string, limit int64) []byte {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return nil
	}
	res, err := r.http.Do(req)
	if err != nil {
		return nil
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK || res.ContentLength > limit {
		return nil
	}
	body, err := io.ReadAll(io.LimitReader(res.Body, limit+1))
	if err != nil || int64(len(body)) > limit {
		return nil
	}
	return body
}

func ksWait(ctx context.Context, d time.Duration) error {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

func KuaishouWeb(ctx context.Context, c chat.Config, emit Emit, report Report) error {
	return (ksReader{client, 90 * time.Second, ksWait}).run(ctx, c, emit, report)
}

func (r ksReader) run(ctx context.Context, c chat.Config, emit Emit, report Report) error {
	room, err := rooms.Extra("kuaishou", c.Room)
	if err != nil || c.Mode != "web" || !c.DirectReadApproved {
		return errKSRoom
	}
	query := url.Values{}
	var stream string
	var until time.Time
	connected := false
	for {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if !time.Now().Before(until) {
			id, ok := ksPage(r.get(ctx, room.URL, 2<<20), room.Room)
			if ctx.Err() != nil {
				return ctx.Err()
			}
			if !ok || stream != "" && id != stream {
				return errKSRoom
			}
			stream = id
			query.Set("liveStreamId", id)
			until = time.Now().Add(r.recheck)
		}
		raw := r.get(ctx, ksEndpoint+"?"+query.Encode(), 512<<10)
		if ctx.Err() != nil {
			return ctx.Err()
		}
		page, ok := ksFeed(raw, room.Room, stream)
		if !ok {
			return errKSFeed
		}
		if !connected {
			report("CONNECTED", "快手本场只读评论，断开后需重新确认")
			connected = true
		}
		for _, e := range page.events {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			emit(e)
		}
		if page.cursor != "" {
			query.Set("cursor", page.cursor)
		}
		if err := r.wait(ctx, page.delay); err != nil {
			return err
		}
	}
}

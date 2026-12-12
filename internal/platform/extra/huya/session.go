package huya

import (
	"context"
	"net/http"
	"time"

	"github.com/coder/websocket"

	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/chat"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/rooms"
)

type service struct {
	client                     *http.Client
	socket                     string
	beat, recheck, login, idle time.Duration
}

func newService() service {
	return service{
		client: &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }},
		socket: endpoint,
		beat:   time.Minute, recheck: 2 * time.Minute, login: 12 * time.Second, idle: 140 * time.Second,
	}
}

// Run has no fallback, persistent grant, account login or arbitrary endpoint.
func Run(ctx context.Context, c chat.Config, emit func(chat.Event), report func(string, string)) error {
	return newService().run(ctx, c, emit, report)
}

func (s service) run(ctx context.Context, c chat.Config, emit func(chat.Event), report func(string, string)) error {
	if _, err := rooms.Extra("huya", c.Room); err != nil || c.Mode != "web" || !c.DirectReadApproved {
		return errPermission
	}
	b, err := inspect(ctx, s.client, c.Room)
	if err != nil {
		return err
	}
	opening, cancel := context.WithTimeout(ctx, s.login)
	defer cancel()
	ws, _, err := websocket.Dial(opening, s.socket, &websocket.DialOptions{HTTPClient: s.client, HTTPHeader: http.Header{"Origin": {root}}})
	if err != nil {
		return errSession
	}
	defer ws.CloseNow()
	ws.SetReadLimit(maxFrame)
	if ws.Write(opening, websocket.MessageBinary, b.subscribe()) != nil ||
		ws.Write(opening, websocket.MessageBinary, heartbeat()) != nil {
		return errSession
	}
	if !admitted(opening, ws) {
		return errSession
	}
	cancel()
	report("CONNECTED", "虎牙本场只读直连，断开后需重新确认")
	session, stop := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() {
		defer close(done)
		defer stop()
		s.maintain(session, b, ws)
	}()
	defer func() { stop(); <-done }()
	for {
		read, release := context.WithTimeout(session, s.idle)
		kind, data, err := ws.Read(read)
		release()
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if err != nil || session.Err() != nil || kind != websocket.MessageBinary {
			return errSession
		}
		cmd, body := command(data)
		switch cmd {
		case 0, cmdSubscribed, cmdDeregistered, cmdUnverified, cmdUnsubscribed:
			return errSession
		case cmdPush, cmdBatch:
			b.push(cmd, body, emit)
		}
	}
}

func admitted(ctx context.Context, ws *websocket.Conn) bool {
	for range 8 {
		kind, data, err := ws.Read(ctx)
		if err != nil || kind != websocket.MessageBinary {
			return false
		}
		cmd, body := command(data)
		switch cmd {
		case cmdSubscribed:
			code, ok := body.at(0).integer()
			return ok && code == 0
		case cmdHeartbeatAck, cmdPush, cmdBatch:
			// No events before a positive acknowledgement.
			continue
		default:
			return false
		}
	}
	return false
}

func (s service) maintain(ctx context.Context, b broadcast, ws *websocket.Conn) {
	beat := time.NewTicker(s.beat)
	check := time.NewTicker(s.recheck)
	defer beat.Stop()
	defer check.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-beat.C:
			send, cancel := context.WithTimeout(ctx, 5*time.Second)
			err := ws.Write(send, websocket.MessageBinary, heartbeat())
			cancel()
			if err != nil {
				return
			}
		case <-check.C:
			latest, err := inspect(ctx, s.client, b.room)
			if err != nil || latest != b {
				return
			}
		}
	}
}

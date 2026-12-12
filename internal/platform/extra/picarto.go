package extra

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/coder/websocket"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/chat"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/rooms"
)

var (
	picartoAccess       = fmt.Errorf("Picarto 未开放此频道或机器人授权无效，请核对本人的公开频道与令牌：%w", chat.ErrAction)
	picartoDisconnected = errors.New("Picarto 聊天连接中断")
	picartoToken        = regexp.MustCompile(`^[a-zA-Z0-9._~+/=-]+$`)
)

// ValidPicartoToken checks the form before a secret is kept in the session.
func ValidPicartoToken(token string) bool {
	return len(token) <= 2048 && picartoToken.MatchString(token)
}

type picartoChannel struct {
	ID       json.Number     `json:"user_id"`
	Name     string          `json:"name"`
	Online   *bool           `json:"online"`
	Private  *bool           `json:"private"`
	Adult    *bool           `json:"adult"`
	LastLive json.RawMessage `json:"last_live"`
}

func picartoCheck(ctx context.Context, room string) (picartoChannel, error) {
	var c picartoChannel
	err := requestWithDecoder(ctx, "https://api.picarto.tv/api/v1/channel/name/"+url.PathEscape(room), nil, func(b []byte) error {
		if !viewerDocument(b) {
			return protocolError
		}
		return json.Unmarshal(b, &c)
	})
	if err != nil {
		return c, err
	}
	id, err := strconv.ParseUint(c.ID.String(), 10, 64)
	_, nameErr := rooms.Extra("picarto", c.Name)
	if err != nil || id == 0 || nameErr != nil || !strings.EqualFold(room, c.Name) || c.Private == nil || *c.Private || c.Adult == nil || *c.Adult || c.Online == nil {
		return c, picartoAccess
	}
	if !*c.Online {
		return c, chat.ErrEnded
	}
	return c, nil
}

// Picarto's official PMI uses the bot grant in the WSS path. Never expose
// the upgrade URL, redirect, close reason, response body or wrapped errors.
func picartoOpen(ctx context.Context, name, token string) (*websocket.Conn, error) {
	setup, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()
	endpoint := "wss://chat.picarto.tv/bot/username=" + url.QueryEscape(name) + "&password=" + url.QueryEscape(token)
	h := http.Header{}
	h.Set("User-Agent", "PTV-BOT-"+name)
	h.Set("Origin", "https://picarto.tv")
	ws, resp, err := websocket.Dial(setup, endpoint, &websocket.DialOptions{HTTPClient: client, HTTPHeader: h})
	if err != nil {
		if resp != nil && resp.StatusCode >= 300 && resp.StatusCode < 500 {
			return nil, picartoAccess
		}
		return nil, picartoDisconnected
	}
	ws.SetReadLimit(512 << 10)
	kind, raw, err := ws.Read(setup)
	var ack struct {
		Type    string `json:"t"`
		Success bool   `json:"success"`
	}
	if err != nil || kind != websocket.MessageText || !viewerDocument(raw) || json.Unmarshal(raw, &ack) != nil || ack.Type != "authentication" || !ack.Success {
		ws.CloseNow()
		return nil, picartoAccess
	}
	return ws, nil
}

func Picarto(ctx context.Context, c chat.Config, emit Emit, report Report) error {
	if _, err := rooms.Extra("picarto", c.Room); err != nil || c.ClientID != c.Room || c.Secret == nil {
		return picartoAccess
	}
	token := c.Secret("credential")
	if !ValidPicartoToken(token) {
		return picartoAccess
	}
	channel, err := picartoCheck(ctx, c.Room)
	if err != nil {
		return err
	}
	ws, err := picartoOpen(ctx, channel.Name, token)
	if err != nil {
		return err
	}
	defer ws.CloseNow()
	report("CONNECTED", "")
	return picartoRead(ctx, ws, c.Room, channel, 0, emit, 30*time.Second)
}

func picartoRead(ctx context.Context, ws *websocket.Conn, room string, channel picartoChannel, guestSince int64, emit Emit, interval time.Duration) error {
	id := channel.ID.String()
	started := stringOrUint(channel.LastLive)
	live, stop := context.WithCancelCause(ctx)
	done := make(chan struct{})
	defer func() {
		stop(nil)
		<-done
	}()
	go func() {
		defer close(done)
		timer := time.NewTicker(interval)
		defer timer.Stop()
		for {
			select {
			case <-live.Done():
				return
			case <-timer.C:
				ping, end := context.WithTimeout(live, 8*time.Second)
				err := ws.Ping(ping)
				end()
				if err != nil {
					stop(picartoDisconnected)
					return
				}
				c, err := picartoCheck(live, room)
				if err != nil {
					stop(err)
					return
				}
				if c.ID.String() != id || guestSince != 0 && started != stringOrUint(c.LastLive) {
					stop(picartoAccess)
					return
				}
			}
		}
	}()
	for {
		kind, b, err := ws.Read(live)
		if cause := context.Cause(live); cause != nil {
			return cause
		}
		if err != nil {
			return picartoDisconnected
		}
		if kind != websocket.MessageText {
			return protocolError
		}
		if err := decodePicartoFrame(room, id, b, guestSince, emit); err != nil {
			return err
		}
	}
}

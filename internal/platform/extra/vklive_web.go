package extra

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"mime"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/coder/websocket"
	"golang.org/x/net/html"

	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/chat"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/rooms"
)

const vkPublicAPI = "https://api.live.vkvideo.ru/v1/"
const vkGuestSocket = "wss://pubsub.live.vkvideo.ru/connection/websocket?cf_protocol_version=v2"

var errVKGuest = fmt.Errorf("VK Video Live 访客连接已结束，请核对公开频道与本场许可：%w", chat.ErrAction)

type vkDiscovery struct {
	Websocket struct{ Token string }
	Hosts     struct{ Websocket string }
}

// Use the public bootstrap data from a fresh, anonymous visit. Only read
// the inert app-config JSON. Never follow, load or run page scripts or
// subresources, and never let page data choose where to send a token.
func vkGuestToken(ctx context.Context, h *http.Client) (string, error) {
	req, err := http.NewRequestWithContext(ctx, "GET", "https://live.vkvideo.ru/", nil)
	if err != nil {
		return "", errVKGuest
	}
	req.Header.Set("Accept", "text/html")
	r, err := h.Do(req)
	if err != nil {
		return "", errVKGuest
	}
	defer r.Body.Close()
	mt, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if r.StatusCode != http.StatusOK || mt != "text/html" {
		return "", errVKGuest
	}
	const limit = 2 << 20
	raw, err := io.ReadAll(io.LimitReader(r.Body, limit+1))
	if err != nil || len(raw) > limit {
		return "", errVKGuest
	}
	z := html.NewTokenizer(bytes.NewReader(raw))
	var token string
	for {
		switch z.Next() {
		case html.ErrorToken:
			if z.Err() == io.EOF && token != "" {
				return token, nil
			}
			return "", errVKGuest
		case html.StartTagToken:
			tag := z.Token()
			if tag.Data != "script" {
				continue
			}
			match, external := false, false
			for _, a := range tag.Attr {
				match = match || a.Key == "id" && a.Val == "app-config"
				external = external || a.Key == "src"
			}
			if !match {
				continue
			}
			if external || token != "" || z.Next() != html.TextToken {
				return "", errVKGuest
			}
			var cfg vkDiscovery
			if json.Unmarshal(z.Text(), &cfg) != nil || cfg.Hosts.Websocket != vkGuestSocket || z.Next() != html.EndTagToken || z.Token().Data != "script" {
				return "", errVKGuest
			}
			token = cfg.Websocket.Token
			if token == "" || len(token) > 8192 || strings.IndexFunc(token, func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) }) >= 0 {
				return "", errVKGuest
			}
		}
	}
}

func VKWeb(ctx context.Context, c chat.Config, emit Emit, report Report) error {
	if _, err := rooms.Extra("vklive", c.Room); err != nil || c.Mode != "web" || !c.DirectReadApproved || c.Secret != nil || c.OptionalSecret != nil || c.ClientID != "" || c.Creator != nil {
		return errVKGuest
	}
	var info struct {
		Data struct {
			Owner struct {
				ID   int64
				Nick string
			}
			Channel              struct{ URL string }
			IsPrivate, IsLimited bool
			Private              bool `json:"is_private"`
			Limited              bool `json:"is_limited"`
		}
	}
	if err := request(ctx, vkPublicAPI+"blog/"+c.Room+"/public_video_stream/chat/user/", nil, &info); err != nil {
		return errVKGuest
	}
	d := info.Data
	if d.Owner.ID <= 0 || d.Private || d.Limited || d.IsPrivate || d.IsLimited || d.Channel.URL != "" && !strings.EqualFold(d.Channel.URL, c.Room) || d.Channel.URL == "" && !strings.EqualFold(d.Owner.Nick, c.Room) {
		return errVKGuest
	}
	token, err := vkGuestToken(ctx, client)
	if err != nil {
		return errVKGuest
	}
	ws, err := dial(ctx, vkGuestSocket, "https://live.vkvideo.ru")
	if err != nil {
		return errVKGuest
	}
	defer ws.CloseNow()
	return vkPublicChat(ctx, ws, c.Room, d.Owner.ID, token, emit, report)
}

type vkWebMessage struct {
	ID, CreatedAt                                      int64
	IsPrivate, Private, IsLimited, IsHidden, IsDeleted bool
	PrivateFlag                                        bool `json:"is_private"`
	LimitedFlag                                        bool `json:"is_limited"`
	HiddenFlag                                         bool `json:"is_hidden"`
	DeletedFlag                                        bool `json:"is_deleted"`
	Author                                             struct {
		ID                                  int64
		DisplayName                         string
		IsChatModerator, IsChannelModerator bool
		Badges                              []struct{ Name string }
	}
	Data []struct{ Type, Content, Name, DisplayName string }
}

func (m vkWebMessage) event(room string, owner int64) (chat.Event, bool) {
	if m.PrivateFlag || m.LimitedFlag || m.HiddenFlag || m.DeletedFlag || m.IsPrivate || m.Private || m.IsLimited || m.IsHidden || m.IsDeleted || len(m.Data) > 128 {
		return chat.Event{}, false
	}
	public := false
	a := m.Author
	r := vkMessage{ID: m.ID, Created: m.CreatedAt, Private: &public,
		Author: vkAuthor{ID: a.ID, Nick: a.DisplayName, IsOwner: a.ID == owner, IsModerator: a.IsChatModerator || a.IsChannelModerator, Badges: a.Badges}}
	for _, b := range m.Data {
		var p vkPart
		switch b.Type {
		case "text":
			var parts []json.RawMessage
			var raw string
			if json.Unmarshal([]byte(b.Content), &parts) != nil || len(parts) == 0 || json.Unmarshal(parts[0], &raw) != nil {
				continue
			}
			p.Text = &struct{ Content string }{raw}
		case "mention":
			p.Mention = &struct{ Nick string }{b.DisplayName}
		case "smile":
			p.Smile = &struct{ Name string }{b.Name}
		case "link":
			p.Link = &struct{ Content string }{}
		default:
			continue
		}
		r.Parts = append(r.Parts, p)
	}
	return r.event(room)
}

// Centrifugo v2 can deliver multiple newline-separated JSON frames. A
// successful connection alone does not constitute a channel subscription.
func vkPublicChat(ctx context.Context, ws *websocket.Conn, room string, owner int64, token string, emit Emit, report Report) error {
	ws.SetReadLimit(1 << 20)
	channel := "channel-chat:" + strconv.FormatInt(owner, 10)
	send := func(v any) error {
		raw, err := json.Marshal(v)
		if err != nil {
			return errVKGuest
		}
		return write(ctx, ws, websocket.MessageText, raw)
	}
	if err := send(map[string]any{"id": 1, "connect": map[string]string{"token": token, "name": "js"}}); err != nil {
		return errVKGuest
	}
	stage := 1
	timeout := 45 * time.Second
	by := time.Now().Add(15 * time.Second)
	for {
		wait := timeout
		if stage < 3 {
			wait = time.Until(by)
		}
		raw, err := read(ctx, ws, wait)
		if err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			return errVKGuest
		}
		for frame := range bytes.SplitSeq(raw, []byte{'\n'}) {
			frame = bytes.TrimSpace(frame)
			if len(frame) == 0 {
				continue
			}
			if bytes.Equal(frame, []byte("{}")) {
				if send(struct{}{}) != nil {
					return errVKGuest
				}
				continue
			}
			var env struct {
				ID      int
				Error   json.RawMessage
				Connect *struct {
					Client string
					Ping   int
				}
				Subscribe *struct{}
				Push      *struct {
					Channel                 string
					Disconnect, Unsubscribe json.RawMessage
					Pub                     struct {
						Data struct {
							Type string
							Data json.RawMessage
						}
					}
				}
			}
			if json.Unmarshal(frame, &env) != nil || len(env.Error) > 0 {
				return errVKGuest
			}
			switch {
			case stage == 1 && env.ID == 1 && env.Connect != nil && env.Connect.Client != "":
				if n := env.Connect.Ping; n > 0 && n <= 120 {
					timeout = time.Duration(n+15) * time.Second
				}
				if send(map[string]any{"id": 2, "subscribe": map[string]string{"channel": channel}}) != nil {
					return errVKGuest
				}
				stage = 2
			case stage == 2 && env.ID == 2 && env.Subscribe != nil:
				stage = 3
				report("CONNECTED", "")
			case env.Push != nil:
				p := env.Push
				if p.Disconnect != nil || p.Channel == channel && p.Unsubscribe != nil {
					return errVKGuest
				}
				if stage != 3 || env.ID != 0 || p.Channel != channel || p.Pub.Data.Type != "message" {
					continue
				}
				var m vkWebMessage
				if json.Unmarshal(p.Pub.Data.Data, &m) != nil {
					continue
				}
				if e, ok := m.event(room, owner); ok {
					emit(e)
				}
			case env.ID != 0:
				return errVKGuest
			}
		}
	}
}

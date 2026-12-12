package extra

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/chat"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/rooms"
)

var (
	rumbleWebAccess = fmt.Errorf("请核对 Rumble 公开聊天室和本场书面许可：%w", chat.ErrAction)
	rumbleWebClosed = fmt.Errorf("Rumble 聊天已断开，请在确认许可后重连：%w", chat.ErrAction)
)

// RumbleWeb is an anonymous, one-connection reader. It cannot use the
// owner's Live Stream API grant. Reconnecting requires renewed confirmation.
func RumbleWeb(ctx context.Context, c chat.Config, emit Emit, report Report) error {
	if _, err := rooms.Extra("rumble", c.Room); err != nil || !c.DirectReadApproved || c.Mode != "web" || c.Secret != nil || c.OptionalSecret != nil || c.ClientID != "" {
		return rumbleWebAccess
	}
	endpoint := "https://web7.rumble.com/chat/api/chat/" + c.Room + "/stream"
	refused := func(code int) error {
		switch code {
		case http.StatusNoContent:
			return chat.ErrEnded
		case http.StatusTooManyRequests:
			return rumbleBusy
		default:
			return rumbleWebAccess
		}
	}
	active, stop := context.WithCancelCause(ctx)
	defer stop(nil)
	opening := time.AfterFunc(30*time.Second, func() { stop(rumbleWebClosed) })
	defer opening.Stop()
	w := rumbleViewer{room: c.Room}
	return readPublicEvents(active, endpoint, 90*time.Second, rumbleWebClosed, refused, func(_ context.Context, raw []byte) error {
		if raw == nil {
			return nil
		}
		before := w.ready
		if err := w.frame(raw, emit); err != nil {
			return err
		}
		if !before && w.ready {
			opening.Stop()
			if cause := context.Cause(active); cause != nil {
				return cause
			}
			report("CONNECTED", "")
		}
		return nil
	})
}

type rumbleViewer struct {
	room  string
	ready bool
}

type rumbleSpeaker struct {
	ID     json.RawMessage `json:"id"`
	Name   string          `json:"username"`
	Title  string          `json:"title"`
	Badges []string        `json:"badges"`
}

type rumblePost struct {
	rumblePrivacy
	ID      json.RawMessage `json:"id"`
	Time    string          `json:"time"`
	User    json.RawMessage `json:"user_id"`
	Channel json.RawMessage `json:"channel_id"`
	Text    string          `json:"text"`
	Rant    *struct {
		Cents json.Number `json:"price_cents"`
	} `json:"rant"`
	Gift *struct {
		Total json.Number `json:"total_gifts"`
	} `json:"gift_purchase_notification"`
	Raid json.RawMessage `json:"raid_notification"`
}

func rumbleNumeric(raw json.RawMessage) string {
	s := stringOrUint(raw)
	n, err := strconv.ParseUint(s, 10, 64)
	if err != nil || n == 0 || s != strconv.FormatUint(n, 10) {
		return ""
	}
	return s
}

func (v *rumbleViewer) id(raw json.RawMessage) string {
	id := rumbleNumeric(raw)
	if id == "" {
		return ""
	}
	mac := hmac.New(sha256.New, []byte(rumbleSalt))
	mac.Write([]byte("web\x00" + v.room + "\x00" + id))
	return hex.EncodeToString(mac.Sum(nil)[:16])
}

func rumbleSpeakers(rows []rumbleSpeaker) (map[string]rumbleSpeaker, error) {
	out := make(map[string]rumbleSpeaker, len(rows))
	for _, s := range rows {
		id := rumbleNumeric(s.ID)
		if _, dup := out[id]; dup || id == "" || len(s.Badges) > 32 {
			return nil, protocolError
		}
		out[id] = s
	}
	return out, nil
}

func (v *rumbleViewer) frame(raw []byte, emit Emit) error {
	var frame struct {
		Type string `json:"type"`
		Data struct {
			rumblePrivacy
			Room     json.RawMessage   `json:"video_id"`
			Config   *rumblePrivacy    `json:"config"`
			Messages []rumblePost      `json:"messages"`
			Users    []rumbleSpeaker   `json:"users"`
			Channels []rumbleSpeaker   `json:"channels"`
			Remove   []json.RawMessage `json:"message_ids"`
		} `json:"data"`
	}
	if !viewerDocument(raw) || json.Unmarshal(raw, &frame) != nil || frame.Type == "" {
		return protocolError
	}
	d := frame.Data
	if len(d.Room) > 0 && rumbleNumeric(d.Room) != v.room || !d.allows() || d.Config != nil && !d.Config.allows() {
		return rumbleWebAccess
	}
	if !v.ready {
		if frame.Type != "init" || d.Config == nil {
			return protocolError
		}
		// Recent messages in init are historical, including on reconnect.
		v.ready = true
		return nil
	}
	if len(d.Messages) > 1024 || len(d.Remove) > 4096 || len(d.Users) > 2048 || len(d.Channels) > 2048 {
		return protocolError
	}
	switch frame.Type {
	case "init":
		return protocolError
	case "delete_messages", "delete_non_rant_messages":
		for _, i := range d.Remove {
			if id := v.id(i); id != "" {
				emit(chat.Event{RoomID: v.room, Clear: chat.ClearItem, RelatedID: id})
			}
		}
	case "messages":
		users, err := rumbleSpeakers(d.Users)
		if err != nil {
			return err
		}
		channels, err := rumbleSpeakers(d.Channels)
		if err != nil {
			return err
		}
		for _, p := range d.Messages {
			if e, ok := v.event(p, users, channels); ok {
				emit(e)
			}
		}
	}
	return nil
}

func (v *rumbleViewer) event(p rumblePost, users, channels map[string]rumbleSpeaker) (chat.Event, bool) {
	id := v.id(p.ID)
	at, err := time.Parse(time.RFC3339, p.Time)
	if err != nil {
		at, err = time.Parse("2006-01-02T15:04:05-0700", p.Time)
	}
	if id == "" || err != nil || at.Unix() <= 0 || !p.allows() || len(p.Text) > 16384 {
		return chat.Event{}, false
	}
	speaker := users[rumbleNumeric(p.User)]
	if len(p.Channel) > 0 && string(p.Channel) != "null" {
		// A post under a channel must never reveal the account behind it.
		speaker = channels[rumbleNumeric(p.Channel)]
	}
	name := firstNonempty(speaker.Name, speaker.Title)
	if name == "" || len(name) > 256 {
		return chat.Event{}, false
	}
	e := chat.Event{RoomID: v.room, EventID: id, PublishedAt: at.UTC(), Kind: "text", Text: strings.TrimSpace(p.Text), AuthorName: name, Badges: strings.Join(speaker.Badges, " ")}
	switch {
	case p.Rant != nil:
		e.Amount = rumbleMoney(p.Rant.Cents)
		if e.Amount == nil {
			return chat.Event{}, false
		}
		e.Kind, e.Text = "super_chat", firstNonempty(e.Text, "Rant")
	case p.Gift != nil:
		n, err := p.Gift.Total.Int64()
		if err != nil || n <= 0 {
			return chat.Event{}, false
		}
		e.Kind, e.Text, e.SourceUnits = "subscription", firstNonempty(e.Text, "赠送订阅"), fmt.Sprintf("× %d", n)
	case len(p.Raid) > 0 && p.Raid[0] == '{':
		e.Kind, e.Text = "raid", firstNonempty(e.Text, "组团来访")
	}
	return e, e.Text != ""
}

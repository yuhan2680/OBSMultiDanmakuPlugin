package extra

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/chat"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/rooms"
)

const srAPI = "https://www.showroom-live.com/api/"

var errShowroomAccess = fmt.Errorf("SHOWROOM 仅支持无需付费或年龄验证的公开直播，请在原站核对访问条件：%w", chat.ErrAction)

type srComment struct {
	UID     json.Number `json:"user_id"`
	Name    string      `json:"name"`
	Comment string      `json:"comment"`
	Created int64       `json:"created_at"`
	Level   int64       `json:"class_level"`
}

func srLevel(level int64) string {
	if level < 1 || level > 999999 {
		return ""
	}
	return fmt.Sprintf("Lv. %d", level)
}

func (m srComment) event(room string) chat.Event {
	id := fmt.Sprintf("%x", sha256.Sum256([]byte(fmt.Sprintf("%d:%s:%s", m.Created, m.UID, m.Comment))))
	return chat.Event{RoomID: room, EventID: id, Kind: "text", Text: m.Comment, AuthorName: m.Name, Badges: srLevel(m.Level), AuthorID: m.UID.String(), PublishedAt: time.Unix(m.Created, 0).UTC()}
}

func Showroom(ctx context.Context, c chat.Config, emit Emit, report Report) error {
	room, _, err := resolveShowroom(ctx, c.Room)
	if err != nil {
		return err
	}
	var seen map[string]bool
	for {
		comments, err := showroomComments(ctx, room.ID)
		if err != nil {
			return err
		}
		// comment_log is scoped to a room, not to a live broadcast.
		// Validate *after* the fetch to avoid displaying a newer session.
		if err := room.checkAccess(ctx); err != nil {
			return err
		}
		if seen == nil {
			report("CONNECTED", "")
		}
		seen = emitComments(comments, c.Room, room.Started, seen, emit)
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(5 * time.Second):
		}
	}
}

type srStatus struct {
	ID      int64  `json:"room_id"`
	Alias   string `json:"room_url_key"`
	Live    bool   `json:"is_live"`
	LiveID  int64  `json:"live_id"`
	Started int64  `json:"started_at"`
	Host    string `json:"broadcast_host"`
	Key     string `json:"broadcast_key"`
}

func resolveShowroom(ctx context.Context, alias string) (srStatus, string, error) {
	var room srStatus
	if _, err := rooms.Extra("showroom", alias); err != nil {
		return room, "", protocolError
	}
	var expected int64
	if raw, ok := strings.CutPrefix(alias, "id_"); ok {
		if id, err := strconv.ParseInt(raw, 10, 64); err == nil && id > 0 {
			var profile struct {
				ID  int64  `json:"room_id"`
				Key string `json:"room_url_key"`
			}
			if err := request(ctx, srAPI+"room/profile?room_id="+raw, nil, &profile); err != nil {
				return room, "", err
			}
			if _, err := rooms.Extra("showroom", profile.Key); err != nil || profile.ID != id {
				return room, "", protocolError
			}
			expected, alias = id, profile.Key
		}
	}
	query := "room_url_key=" + url.QueryEscape(alias)
	if err := request(ctx, srAPI+"room/status?"+query, nil, &room); err != nil {
		return room, "", err
	}
	if room.ID <= 0 || expected != 0 && room.ID != expected || room.Alias != "" && room.Alias != alias {
		return room, "", protocolError
	}
	if !room.Live {
		return room, "", chat.ErrWaiting
	}
	if room.Alias != alias || room.LiveID <= 0 || room.Started <= 0 || room.Started > 253402300799 {
		return room, "", protocolError
	}
	return room, query, room.checkAccess(ctx)
}

func (room srStatus) checkAccess(ctx context.Context) error {
	var info struct {
		Room    int64 `json:"room_id"`
		Live    int64 `json:"live_id"`
		Premium *int  `json:"premium_room_type"`
		AgeGate *int  `json:"age_verification_status"`
	}
	if err := request(ctx, srAPI+"live/live_info?room_id="+strconv.FormatInt(room.ID, 10), nil, &info); err != nil {
		return err
	}
	if info.Room != room.ID {
		return protocolError
	}
	if info.Live != room.LiveID {
		return chat.ErrEnded
	}
	if info.Premium == nil || info.AgeGate == nil {
		return protocolError
	}
	if *info.Premium != 0 || *info.AgeGate != 0 {
		return errShowroomAccess
	}
	return nil
}

func showroomComments(ctx context.Context, id int64) ([]srComment, error) {
	var page struct {
		Comments *[]srComment `json:"comment_log"`
	}
	if err := request(ctx, srAPI+"live/comment_log?room_id="+strconv.FormatInt(id, 10), nil, &page); err != nil {
		return nil, err
	}
	if page.Comments == nil {
		return nil, protocolError
	}
	return *page.Comments, nil
}

func emitComments(comments []srComment, room string, started int64, seen map[string]bool, emit Emit) map[string]bool {
	current := make(map[string]bool)
	// SHOWROOM returns newest first, with an overlapping window per poll.
	for i := len(comments) - 1; i >= 0; i-- {
		m := comments[i]
		if strings.TrimSpace(m.Comment) == "" || m.Created < started || m.Created > 253402300799 || m.UID == "" {
			continue
		}
		e := m.event(room)
		if !seen[e.EventID] && !current[e.EventID] {
			emit(e)
		}
		current[e.EventID] = true
	}
	return current
}

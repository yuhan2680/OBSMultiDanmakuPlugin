package extra

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"time"

	"github.com/coder/websocket"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/chat"
)

const srHost = "online.showroom-live.com"

var srKey = regexp.MustCompile("^[a-zA-Z0-9_-]{1,64}:[a-zA-Z0-9_-]{1,64}$")

type srGift struct {
	ID     int64  `json:"gift_id"`
	Type   int    `json:"gift_type"`
	Name   string `json:"gift_name"`
	Points int64  `json:"point"`
	Free   bool   `json:"free"`
}
type catalog map[[2]int64]srGift

func ShowroomLive(ctx context.Context, c chat.Config, emit Emit, report Report) error {
	query, err := showroomQuery(ctx, c.Room)
	if err != nil {
		return err
	}
	var room srStatus
	if err = request(ctx, srAPI+"room/status?"+query, nil, &room); err != nil {
		return err
	}
	if room.ID <= 0 {
		return protocolError
	}
	if !room.Live {
		return chat.ErrWaiting
	}
	if room.LiveID <= 0 || room.Host != srHost || !srKey.MatchString(room.Key) {
		return protocolError
	}
	id := strconv.FormatInt(room.ID, 10)
	var info struct {
		Room    int64 `json:"room_id"`
		Live    int64 `json:"live_id"`
		Premium int   `json:"premium_room_type"`
		AgeGate int   `json:"age_verification_status"`
	}
	if err = request(ctx, srAPI+"live/live_info?room_id="+id, nil, &info); err != nil {
		return err
	}
	if info.Room != room.ID || info.Live != room.LiveID || info.Premium != 0 || info.AgeGate != 0 {
		return protocolError
	}
	var listing struct{ Normal []srGift }
	gifts := catalog{}
	// The catalog is optional. Keep ID/count when no public gift name is known.
	if request(ctx, srAPI+"live/gift_list?room_id="+id, nil, &listing) == nil {
		for _, g := range listing.Normal {
			gifts[[2]int64{g.ID, int64(g.Type)}] = g
		}
	}
	// A fixed secure endpoint, never a socket URL provided by a room.
	return showroomSession(ctx, "wss://"+srHost+"/", room, c.Room, query, gifts, emit, report)
}

func showroomSession(ctx context.Context, endpoint string, room srStatus, alias, query string, gifts catalog, emit Emit, report Report) error {
	ws, err := dial(ctx, endpoint, "https://www.showroom-live.com")
	if err != nil {
		return err
	}
	defer ws.CloseNow()
	if err = write(ctx, ws, websocket.MessageText, []byte("SUB\t"+room.Key)); err != nil {
		return err
	}
	ping := func() error { return write(ctx, ws, websocket.MessageText, []byte("PING\tshowroom")) }
	if err = ping(); err != nil {
		return err
	}
	prefix := []byte("MSG\t" + room.Key + "\t")
	// A quiet room needs application heartbeats even if no reads finish.
	// A timed-out coder/websocket Read closes the socket, so keep a single
	// reader and schedule pings independently.
	ctx, cancel := context.WithCancelCause(ctx)
	done := make(chan struct{})
	go func() {
		defer close(done)
		tick := time.NewTicker(25 * time.Second)
		defer tick.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-tick.C:
				if err := ping(); err != nil {
					cancel(err)
					return
				}
			}
		}
	}()
	defer func() { cancel(nil); <-done }()
	connected := false
	lastCheck := time.Now()
	for {
		timeout := 60 * time.Second
		if !connected {
			timeout = 12 * time.Second
		}
		raw, err := read(ctx, ws, timeout)
		if err != nil {
			return err
		}
		if bytes.HasPrefix(raw, []byte("ERR")) {
			return protocolError
		}
		if !connected {
			if !bytes.Equal(raw, []byte("ACK\tshowroom")) && !bytes.HasPrefix(raw, prefix) {
				return protocolError
			}
			connected = true
			report("CONNECTED", "")
			if comments, err := showroomComments(ctx, room.ID); err == nil {
				emitComments(comments, alias, nil, emit)
			}
		}
		if bytes.HasPrefix(raw, prefix) {
			if e, ok := srEvent(raw[len(prefix):], alias, gifts); ok {
				emit(e)
			}
		}
		if time.Since(lastCheck) >= time.Minute {
			var current srStatus
			if err = request(ctx, srAPI+"room/status?"+query, nil, &current); err != nil {
				return err
			}
			if current.ID != room.ID {
				return protocolError
			}
			if !current.Live || current.LiveID != room.LiveID {
				return chat.ErrEnded
			}
			if current.Key != room.Key {
				return errors.New("直播节点已更新")
			}
			lastCheck = time.Now()
		}
	}
}

func srEvent(body []byte, room string, gifts catalog) (chat.Event, bool) {
	var d struct {
		Type     int         `json:"t"`
		UID      json.Number `json:"u"`
		Author   string      `json:"ac"`
		Comment  string      `json:"cm"`
		Gift     int64       `json:"g"`
		GiftType int64       `json:"gt"`
		Count    int64       `json:"n"`
		Created  int64       `json:"created_at"`
	}
	if json.Unmarshal(body, &d) != nil || d.Created <= 0 || d.UID == "" {
		return chat.Event{}, false
	}
	if d.Type == 1 && d.Comment != "" {
		return (srComment{d.UID, d.Author, d.Comment, d.Created}).event(room), true
	}
	if d.Type != 2 || d.Gift < 1 || d.Count < 1 {
		return chat.Event{}, false
	}
	gift := gifts[[2]int64{d.Gift, d.GiftType}]
	name := gift.Name
	if name == "" {
		name = "Gift #" + strconv.FormatInt(d.Gift, 10)
	}
	e := chat.Event{RoomID: room, Kind: "gift", Text: name, AuthorID: d.UID.String(), AuthorName: d.Author, PublishedAt: time.Unix(d.Created, 0).UTC(), SourceUnits: fmt.Sprintf("× %d", d.Count)}
	// Catalog points are a nominal per-item value. Do not convert to money.
	if gift.Points > 0 {
		e.SourceUnits += fmt.Sprintf(" · %d pt / 1", gift.Points)
	}
	if gift.Free {
		e.Badges = "Free"
	}
	return e, true
}

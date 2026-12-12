package extra

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/coder/websocket"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/chat"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/platform/sricon"
)

const srHost = "online.showroom-live.com"

var srKey = regexp.MustCompile("^[a-zA-Z0-9_-]{1,64}:[a-zA-Z0-9_-]{1,64}$")

type srGift struct {
	ID     int64  `json:"gift_id"`
	Type   int    `json:"gift_type"`
	Name   string `json:"gift_name"`
	Image  string `json:"image"`
	Hidden bool   `json:"is_hidden"`
	Points int64  `json:"point"`
	Free   bool   `json:"free"`
}
type catalog map[int64][]srGift

type srListing struct {
	Normal  []srGift
	Enquete []srGift
}

func (l srListing) catalog() catalog {
	items := catalog{}
	for _, g := range l.Normal {
		if g.ID < 1 || g.Type < 1 {
			continue
		}
		g.Name = strings.Join(strings.Fields(g.Name), " ")
		g.Image = sricon.File(g.ID, g.Image)
		items[g.ID] = append(items[g.ID], g)
	}
	// Numbered poll choices also appear in the catalogue. Neither
	// publish a vote nor count it as a gift.
	for _, g := range l.Enquete {
		if g.ID > 0 {
			items[g.ID] = []srGift{{Hidden: true}}
		}
	}
	return items
}

// Unknown or ambiguous items still show their ID and count. A poll
// choice or hidden catalogue entry is excluded entirely.
func (items catalog) lookup(id, kind int64) (srGift, bool) {
	var item srGift
	matches := 0
	for _, g := range items[id] {
		if g.Hidden {
			return srGift{}, false
		}
		if kind == 0 || int64(g.Type) == kind {
			item = g
			matches++
		}
	}
	if matches != 1 {
		return srGift{}, true
	}
	return item, true
}

func ShowroomLive(ctx context.Context, c chat.Config, emit Emit, report Report) error {
	room, query, err := resolveShowroom(ctx, c.Room)
	if err != nil {
		return err
	}
	if room.Host != srHost || !srKey.MatchString(room.Key) {
		return protocolError
	}
	id := strconv.FormatInt(room.ID, 10)
	var listing srListing
	gifts := catalog{}
	// The catalog is optional. Keep ID/count when no public gift name is known.
	if request(ctx, srAPI+"live/gift_list?room_id="+id, nil, &listing) == nil {
		gifts = listing.catalog()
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
		var packet srPacket
		refresh := time.Since(lastCheck) >= time.Minute
		message := bytes.HasPrefix(raw, prefix)
		if message {
			if json.Unmarshal(raw[len(prefix):], &packet) != nil {
				continue
			}
			kind, _ := packet.Type.Int64()
			created, _ := packet.Created.Int64()
			if created >= room.Started && created <= 253402300799 {
				if kind == 101 {
					return chat.ErrEnded
				}
				// Check a fresh start before accepting any more events, even
				// if the one-minute periodic check is not due yet.
				if kind == 104 && created > room.Started {
					refresh = true
				}
			}
		}
		if refresh {
			var current srStatus
			if err = request(ctx, srAPI+"room/status?"+query, nil, &current); err != nil {
				return err
			}
			if current.ID != room.ID {
				return protocolError
			}
			if !current.Live || current.LiveID != room.LiveID || current.Started != room.Started {
				return chat.ErrEnded
			}
			if err := room.checkAccess(ctx); err != nil {
				return err
			}
			if current.Alias != room.Alias {
				return protocolError
			}
			if current.Key != room.Key || current.Host != room.Host {
				return errors.New("直播节点已更新")
			}
			lastCheck = time.Now()
		}
		if !connected {
			if !bytes.Equal(raw, []byte("ACK\tshowroom")) && !message {
				return protocolError
			}
			comments, snapshotErr := showroomComments(ctx, room.ID)
			if err := room.checkAccess(ctx); err != nil {
				return err
			}
			connected = true
			report("CONNECTED", "")
			if snapshotErr == nil {
				emitComments(comments, alias, room.Started, nil, emit)
			}
		}
		if message {
			if e, ok := packet.event(alias, gifts); ok && e.PublishedAt.Unix() >= room.Started {
				emit(e)
			}
		}
	}
}

type srPacket struct {
	Type     json.Number `json:"t"`
	UID      json.Number `json:"u"`
	Author   string      `json:"ac"`
	Comment  string      `json:"cm"`
	Gift     json.Number `json:"g"`
	GiftType json.Number `json:"gt"`
	Count    json.Number `json:"n"`
	Created  json.Number `json:"created_at"`
	Level    json.Number `json:"cl"`
}

func (d srPacket) event(room string, gifts catalog) (chat.Event, bool) {
	created, _ := d.Created.Int64()
	kind, _ := d.Type.Int64()
	level, _ := d.Level.Int64()
	if created <= 0 || created > 253402300799 || d.UID == "" {
		return chat.Event{}, false
	}
	if kind == 1 && d.Comment != "" {
		return (srComment{UID: d.UID, Name: d.Author, Comment: d.Comment, Created: created, Level: level}).event(room), true
	}
	id, idErr := d.Gift.Int64()
	giftType, typeErr := d.GiftType.Int64()
	count, countErr := d.Count.Int64()
	if kind != 2 || idErr != nil || id < 1 || countErr != nil || count < 1 || giftType < 0 || (typeErr != nil && d.GiftType != "") {
		return chat.Event{}, false
	}
	gift, public := gifts.lookup(id, giftType)
	if !public {
		return chat.Event{}, false
	}
	name := gift.Name
	if name == "" {
		name = "Gift #" + strconv.FormatInt(id, 10)
	}
	e := chat.Event{Platform: "showroom", RoomID: room, Kind: "gift", Text: name, AuthorID: d.UID.String(), AuthorName: d.Author, Badges: srLevel(level), PublishedAt: time.Unix(created, 0).UTC(), SourceUnits: fmt.Sprintf("× %d", count)}
	if gift.ID == id && sricon.Valid(gift.Image) && sricon.ValidLabel(gift.Name) {
		e.AddIcon(name, gift.Image)
	}
	// Catalog points are a nominal per-item value. Do not convert to money.
	if gift.Points > 0 {
		e.SourceUnits += fmt.Sprintf(" · %d pt / 1", gift.Points)
	}
	if gift.Free {
		if e.Badges != "" {
			e.Badges += " · "
		}
		e.Badges += "Free"
	}
	return e, true
}

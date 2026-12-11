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
)

const srAPI = "https://www.showroom-live.com/api/"

type srComment struct {
	UID     json.Number `json:"user_id"`
	Name    string      `json:"name"`
	Comment string      `json:"comment"`
	Created int64       `json:"created_at"`
}

func (m srComment) event(room string) chat.Event {
	id := fmt.Sprintf("%x", sha256.Sum256([]byte(fmt.Sprintf("%d:%s:%s", m.Created, m.UID, m.Comment))))
	return chat.Event{RoomID: room, EventID: id, Kind: "text", Text: m.Comment, AuthorName: m.Name, AuthorID: m.UID.String(), PublishedAt: time.Unix(m.Created, 0).UTC()}
}

func Showroom(ctx context.Context, c chat.Config, emit Emit, report Report) error {
	query := "room_url_key=" + url.QueryEscape(c.Room)
	if raw, ok := strings.CutPrefix(c.Room, "id_"); ok {
		if _, err := strconv.ParseUint(raw, 10, 63); err == nil {
			var profile struct {
				Key string `json:"room_url_key"`
			}
			if err := request(ctx, srAPI+"room/profile?room_id="+raw, nil, &profile); err != nil {
				return err
			}
			if profile.Key == "" {
				return protocolError
			}
			query = "room_url_key=" + url.QueryEscape(profile.Key)
		}
	}
	type status struct {
		ID   int64 `json:"room_id"`
		Live bool  `json:"is_live"`
	}
	var room status
	var seen = map[string]bool{}
	for poll := 0; ; poll++ {
		if poll%8 == 0 {
			room = status{}
			if err := request(ctx, srAPI+"room/status?"+query, nil, &room); err != nil {
				return err
			}
			if room.ID <= 0 {
				return protocolError
			}
			if !room.Live {
				if poll == 0 {
					return chat.ErrWaiting
				}
				return chat.ErrEnded
			}
		}
		var page struct {
			Comments *[]srComment `json:"comment_log"`
		}
		if err := request(ctx, srAPI+"live/comment_log?room_id="+strconv.FormatInt(room.ID, 10), nil, &page); err != nil {
			return err
		}
		if page.Comments == nil {
			return protocolError
		}
		if poll == 0 {
			report("CONNECTED", "")
		}
		current := make(map[string]bool)
		// SHOWROOM returns newest first, with an overlapping window per poll.
		for i := len(*page.Comments) - 1; i >= 0; i-- {
			m := (*page.Comments)[i]
			if m.Comment == "" || m.Created <= 0 {
				continue
			}
			e := m.event(c.Room)
			if !seen[e.EventID] && !current[e.EventID] {
				emit(e)
			}
			current[e.EventID] = true
		}
		seen = current
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(5 * time.Second):
		}
	}
}

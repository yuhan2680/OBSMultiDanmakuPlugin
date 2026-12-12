package extra

import (
	"context"
	"encoding/json"
	"slices"
	"strings"

	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/chat"
)

type tcGift struct {
	ID      json.Number
	Item    string `json:"item_id"`
	Title   string `json:"item_name"`
	Message string
	MP      json.Number `json:"item_mp"`
	Screen  string      `json:"user_screen_id"`
	Display string      `json:"user_screen_name"`
	Name    string      `json:"user_name"`
}

func (t *tcReader) gifts(ctx context.Context, emit Emit) error {
	if t.grant == nil || t.movie == "" || t.grant.owner == "" {
		return protocolError
	}
	var reply struct {
		Slice json.Number `json:"slice_id"`
		Gifts *[]tcGift
	}
	path := "/gifts"
	if t.giftCursor != "" {
		path += "?slice_id=" + t.giftCursor
	}
	if err := t.get(ctx, path, &reply); err != nil {
		return err
	}
	cursor := reply.Slice.String()
	if reply.Gifts == nil || len(*reply.Gifts) > 1024 || !(cursor == "-1" || cursor == "0" || tcID.MatchString(cursor)) {
		return protocolError
	}
	// slice_id is a continuation supplied by the service, not necessarily
	// the most recent gift's ID. Overlapping results must not duplicate gifts.
	if t.giftCursor == "" || t.giftCursor == "-1" || cursor != "-1" && tcNewer(cursor, t.giftCursor) {
		t.giftCursor = cursor
	}
	items := *reply.Gifts
	slices.SortStableFunc(items, func(a, b tcGift) int {
		if tcNewer(a.ID.String(), b.ID.String()) {
			return 1
		}
		if a.ID == b.ID {
			return 0
		}
		return -1
	})
	seen := make(map[string]struct{}, len(items))
	for _, it := range items {
		id := it.ID.String()
		if !tcID.MatchString(id) {
			continue
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		if _, ok := t.recentGifts[id]; ok {
			continue
		}
		title := strings.TrimSpace(it.Title)
		if title == "" {
			title = strings.TrimSpace(it.Item)
		}
		text := strings.TrimSpace(it.Message)
		if title != "" && text != "" {
			text = title + " · " + text
		} else if text == "" {
			text = title
		}
		if text == "" {
			continue
		}
		name := it.Name
		if name == "" {
			name = it.Display
		}
		if name == "" {
			name = it.Screen
		}
		e := chat.Event{Kind: "gift", RoomID: t.room, EventID: t.movie + "/gift/" + id, AuthorID: it.Screen, AuthorName: name, Text: text}
		if points := it.MP.String(); points == "0" || tcID.MatchString(points) {
			e.SourceUnits = points + " MP"
		}
		emit(e)
	}
	if len(seen) > 0 {
		t.recentGifts = seen
	}
	return nil
}

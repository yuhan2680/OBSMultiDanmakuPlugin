package emotes

import (
	"context"
	"errors"
	"regexp"

	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/chat"
)

const BiliIconLimit = 24
const biliIconOrigin = "https://i0.hdslb.com/bfs/live/"

var (
	biliIconFile = regexp.MustCompile(`^[a-f0-9]{40}\.(?:png|webp|gif)$`)
	biliIconRoom = regexp.MustCompile(`^[1-9][0-9]{0,18}$`)
	ErrBiliIcons = errors.New("请先接收当前哔哩哔哩房间的表情弹幕")
)

// The desktop selects icons from previously received messages. Neither
// raw URLs nor user-supplied file names are accepted by the HTTP handler.
func (c *Cache) SyncBilibili(ctx context.Context, room string, icons []chat.NativeIcon) (Result, error) {
	if !biliIconRoom.MatchString(room) {
		return Result{}, ErrBiliIcons
	}
	items := make([]Item, 0, min(len(icons), BiliIconLimit))
	for _, v := range icons[:min(BiliIconLimit, len(icons))] {
		if !idPattern.MatchString(v.ID) || !validName(v.Code) || !biliIconFile.MatchString(v.File) {
			continue
		}
		items = append(items, Item{ID: v.ID, Name: v.Code, RoomID: room, stickerPath: v.File})
	}
	if len(items) == 0 {
		return Result{}, ErrBiliIcons
	}
	return c.syncPack(ctx, "bilibili", "bilibili", true, func(context.Context) ([]Item, error) { return items, nil })
}

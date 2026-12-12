package extra

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/coder/websocket"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/chat"
)

// TikFinity is a third-party desktop app. The operator confirms the selected
// channel before each connection. Chat authors' uniqueId values are *not* the
// broadcaster. Never infer a room from them or send credentials to this socket.
// https://tikfinity.zerody.one/tiktok/dapi
func TikFinity(ctx context.Context, c chat.Config, emit Emit, report Report) error {
	return tikFinitySession(ctx, "ws://127.0.0.1:21213/", c.Room, emit, report)
}
func tikFinitySession(ctx context.Context, endpoint, channel string, emit Emit, report Report) error {
	dialer := &net.Dialer{Timeout: 3 * time.Second}
	local := &http.Client{Transport: &http.Transport{DialContext: dialer.DialContext}, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	opening, cancel := context.WithTimeout(ctx, 4*time.Second)
	ws, res, err := websocket.Dial(opening, endpoint, &websocket.DialOptions{HTTPClient: local})
	cancel()
	if err != nil {
		if res != nil && res.Body != nil {
			res.Body.Close()
		}
		return fmt.Errorf("请启动本机 TikFinity、核对频道并重新连接：%w", chat.ErrAction)
	}
	defer ws.CloseNow()
	ws.SetReadLimit(256 << 10)
	report("CONNECTING", "已连接本机 TikFinity，等待互动")
	stream := tikStream{channel: channel}
	active := false
	for {
		typ, raw, err := ws.Read(ctx)
		if err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			return fmt.Errorf("TikFinity 已断开，请重新核对频道：%w", chat.ErrAction)
		}
		if typ != websocket.MessageText {
			continue
		}
		event, err := stream.parse(raw)
		if err != nil {
			return err
		}
		if event.Kind == "" {
			continue
		}
		if !active {
			report("CONNECTED", "来自本机 TikFinity，频道已手动确认")
			active = true
		}
		emit(event)
	}
}

type tikStream struct{ channel, roomID string }
type tikUser struct {
	Nickname, UniqueID, DisplayID string
	IsModerator, IsSubscriber     bool
}
type tikPayload struct {
	tikUser
	User, Owner                                                              tikUser
	Common                                                                   struct{ MsgID, RoomID, CreateTime json.RawMessage }
	RoomID, MsgID, CreateTime                                                json.RawMessage
	Comment, GiftName                                                        string
	Gift, GiftType, DiamondCount, GroupID, RepeatCount, RepeatEnd, LikeCount json.RawMessage
	Emotes                                                                   []struct{ EmoteID json.RawMessage }
}

func tikString(raw json.RawMessage) string {
	if len(raw) == 0 || len(raw) > 258 {
		return ""
	}
	if raw[0] == '"' {
		var s string
		if json.Unmarshal(raw, &s) == nil {
			return s
		}
		return ""
	}
	return string(raw)
}
func tikPositive(raw json.RawMessage) string {
	s := tikString(raw)
	if len(s) == 0 || len(s) > 32 || s[0] == '0' || strings.Trim(s, "0123456789") != "" {
		return ""
	}
	return s
}
func tikDate(raw json.RawMessage) time.Time {
	x, err := strconv.ParseInt(tikPositive(raw), 10, 64)
	if err != nil || x < 1_000_000_000 || x > 253402300799999 {
		return time.Time{}
	}
	if x < 10_000_000_000 {
		return time.Unix(x, 0).UTC()
	}
	return time.UnixMilli(x).UTC()
}
func tikFirst(values ...string) string {
	for _, v := range values {
		if s := strings.TrimSpace(v); s != "" {
			return s
		}
	}
	return ""
}

var errTikRoom = fmt.Errorf("TikFinity 的频道或场次已更改，请核对后重新连接：%w", chat.ErrAction)

func (s *tikStream) parse(raw []byte) (chat.Event, error) {
	var empty chat.Event
	var wire struct {
		Event string
		Data  json.RawMessage
	}
	if !utf8.Valid(raw) || json.Unmarshal(raw, &wire) != nil {
		return empty, nil
	}
	switch wire.Event {
	case "streamEnd", "disconnected":
		return empty, chat.ErrEnded
	case "chat", "gift", "subscribe", "like", "follow", "share", "roomInfo", "connected", "emote":
	default:
		return empty, nil
	}
	var v tikPayload
	if json.Unmarshal(wire.Data, &v) != nil || len(wire.Data) == 0 || wire.Data[0] != '{' {
		return empty, nil
	}
	if owner := tikFirst(v.Owner.UniqueID, v.Owner.DisplayID); owner != "" && !strings.EqualFold(strings.TrimPrefix(owner, "@"), s.channel) {
		return empty, errTikRoom
	}
	for _, id := range []string{tikPositive(v.RoomID), tikPositive(v.Common.RoomID)} {
		if id == "" {
			continue
		}
		if s.roomID != "" && id != s.roomID {
			return empty, errTikRoom
		}
		s.roomID = id
	}
	if wire.Event == "connected" || wire.Event == "roomInfo" {
		return empty, nil
	}
	e := chat.Event{Platform: "tiktok", RoomID: s.channel, AuthorName: tikFirst(v.Nickname, v.User.Nickname, v.UniqueID, v.User.UniqueID, v.User.DisplayID), PublishedAt: tikDate(v.CreateTime)}
	if e.PublishedAt.IsZero() {
		e.PublishedAt = tikDate(v.Common.CreateTime)
	}
	if id := tikFirst(tikPositive(v.MsgID), tikPositive(v.Common.MsgID)); id != "" {
		e.EventID = "tf/" + wire.Event + "/" + id
	}
	var badges []string
	if v.IsModerator || v.User.IsModerator {
		badges = append(badges, "Moderator")
	}
	if v.IsSubscriber || v.User.IsSubscriber {
		badges = append(badges, "Subscriber")
	}
	e.Badges = strings.Join(badges, " · ")
	switch wire.Event {
	case "chat", "emote":
		e.Kind, e.Text = "text", strings.TrimSpace(v.Comment)
		var icons []string
		for _, emote := range v.Emotes {
			if id := tikString(emote.EmoteID); id != "" && len(id) <= 80 && strings.Trim(id, "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789-_") == "" {
				icons = append(icons, "[emote:"+id+"]")
				if len(icons) == 8 {
					break
				}
			}
		}
		e.Emotes = strings.Join(icons, " ")
		if e.Text == "" {
			e.Text = e.Emotes
		}
		if e.Text == "" {
			return empty, nil
		}
	case "gift":
		// Older versions flatten gift fields. Current connector versions nest
		// them. A streak's repeat count is cumulative, so emit only its final row.
		// https://ttlc.docs.isaackogan.com/guides/gifts/
		var gift struct {
			Name               string
			Type, DiamondCount json.RawMessage
		}
		if len(v.Gift) > 0 && v.Gift[0] == '{' {
			_ = json.Unmarshal(v.Gift, &gift)
		}
		kind := tikFirst(tikString(v.GiftType), tikString(gift.Type))
		finished := tikString(v.RepeatEnd)
		if (kind == "1" || kind == "" && len(v.RepeatEnd) > 0) && finished != "true" && finished != "1" {
			return empty, nil
		}
		n := tikPositive(v.RepeatCount)
		if n == "" {
			if len(v.RepeatCount) > 0 && !bytes.Equal(v.RepeatCount, []byte("null")) {
				return empty, nil
			}
			n = "1"
		}
		e.Kind, e.Text, e.SourceUnits = "gift", tikFirst(v.GiftName, gift.Name, "礼物"), "× "+n
		if per := tikFirst(tikPositive(v.DiamondCount), tikPositive(gift.DiamondCount)); per != "" {
			e.SourceUnits += " · " + per + " diamonds/件"
		}
		if group := tikPositive(v.GroupID); kind == "1" && group != "" {
			e.EventID = "tf/streak/" + group
		}
	case "like":
		n := tikPositive(v.LikeCount)
		if n == "" {
			return empty, nil
		}
		e.Kind, e.Text, e.SourceUnits = "like", "点赞", "× "+n
	case "follow":
		e.Kind, e.Text = "follow", "关注了主播"
	case "share":
		e.Kind, e.Text = "share", "分享了直播间"
	case "subscribe":
		e.Kind, e.Text = "subscription", "订阅了主播"
	}
	if e.AuthorName == "" && e.EventID == "" {
		return empty, nil
	}
	return e, nil
}

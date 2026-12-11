package extra

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/coder/websocket"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/chat"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/platform/kickchat"
)

var clusterRE = regexp.MustCompile("^[a-z0-9-]{2,20}$")
var keyRE = regexp.MustCompile("^[a-zA-Z0-9]{8,64}$")

func Kick(ctx context.Context, c chat.Config, emit Emit, report Report) error {
	var room struct{ ID int64 }
	if err := request(ctx, "https://kick.com/api/v2/channels/"+url.PathEscape(c.Room)+"/chatroom", nil, &room); err != nil {
		return err
	}
	if room.ID <= 0 {
		return protocolError
	}
	var nonce [16]byte
	rand.Read(nonce[:])
	body := []byte(fmt.Sprintf("{\"client\":{\"type\":\"web\",\"id\":%q},\"capabilities\":{\"accepted_providers\":[{\"provider\":\"pusher\"}]}}", hex.EncodeToString(nonce[:])))
	var realtime struct {
		Data struct {
			Connections []struct {
				Provider    string
				Credentials struct {
					Key     string `json:"app_key"`
					Cluster string
				}
			}
		}
	}
	if err := request(ctx, "https://web.kick.com/api/v1/realtime/connection", body, &realtime); err != nil {
		return err
	}
	for _, link := range realtime.Data.Connections {
		auth := link.Credentials
		if link.Provider == "pusher" && clusterRE.MatchString(auth.Cluster) && keyRE.MatchString(auth.Key) {
			address := "wss://ws-" + auth.Cluster + ".pusher.com/app/" + auth.Key + "?protocol=7&client=js&version=8.4.0&flash=false"
			return kickSession(ctx, address, c.Room, fmt.Sprintf("chatrooms.%d.v2", room.ID), emit, report)
		}
	}
	return protocolError
}

func kickSession(ctx context.Context, endpoint, room, channel string, emit Emit, report Report) error {
	ws, err := dial(ctx, endpoint, "https://kick.com")
	if err != nil {
		return err
	}
	defer ws.CloseNow()
	send := func(event string, data any) error {
		msg, _ := json.Marshal(map[string]any{"event": event, "data": data})
		return write(ctx, ws, websocket.MessageText, msg)
	}
	ready := false
	for {
		timeout := 20 * time.Second
		if ready {
			timeout = 160 * time.Second
		}
		raw, err := read(ctx, ws, timeout)
		if err != nil {
			return err
		}
		var m struct {
			Event, Channel string
			Data           json.RawMessage
		}
		if json.Unmarshal(raw, &m) != nil {
			return protocolError
		}
		switch m.Event {
		case "pusher:connection_established":
			if err = send("pusher:subscribe", map[string]string{"channel": channel}); err != nil {
				return err
			}
		case "pusher:ping":
			if err = send("pusher:pong", struct{}{}); err != nil {
				return err
			}
		case "pusher:error", "pusher:subscription_error":
			return protocolError
		case "pusher_internal:subscription_succeeded", "pusher:subscription_succeeded":
			if m.Channel == channel {
				ready = true
				report("CONNECTED", "")
			}
		default:
			if ready && m.Channel == channel {
				if e, ok := kickEvent(room, m.Event, m.Data); ok {
					emit(e)
				}
			}
		}
	}
}

func kickEvent(room, name string, raw []byte) (chat.Event, bool) {
	var quoted string
	if json.Unmarshal(raw, &quoted) == nil {
		raw = []byte(quoted)
	}
	var data struct {
		ID      string
		Content string
		Created string `json:"created_at"`
		Sender  struct {
			ID       int64
			Username string
			Identity struct{ Badges []kickchat.Badge }
		}
		Message         struct{ ID string }
		Username        string
		Months          int
		GiftedUsernames []string `json:"gifted_usernames"`
	}
	if json.Unmarshal(raw, &data) != nil {
		return chat.Event{}, false
	}
	e := chat.Event{RoomID: room, EventID: data.ID, AuthorName: data.Sender.Username, Kind: "text", Text: data.Content}
	if data.Sender.ID > 0 {
		e.AuthorID = strconv.FormatInt(data.Sender.ID, 10)
	}
	e.PublishedAt, _ = time.Parse(time.RFC3339Nano, data.Created)
	switch strings.TrimPrefix(name, "App\\Events\\") {
	case "ChatMessageEvent":
		kickchat.Decorate(&e, data.Sender.Identity.Badges)
		if data.ID == "" || data.Content == "" {
			return chat.Event{}, false
		}
	case "MessageDeletedEvent":
		e.Kind, e.Text, e.RelatedID, e.EventID = "deletion", "消息已撤回", data.Message.ID, ""
		if e.RelatedID == "" {
			e.RelatedID = data.ID
		}
		if e.RelatedID == "" {
			return chat.Event{}, false
		}
	case "SubscriptionEvent", "ChannelSubscriptionEvent":
		e.Kind, e.Text, e.AuthorName = "subscription", "订阅了频道", data.Username
		if data.Months > 0 {
			e.SourceUnits = fmt.Sprintf("%d 个月", data.Months)
		}
	case "GiftedSubscriptionsEvent":
		e.Kind, e.Text, e.AuthorName = "gift", "赠送订阅", data.Username
		if len(data.GiftedUsernames) > 0 {
			e.SourceUnits = fmt.Sprintf("%d 份", len(data.GiftedUsernames))
		}
	default:
		return chat.Event{}, false
	}
	return e, true
}

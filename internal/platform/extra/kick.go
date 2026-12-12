package extra

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/url"
	"regexp"
	"time"

	"github.com/coder/websocket"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/chat"
)

var clusterRE = regexp.MustCompile("^[a-z0-9-]{2,20}$")
var keyRE = regexp.MustCompile("^[a-zA-Z0-9]{8,64}$")

type kickRoom struct {
	ID        int64
	ChannelID int64 `json:"channel_id"`
}

func Kick(ctx context.Context, c chat.Config, emit Emit, report Report) error {
	var room kickRoom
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
			return kickSession(ctx, address, c.Room, room, emit, report)
		}
	}
	return protocolError
}

func kickSession(ctx context.Context, endpoint, room string, ids kickRoom, emit Emit, report Report) error {
	ws, err := dial(ctx, endpoint, "https://kick.com")
	if err != nil {
		return err
	}
	defer ws.CloseNow()
	send := func(event string, data any) error {
		msg, _ := json.Marshal(map[string]any{"event": event, "data": data})
		return write(ctx, ws, websocket.MessageText, msg)
	}
	// The channel and chatroom identifiers are distinct. Only the main
	// subscription establishes chat readiness. Gift streams are optional.
	primary := fmt.Sprintf("chatrooms.%d.v2", ids.ID)
	subs := fmt.Sprintf("chatroom_%d", ids.ID)
	feeds := []string{primary, subs}
	gifts := ""
	if ids.ChannelID > 0 {
		gifts = fmt.Sprintf("channel_%d", ids.ChannelID)
		feeds = append(feeds, gifts)
	}
	established := false
	active := map[string]bool{}
	unavailable := map[string]bool{}
	status := func() {
		if !active[primary] {
			return
		}
		if gifts == "" || len(unavailable) > 0 {
			report("CONNECTED", "Kick 部分礼物频道不可用，仍可接收聊天。")
		} else {
			report("CONNECTED", "")
		}
	}
	for {
		timeout := 20 * time.Second
		if active[primary] {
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
			if established {
				return protocolError
			}
			established = true
			for _, channel := range feeds {
				if err = send("pusher:subscribe", map[string]string{"channel": channel}); err != nil {
					return err
				}
			}
		case "pusher:ping":
			if err = send("pusher:pong", struct{}{}); err != nil {
				return err
			}
		case "pusher:error":
			return protocolError
		case "pusher:subscription_error", "pusher_internal:subscription_error":
			if m.Channel == "" || m.Channel == primary {
				return protocolError
			}
			if m.Channel == gifts || m.Channel == subs {
				delete(active, m.Channel)
				unavailable[m.Channel] = true
				status()
			}
		case "pusher_internal:subscription_succeeded", "pusher:subscription_succeeded":
			if established && m.Channel != "" && (m.Channel == primary || m.Channel == subs || m.Channel == gifts) {
				active[m.Channel] = true
				if m.Channel == primary || unavailable[m.Channel] {
					delete(unavailable, m.Channel)
					status()
				}
			}
		default:
			if !active[primary] || !active[m.Channel] {
				continue
			}
			name := kickName(m.Event)
			switch m.Channel {
			case subs:
				if name != "GiftedSubscriptionsEvent" && name != "RewardRedeemedEvent" {
					continue
				}
			case gifts:
				if name != "KicksGifted" {
					continue
				}
			case primary:
				if name == "KicksGifted" || name == "RewardRedeemedEvent" {
					continue
				}
			}
			if e, ok := kickEvent(room, ids, name, m.Data); ok {
				emit(e)
			}
		}
	}
}

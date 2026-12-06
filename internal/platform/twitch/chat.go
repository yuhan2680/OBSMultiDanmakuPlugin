package twitch

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/coder/websocket"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/chat"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/platform/oauth"
)

type message struct {
	Metadata struct {
		ID               string    `json:"message_id"`
		Type             string    `json:"message_type"`
		Timestamp        time.Time `json:"message_timestamp"`
		SubscriptionType string    `json:"subscription_type"`
	} `json:"metadata"`
	Payload struct {
		Session struct {
			ID        string `json:"id"`
			Keepalive int    `json:"keepalive_timeout_seconds"`
			Reconnect string `json:"reconnect_url"`
		} `json:"session"`
		Event struct {
			ID          string `json:"message_id"`
			Broadcaster string `json:"broadcaster_user_id"`
			Chatter     string `json:"chatter_user_id"`
			Name        string `json:"chatter_user_name"`
			Message     struct {
				Text string `json:"text"`
			} `json:"message"`
		} `json:"event"`
	} `json:"payload"`
}

func read(ctx context.Context, conn *websocket.Conn, timeout time.Duration) (message, error) {
	var m message
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	t, raw, err := conn.Read(ctx)
	if err != nil {
		return m, errors.New("Twitch 连接中断或心跳超时")
	}
	if t != websocket.MessageText || json.Unmarshal(raw, &m) != nil || m.Metadata.Type == "" {
		return m, errors.New("Twitch EventSub 事件格式无效")
	}
	return m, nil
}

type socket struct {
	conn    *websocket.Conn
	session string
	timeout time.Duration
}

func open(ctx context.Context, endpoint string) (socket, error) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	ws, _, err := websocket.Dial(ctx, endpoint, &websocket.DialOptions{HTTPClient: oauth.HTTP})
	if err != nil {
		return socket{}, errors.New("无法连接 Twitch EventSub")
	}
	ws.SetReadLimit(128 << 10)
	m, err := read(ctx, ws, 10*time.Second)
	session := m.Payload.Session
	if err != nil || m.Metadata.Type != "session_welcome" || session.ID == "" || len(session.ID) > 1024 || session.Keepalive > 600 || session.Keepalive < 0 {
		ws.CloseNow()
		return socket{}, errors.New("Twitch EventSub 握手失败")
	}
	// Migrated sessions can omit the interval; the original negotiated
	// interval is inherited by the caller.
	return socket{ws, session.ID, time.Duration(session.Keepalive) * time.Second}, nil
}

type incoming struct {
	msg message
	err error
}

func (s socket) listen(ctx context.Context) <-chan incoming {
	out := make(chan incoming, 16)
	go func() {
		defer close(out)
		for {
			m, err := read(ctx, s.conn, s.timeout+time.Second)
			select {
			case out <- incoming{m, err}:
			case <-ctx.Done():
				return
			}
			if err != nil {
				return
			}
		}
	}()
	return out
}

func validMigration(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "wss" || u.User != nil || u.Fragment != "" || u.Port() != "" {
		return false
	}
	host := strings.ToLower(u.Hostname())
	return host == "eventsub.wss.twitch.tv" || strings.HasSuffix(host, ".twitch.tv")
}

type handoff struct {
	socket socket
	err    error
}

// During an EventSub migration, keep consuming the old socket while waiting
// for the replacement welcome. The existing subscription transfers with it.
func events(ctx context.Context, first socket, owner user, migrate func(context.Context, string) (socket, error), emit func(chat.Event)) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	active := first
	if active.timeout == 0 {
		active.timeout = 10 * time.Second
	}
	defer func() { active.conn.CloseNow() }()
	input := active.listen(ctx)
	var pending <-chan handoff
	var ring [1024]string
	seen := make(map[string]bool)
	pos := 0
	deliver := func(m message) {
		ev := m.Payload.Event
		if m.Metadata.SubscriptionType != "channel.chat.message" || ev.Broadcaster != owner.ID || ev.ID == "" || len(ev.ID) > 512 || m.Metadata.ID == "" || len(m.Metadata.ID) > 512 || ev.Message.Text == "" || seen[m.Metadata.ID] {
			return
		}
		delete(seen, ring[pos])
		ring[pos] = m.Metadata.ID
		pos = (pos + 1) % len(ring)
		seen[m.Metadata.ID] = true
		emit(chat.Event{Platform: "twitch", RoomID: owner.Login, EventID: ev.ID, Kind: "text", AuthorID: ev.Chatter, AuthorName: ev.Name, Text: ev.Message.Text, PublishedAt: m.Metadata.Timestamp, ReceivedAt: time.Now().UTC()})
	}
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case replacement := <-pending:
			if replacement.err != nil {
				return replacement.err
			}
			if replacement.socket.timeout == 0 {
				replacement.socket.timeout = active.timeout
			}
			active.conn.CloseNow()
			if input != nil {
				for item := range input {
					if item.msg.Metadata.Type == "notification" {
						deliver(item.msg)
					}
				}
			}
			active = replacement.socket
			input = active.listen(ctx)
			pending = nil
		case item, ok := <-input:
			if !ok || item.err != nil {
				if pending != nil {
					input = nil
					continue
				}
				return errors.New("Twitch 聊天连接中断，正在重新订阅")
			}
			m := item.msg
			switch m.Metadata.Type {
			case "notification":
				deliver(m)
			case "revocation":
				return fmt.Errorf("Twitch 已撤销订阅，请检查应用权限并重新授权：%w", chat.ErrAction)
			case "session_reconnect":
				if pending != nil {
					continue
				}
				replies := make(chan handoff)
				pending = replies
				go func(raw string) {
					next, err := migrate(ctx, raw)
					select {
					case replies <- handoff{next, err}:
					case <-ctx.Done():
						if err == nil {
							next.conn.CloseNow()
						}
					}
				}(m.Payload.Session.Reconnect)
			}
		}
	}
}

func Run(ctx context.Context, c chat.Config, emit func(chat.Event), state func(string, string)) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	api := api{clientID: c.ClientID, source: &oauth.Source{Ctx: ctx, Settings: c, Config: config(c)}, helix: "https://api.twitch.tv/helix", validateURL: idAPI + "/validate"}
	owner, err := api.owner(ctx, c.Room)
	if err != nil {
		return err
	}
	ws, err := open(ctx, "wss://eventsub.wss.twitch.tv/ws")
	if err != nil {
		return err
	}
	if err = api.subscribe(ctx, owner.ID, ws.session); err != nil {
		ws.conn.CloseNow()
		return err
	}
	state("CONNECTED", "")
	validation := make(chan error, 1)
	go func() {
		ticker := time.NewTicker(time.Hour)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				if _, e := api.owner(ctx, owner.ID); e != nil {
					validation <- e
					cancel()
					return
				}
			}
		}
	}()
	err = events(ctx, ws, owner, func(ctx context.Context, raw string) (socket, error) {
		if !validMigration(raw) {
			return socket{}, errors.New("Twitch 返回的重连地址无效")
		}
		return open(ctx, raw)
	}, emit)
	select {
	case e := <-validation:
		return e
	default:
		return err
	}
}

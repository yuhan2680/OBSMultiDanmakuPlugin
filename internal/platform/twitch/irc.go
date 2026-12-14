package twitch

import (
	"context"
	"crypto/rand"
	"encoding/binary"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/coder/websocket"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/chat"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/platform/oauth"
)

const ircURL = "wss://irc-ws.chat.twitch.tv:443"

var loginPattern = regexp.MustCompile("^[a-z0-9_]{1,25}$")

// A stable nickname for this process. Retry never changes the identity after
// a refusal. Guest reads depend on what the server permits for the room.
var guestNick = func() string {
	var b [4]byte
	rand.Read(b[:])
	return "justinfan" + strconv.FormatUint(uint64(binary.BigEndian.Uint32(b[:])), 10)
}()

func RunIRC(ctx context.Context, c chat.Config, emit func(chat.Event), state func(string, string)) error {
	return runIRC(ctx, c, ircURL, emit, state)
}

func runIRC(ctx context.Context, c chat.Config, endpoint string, emit func(chat.Event), state func(string, string)) error {
	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	room := strings.ToLower(strings.TrimSpace(c.Room))
	nick, token := guestNick, ""
	if c.Secret("token") != "" || c.ClientID != "" {
		a := newAPI(ctx, c)
		u, err := a.ownerScoped(ctx, room, "chat:read")
		if err != nil {
			return err
		}
		t, err := a.source.Token()
		if err != nil {
			return err
		}
		nick, room, token = u.Login, u.Login, t.AccessToken
		go func() {
			tick := time.NewTicker(time.Hour)
			defer tick.Stop()
			for {
				select {
				case <-ctx.Done():
					return
				case <-tick.C:
					if _, err := a.ownerScoped(ctx, room, "chat:read"); err != nil {
						cancel(err)
						return
					}
				}
			}
		}()
	} else if !c.DirectReadApproved {
		return fmt.Errorf("访客 IRC 需要事先取得 Twitch 书面许可，请在设置中确认，或使用登录 IRC：%w", chat.ErrAction)
	}
	if !loginPattern.MatchString(room) || !loginPattern.MatchString(nick) || strings.ContainsAny(token, " \t\r\n") {
		return fmt.Errorf("IRC 访客模式需要公开频道登录名；登录授权需具备 chat:read：%w", chat.ErrAction)
	}
	err := ircSession(ctx, endpoint, nick, token, room, emit, state)
	if ctx.Err() != nil {
		return context.Cause(ctx)
	}
	return err
}

type ircMessage struct {
	cmd, prefix, body string
	params            []string
	tags              map[string]string
}

var decodeTag = strings.NewReplacer(`\:`, ";", `\s`, " ", `\\`, "\\", `\r`, "", `\n`, "")

func parseIRC(line string) (ircMessage, bool) {
	m := ircMessage{tags: map[string]string{}}
	if len(line) == 0 || len(line) > 16384 || strings.ContainsAny(line, "\x00\n\r") {
		return m, false
	}
	if strings.HasPrefix(line, "@") {
		tags, rest, ok := strings.Cut(line[1:], " ")
		if !ok {
			return m, false
		}
		line = rest
		for field := range strings.SplitSeq(tags, ";") {
			if field == "" {
				continue
			}
			k, v, _ := strings.Cut(field, "=")
			if _, exists := m.tags[k]; exists || k == "" || len(m.tags) >= 128 {
				return m, false
			}
			m.tags[k] = decodeTag.Replace(v)
		}
	}
	if strings.HasPrefix(line, ":") {
		prefix, rest, ok := strings.Cut(line[1:], " ")
		if !ok {
			return m, false
		}
		line = rest
		m.prefix = prefix
	}
	before, body, _ := strings.Cut(line, " :")
	fields := strings.Fields(before)
	if len(fields) == 0 || len(fields) > 16 {
		return m, false
	}
	m.cmd, m.params, m.body = fields[0], fields[1:], body
	return m, true
}

func (m ircMessage) event(room string) (chat.Event, bool) {
	if len(m.params) == 0 || !strings.EqualFold(m.params[0], "#"+room) {
		return chat.Event{}, false
	}
	t := m.tags
	name := t["display-name"]
	if name == "" {
		name, _, _ = strings.Cut(m.prefix, "!")
	}
	e := chat.Event{Platform: "twitch", RoomID: room, EventID: t["id"], AuthorName: name, AuthorID: t["user-id"], Badges: t["badges"], Emotes: t["emotes"], ReceivedAt: time.Now().UTC()}
	if stamp, err := strconv.ParseInt(t["tmi-sent-ts"], 10, 64); err == nil && stamp > 0 && stamp < 253402300800000 {
		e.PublishedAt = time.UnixMilli(stamp).UTC()
	}
	switch m.cmd {
	case "PRIVMSG":
		e.Kind = "text"
		m.body = actionText(m.body)
		e.Text = m.body
		if bits, err := strconv.ParseUint(t["bits"], 10, 64); err == nil && bits > 0 {
			e.Kind = "cheer"
			e.SourceUnits = strconv.FormatUint(bits, 10) + " Bits"
		}
		chatReward(&e, t["msg-id"], t["custom-reward-id"] != "")
		if t["source-room-id"] != "" && t["source-room-id"] != t["room-id"] {
			e.Badges = sharedBadge(e.Badges)
		}
		e.RelatedID = t["reply-parent-msg-id"]
	case "USERNOTICE":
		ircNotice(t, &e, m.body)
	case "CLEARMSG":
		e.Kind = "deletion"
		e.RelatedID = t["target-msg-id"]
		e.Text = "消息已撤回"
		if e.RelatedID == "" {
			return chat.Event{}, false
		}
	case "CLEARCHAT":
		if len(m.params) != 1 || m.prefix != "tmi.twitch.tv" {
			return chat.Event{}, false
		}
		if id, targeted := t["target-user-id"]; targeted {
			return chat.Event{Platform: "twitch", RoomID: room, AuthorID: id, Clear: chat.ClearUser}, id != ""
		}
		// A timeout without a reliable user ID must never clear the room.
		_, timeout := t["ban-duration"]
		return chat.Event{Platform: "twitch", RoomID: room, Clear: chat.ClearRoom}, !timeout && m.body == ""
	default:
		return chat.Event{}, false
	}
	if e.Emotes != "" && (m.cmd == "PRIVMSG" || m.cmd == "USERNOTICE") {
		placeIRCEmotes(&e, m.body)
	}
	return e, e.Text != ""
}

func ircSession(ctx context.Context, address, nick, token, room string, emit func(chat.Event), state func(string, string)) error {
	handshake, stop := context.WithTimeout(ctx, 10*time.Second)
	ws, _, err := websocket.Dial(handshake, address, &websocket.DialOptions{HTTPClient: oauth.HTTP})
	stop()
	if err != nil {
		return errors.New("无法连接 Twitch IRC")
	}
	defer ws.CloseNow()
	ws.SetReadLimit(128 << 10)
	write := func(line string) error {
		deadline, done := context.WithTimeout(ctx, 5*time.Second)
		defer done()
		if ws.Write(deadline, websocket.MessageText, []byte(line+"\r\n")) != nil {
			return errors.New("Twitch IRC 连接写入失败")
		}
		return nil
	}
	if err = write("CAP REQ :twitch.tv/tags twitch.tv/commands twitch.tv/membership"); err != nil {
		return err
	}
	if token != "" {
		if err = write("PASS oauth:" + token); err != nil {
			return err
		}
	}
	if err = write("NICK " + nick); err != nil {
		return err
	}
	connectBy := time.Now().Add(15 * time.Second)
	welcomed, joined := false, false
	for ctx.Err() == nil {
		end := connectBy
		if joined {
			end = time.Now().Add(6 * time.Minute)
		}
		read, done := context.WithDeadline(ctx, end)
		typ, payload, err := ws.Read(read)
		done()
		if err != nil {
			if !joined {
				return errors.New("Twitch IRC 加入频道的连接中断或超时")
			}
			return errors.New("Twitch IRC 连接中断")
		}
		if typ != websocket.MessageText {
			return errors.New("Twitch IRC 响应类型无效")
		}
		for line := range strings.SplitSeq(strings.TrimSuffix(string(payload), "\r\n"), "\r\n") {
			m, ok := parseIRC(line)
			if !ok {
				return errors.New("Twitch IRC 消息格式无效")
			}
			switch m.cmd {
			case "PING":
				if err := write("PONG :" + m.body); err != nil {
					return err
				}
			case "001":
				if !welcomed {
					welcomed = true
					if err := write("JOIN #" + room); err != nil {
						return err
					}
				}
			case "366", "ROOMSTATE", "JOIN":
				if !welcomed || joined {
					continue
				}
				channel := "#" + room
				match := m.cmd == "366" && len(m.params) > 1 && strings.EqualFold(m.params[1], channel)
				if len(m.params) > 0 && strings.EqualFold(m.params[0], channel) {
					login, _, _ := strings.Cut(m.prefix, "!")
					match = m.cmd == "ROOMSTATE" || (m.cmd == "JOIN" && strings.EqualFold(login, nick))
				}
				if match {
					joined = true
					state("CONNECTED", "Twitch IRC · 只读")
				}
			case "RECONNECT":
				return errors.New("Twitch IRC 请求重连")
			case "NOTICE", "464", "465", "433", "403", "474", "ERROR":
				if !joined || m.cmd != "NOTICE" || m.tags["msg-id"] == "msg_banned" || m.tags["msg-id"] == "msg_channel_suspended" {
					return fmt.Errorf("Twitch IRC 拒绝登录或频道访问，请检查权限：%w", chat.ErrAction)
				}
			default:
				if joined {
					if e, ok := m.event(room); ok {
						emit(e)
					}
				}
			}
		}
	}
	return ctx.Err()
}

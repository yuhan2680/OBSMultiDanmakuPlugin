package extra

import (
	"context"
	"encoding/json"
	"errors"
	"net/url"
	"strings"
	"time"

	"github.com/coder/websocket"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/chat"
)

const czPartial = "CHZZK 聊天已连接，部分赞助或订阅事件不可用。"

type czFrame struct {
	raw []byte
	err error
}
type czSubscriptionResult struct {
	kind string
	err  error
}

func (g *ChzzkGrant) subscribe(ctx context.Context, key string, out chan<- czSubscriptionResult) {
	for _, kind := range []string{"CHAT", "DONATION", "SUBSCRIPTION"} {
		path := "/open/v1/sessions/events/subscribe/" + strings.ToLower(kind) + "?sessionKey=" + url.QueryEscape(key)
		err := g.call(ctx, path, map[string]string{}, nil)
		select {
		case <-ctx.Done():
			return
		case out <- czSubscriptionResult{kind, err}:
		}
		if err != nil && (kind == "CHAT" || errors.Is(err, errCzGrant) || errors.Is(err, chat.ErrCreatorInvalid)) {
			return
		}
	}
}

// Only the socket reader loop mutates this state. Subscription requests
// run separately so a slow API response cannot prevent a heartbeat.
type czSession struct {
	grant               *ChzzkGrant
	emit                Emit
	report              Report
	startup             *time.Timer
	results             chan czSubscriptionResult
	joined, started     bool
	active, unavailable map[string]bool
}

func (s *czSession) subscription(name string, err error) error {
	if err != nil {
		if name == "CHAT" || errors.Is(err, errCzGrant) || errors.Is(err, chat.ErrCreatorInvalid) {
			return err
		}
		s.unavailable[name] = true
		delete(s.active, name)
	} else if !s.unavailable[name] {
		// A late HTTP 200 cannot restore a subscription revoked on the socket.
		s.active[name] = true
	}
	if s.active["CHAT"] {
		s.startup.Stop()
		detail := ""
		if len(s.unavailable) != 0 {
			detail = czPartial
		}
		s.report("CONNECTED", detail)
	}
	return nil
}

func (s *czSession) system(ctx context.Context, raw json.RawMessage) error {
	var sys struct {
		Type string
		Data struct{ SessionKey, EventType, ChannelID string }
	}
	if !czUnpack(raw, &sys) {
		return protocolError
	}
	d := sys.Data
	if d.ChannelID != "" && d.ChannelID != s.grant.room {
		return errCzMismatch
	}
	switch sys.Type {
	case "connected":
		if s.started || d.SessionKey == "" || len(d.SessionKey) > 4096 {
			return protocolError
		}
		s.started = true
		go s.grant.subscribe(ctx, d.SessionKey, s.results)
	case "subscribed", "revoked", "unsubscribed":
		if !s.started || d.ChannelID != s.grant.room {
			return nil
		}
		name := strings.ToUpper(d.EventType)
		switch name {
		case "CHAT", "DONATION", "SUBSCRIPTION":
			if sys.Type == "subscribed" {
				return s.subscription(name, nil)
			}
			if name == "CHAT" {
				return errCzGrant
			}
			return s.subscription(name, errCzScope)
		}
	}
	return nil
}

func (s *czSession) packet(ctx context.Context, raw []byte) error {
	if len(raw) == 0 {
		return protocolError
	}
	switch raw[0] {
	case '0':
		s.joined = true
	case '1', '4':
		return protocolError
	case '2':
		var pair []json.RawMessage
		var kind string
		if !s.joined || json.Unmarshal(raw[1:], &pair) != nil || len(pair) != 2 || json.Unmarshal(pair[0], &kind) != nil {
			return nil
		}
		if kind == "SYSTEM" {
			return s.system(ctx, pair[1])
		}
		if s.active[kind] {
			if e, ok := czOfficialEvent(s.grant.room, kind, pair[1]); ok {
				s.emit(e)
			}
		}
	}
	return nil
}

// CHZZK speaks Socket.IO v2 over Engine.IO v3. The client sends text
// heartbeat packets even when a busy channel never pauses its messages.
func (g *ChzzkGrant) chat(parent context.Context, address string, emit Emit, report Report) error {
	ws, err := dial(parent, address, chzzkOrigin)
	if err != nil {
		return err
	}
	defer ws.CloseNow()
	ctx, cancel := context.WithCancel(parent)
	defer cancel()
	open, err := read(ctx, ws, 15*time.Second)
	if err != nil {
		return err
	}
	var hello struct {
		Sid                       string
		PingInterval, PingTimeout int
	}
	if len(open) < 2 || open[0] != '0' || json.Unmarshal(open[1:], &hello) != nil || hello.Sid == "" ||
		hello.PingInterval < 100 || hello.PingInterval > 120000 || hello.PingTimeout < 100 || hello.PingTimeout > 120000 {
		return protocolError
	}
	in := make(chan czFrame, 8)
	go func() {
		for {
			_, raw, err := ws.Read(ctx)
			select {
			case <-ctx.Done():
				return
			case in <- czFrame{raw, err}:
			}
			if err != nil {
				return
			}
		}
	}()
	interval := time.Duration(hello.PingInterval) * time.Millisecond
	timer := time.NewTimer(interval)
	defer timer.Stop()
	startup := time.NewTimer(30 * time.Second)
	defer startup.Stop()
	session := czSession{
		grant: g, emit: emit, report: report, startup: startup,
		results: make(chan czSubscriptionResult, 3),
		active:  map[string]bool{}, unavailable: map[string]bool{},
	}
	waiting := false
	send := func(s string) error { return write(ctx, ws, websocket.MessageText, []byte(s)) }
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-startup.C:
			return errors.New("CHZZK 聊天订阅超时")
		case <-timer.C:
			if waiting {
				return errors.New("CHZZK 聊天心跳超时")
			}
			if err := send("2"); err != nil {
				return err
			}
			waiting = true
			timer.Reset(time.Duration(hello.PingTimeout) * time.Millisecond)
		case res := <-session.results:
			if err := session.subscription(res.kind, res.err); err != nil {
				return err
			}
		case frame := <-in:
			if frame.err != nil {
				return frame.err
			}
			raw := frame.raw
			if len(raw) == 0 {
				return protocolError
			}
			switch raw[0] {
			case '1':
				return errors.New("CHZZK 聊天连接已断开")
			case '2':
				if len(raw) > 65 {
					return protocolError
				}
				if err := send("3" + string(raw[1:])); err != nil {
					return err
				}
			case '3':
				if waiting {
					timer.Reset(interval)
					waiting = false
				}
			case '4':
				if err := session.packet(ctx, raw[1:]); err != nil {
					return err
				}
			}
		}
	}
}

func czOfficialEvent(room, kind string, raw json.RawMessage) (chat.Event, bool) {
	var d struct {
		ChannelID, SenderChannelID, ChatChannelID, UserRoleCode, Content string
		Profile                                                          czProfile
		MessageTime                                                      int64
		Emojis                                                           json.RawMessage
		DonatorChannelID, DonatorNickname, DonationText, DonationType    string
		PayAmount                                                        json.Number
		IsAnonymous                                                      bool
		SubscriberChannelID, SubscriberNickname, TierName                string
		Month, TierNo                                                    int
	}
	if !czUnpack(raw, &d) || d.ChannelID != room || room == "" {
		return chat.Event{}, false
	}
	e := chat.Event{RoomID: room, Emotes: czEmotes(d.Emojis)}
	switch kind {
	case "CHAT":
		if d.SenderChannelID == "" || d.Content == "" && e.Emotes == "" {
			return chat.Event{}, false
		}
		if d.Profile.UserRoleCode == "" {
			d.Profile.UserRoleCode = d.UserRoleCode
		}
		e.Kind, e.Text = "text", d.Content
		czBindIcons(&e, d.Emojis)
		e.AuthorID, e.AuthorName = d.SenderChannelID, d.Profile.Nickname
		e.Badges = d.Profile.tags()
		if d.MessageTime > 0 && d.MessageTime < 253402300800000 {
			e.PublishedAt = time.UnixMilli(d.MessageTime).UTC()
			e.EventID = czEventID(firstNonempty(d.ChatChannelID, room), d.SenderChannelID, d.MessageTime)
		}
	case "DONATION":
		if !czDonation(&e, d.PayAmount) {
			return chat.Event{}, false
		}
		if !d.IsAnonymous {
			e.AuthorID, e.AuthorName = d.DonatorChannelID, d.DonatorNickname
		}
		e.Text = d.DonationText
		czBindIcons(&e, d.Emojis)
		e.SourceUnits = d.DonationType
	case "SUBSCRIPTION":
		e.AuthorID, e.AuthorName = d.SubscriberChannelID, d.SubscriberNickname
		if e.AuthorID == "" || d.Month < 0 || d.TierNo < 0 {
			return chat.Event{}, false
		}
		czSubscription(&e, d.TierName, d.TierNo, d.Month)
	default:
		return chat.Event{}, false
	}
	return e, true
}

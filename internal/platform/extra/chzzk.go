package extra

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf16"

	"github.com/coder/websocket"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/chat"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/platform/czicon"
)

const chzzkOrigin = "https://chzzk.naver.com"

var chzzkChannel = regexp.MustCompile("^[a-f0-9]{32}$")
var chzzkChatID = regexp.MustCompile("^[a-zA-Z0-9_-]{1,80}$")

// ChzzkWeb is anonymous and read-only. It never supplies a Naver login,
// asks for posting privileges, or connects to a host from a pasted URL.
func ChzzkWeb(ctx context.Context, c chat.Config, emit Emit, report Report) error {
	if !chzzkChannel.MatchString(c.Room) {
		return protocolError
	}
	var live struct {
		Code    int
		Content struct {
			Status, ChatChannelID, ChannelID                      string
			Adult, KrOnlyViewing, Private, IsPrivate, MembersOnly bool
			ChatActive                                            *bool
			Channel                                               struct{ ChannelID string }
		}
	}
	if err := request(ctx, "https://api.chzzk.naver.com/polling/v3.1/channels/"+c.Room+"/live-status", nil, &live); err != nil {
		return err
	}
	v := live.Content
	if live.Code != 200 || v.ChannelID != "" && v.ChannelID != c.Room || v.Channel.ChannelID != "" && v.Channel.ChannelID != c.Room {
		return protocolError
	}
	if v.Status == "CLOSE" || v.Status == "CLOSED" {
		return fmt.Errorf("CHZZK 频道当前未开播：%w", chat.ErrEnded)
	}
	if v.Adult || v.KrOnlyViewing || v.Private || v.IsPrivate || v.MembersOnly || v.ChatActive != nil && !*v.ChatActive {
		return fmt.Errorf("CHZZK 房间受限或已关闭聊天，请在平台核对：%w", chat.ErrAction)
	}
	cid := v.ChatChannelID
	if v.Status != "OPEN" || !chzzkChatID.MatchString(cid) {
		return protocolError
	}
	var token struct {
		Code    int
		Content struct{ AccessToken string }
	}
	address := "https://comm-api.game.naver.com/nng_main/v1/chats/access-token?channelId=" + url.QueryEscape(cid) + "&chatType=STREAMING"
	if err := request(ctx, address, nil, &token); err != nil {
		return err
	}
	key := token.Content.AccessToken
	if token.Code != 200 || key == "" || len(key) > 8192 {
		return protocolError
	}
	var shard int
	for _, ch := range cid {
		shard += int(ch)
	}
	return chzzkWebSession(ctx, fmt.Sprintf("wss://kr-ss%d.chat.naver.com/chat", shard%9+1), c.Room, cid, key, emit, report)
}

func chzzkWebSession(ctx context.Context, address, room, cid, key string, emit Emit, report Report) error {
	ws, err := dial(ctx, address, chzzkOrigin)
	if err != nil {
		return err
	}
	defer ws.CloseNow()
	hello, _ := json.Marshal(map[string]any{
		"ver": "2", "cmd": 100, "tid": 1, "svcid": "game", "cid": cid,
		"bdy": map[string]any{"auth": "READ", "devType": 2001, "accTkn": key},
	})
	if err = write(ctx, ws, websocket.MessageText, hello); err != nil {
		return err
	}
	deadline := time.Now().Add(15 * time.Second)
	ready := false
	for {
		timeout := 90 * time.Second
		if !ready {
			timeout = time.Until(deadline)
		}
		payload, err := read(ctx, ws, timeout)
		if err != nil {
			return err
		}
		var frame struct {
			Cmd     *int
			Cid     string
			Bdy     json.RawMessage
			RetCode int
		}
		if json.Unmarshal(payload, &frame) != nil || frame.Cmd == nil {
			return protocolError
		}
		if frame.Cid != "" && frame.Cid != cid {
			continue
		}
		if frame.RetCode != 0 {
			return protocolError
		}
		switch *frame.Cmd {
		case 0:
			if err = write(ctx, ws, websocket.MessageText, []byte(`{"ver":"2","cmd":10000}`)); err != nil {
				return err
			}
		case 10100:
			var connected struct{ Sid string }
			if ready || json.Unmarshal(frame.Bdy, &connected) != nil || connected.Sid == "" {
				return protocolError
			}
			ready = true
			report("CONNECTED", "")
		case 94005, 94006:
			return protocolError
		case 93101, 93102, 94008:
			if ready {
				chzzkWebEvents(room, cid, *frame.Cmd, frame.Bdy, emit)
			}
		}
	}
}

type czBadge struct{ Title, Name, BadgeName string }
type czProfile struct {
	UserIDHash, Nickname, UserRoleCode string
	Title                              struct{ Name string }
	VerifiedMark                       bool
	Badges, ActivityBadges             []czBadge
}

func (p czProfile) tags() string {
	var labels []string
	add := func(label string) {
		if label != "" && len(labels) < 12 {
			labels = append(labels, label)
		}
	}
	if p.UserRoleCode != "common_user" {
		add(p.UserRoleCode)
	}
	if p.VerifiedMark {
		add("✓")
	}
	add(p.Title.Name)
	for _, set := range [][]czBadge{p.Badges, p.ActivityBadges} {
		for _, b := range set {
			add(firstNonempty(b.Title, b.Name, b.BadgeName))
		}
	}
	return strings.Join(labels, " · ")
}
func firstNonempty(items ...string) string {
	for _, item := range items {
		if item != "" {
			return item
		}
	}
	return ""
}

// Preserve the names for text display even when no image is eligible.
func czEmotes(raw json.RawMessage) string {
	var emotes map[string]json.RawMessage
	if json.Unmarshal(raw, &emotes) != nil || len(emotes) > 128 {
		return ""
	}
	names := make([]string, 0, len(emotes))
	for name := range emotes {
		if len(name) <= 80 {
			names = append(names, name)
		}
	}
	sort.Strings(names)
	return strings.Join(names, ", ")
}

var czToken = regexp.MustCompile(`\{:[a-zA-Z0-9_가-힣]{1,64}:\}`)

// Only a literal {:name:} and its own entry in the message's emoji map
// can create a candidate. Image loading is a separate operator action.
func czBindIcons(e *chat.Event, raw json.RawMessage) {
	if e.Emotes == "" || !strings.Contains(e.Text, "{:") || len(e.Text) > 4096 || len(raw) > 64<<10 {
		return
	}
	var values map[string]json.RawMessage
	if json.Unmarshal(raw, &values) != nil || len(values) > 128 {
		return
	}
	offset, prev := 0, 0
	for _, at := range czToken.FindAllStringIndex(e.Text, -1) {
		code := e.Text[at[0]:at[1]]
		var rawURL string
		if json.Unmarshal(values[code[2:len(code)-2]], &rawURL) != nil {
			continue
		}
		file := czicon.File(e.RoomID, code, rawURL)
		if file == "" {
			continue
		}
		prefix := e.Text[:at[0]]
		if strings.Contains(prefix[strings.LastIndexAny(prefix, " \n\t\r")+1:], "://") {
			continue
		}
		for _, r := range e.Text[prev:at[0]] {
			offset += utf16.RuneLen(r)
		}
		prev = at[0]
		e.Platform = "chzzk"
		e.AddIconAt(code, file, offset)
		if e.Icons != nil && len(*e.Icons) >= 8 {
			return
		}
	}
}
func czUnpack(raw json.RawMessage, v any) bool {
	raw = bytes.TrimSpace(raw)
	if len(raw) == 0 || bytes.Equal(raw, []byte("null")) {
		return true
	}
	if raw[0] == '"' {
		var text string
		if json.Unmarshal(raw, &text) != nil {
			return false
		}
		if text == "" {
			return true
		}
		raw = []byte(text)
	}
	return json.Unmarshal(raw, v) == nil
}
func czEventID(cid, user string, stamp int64) string {
	if user == "" || stamp <= 0 {
		return ""
	}
	sum := sha256.Sum256([]byte(cid + "\x00" + user + "\x00" + strconv.FormatInt(stamp, 10)))
	return "chzzk:" + hex.EncodeToString(sum[:16])
}
func czSubscription(e *chat.Event, tier string, level, months int) {
	e.Kind = "subscription"
	if e.Text == "" {
		e.Text = "订阅了频道"
	}
	if tier == "" && level > 0 {
		tier = fmt.Sprintf("Tier %d", level)
	}
	e.SourceUnits = tier
	if months > 0 {
		e.SourceUnits = strings.TrimSpace(tier + " × " + strconv.Itoa(months) + " 个月")
	}
}
func czDonation(e *chat.Event, amount json.Number) bool {
	n, err := amount.Int64()
	if err != nil || n <= 0 {
		return false
	}
	e.Kind = "gift"
	e.Amount = &chat.Money{Currency: "KRW", Decimal: strconv.FormatInt(n, 10)}
	return true
}
func chzzkWebEvents(room, cid string, cmd int, body []byte, emit Emit) {
	if cmd == 94008 {
		var d struct {
			ChannelID, UserID, BlindUserID string
			MessageTime                    int64
		}
		if json.Unmarshal(body, &d) != nil || (d.ChannelID != "" && d.ChannelID != cid) {
			return
		}
		if target := czEventID(cid, firstNonempty(d.UserID, d.BlindUserID), d.MessageTime); target != "" {
			emit(chat.Event{RoomID: room, Kind: "deletion", RelatedID: target, Text: "消息已撤回"})
		}
		return
	}
	var messages []json.RawMessage
	if json.Unmarshal(body, &messages) != nil {
		var data struct{ MessageList []json.RawMessage }
		if json.Unmarshal(body, &data) != nil {
			return
		}
		messages = data.MessageList
	}
	if len(messages) > 1000 {
		return
	}
	for _, raw := range messages {
		if e, ok := czWebMessage(room, cid, raw); ok {
			emit(e)
		}
	}
}

func czWebMessage(room, cid string, raw []byte) (chat.Event, bool) {
	var d struct {
		Cid, Uid, UserIDHash, Msg, Content, MsgStatusType, MessageStatusType string
		MsgTypeCode, MessageTypeCode                                         json.Number
		MsgTime, MessageTime                                                 json.Number
		Profile, Extras                                                      json.RawMessage
	}
	if json.Unmarshal(raw, &d) != nil || d.Cid != "" && d.Cid != cid {
		return chat.Event{}, false
	}
	var p czProfile
	profileOK := czUnpack(d.Profile, &p)
	when, _ := d.MsgTime.Int64()
	if when == 0 {
		when, _ = d.MessageTime.Int64()
	}
	user := firstNonempty(p.UserIDHash, d.Uid, d.UserIDHash)
	status := firstNonempty(d.MsgStatusType, d.MessageStatusType)
	// Hidden messages may carry redacted profile or donation fields.
	// Only the original identity and timestamp are needed for removal.
	if status == "HIDDEN" || status == "BLIND" || status == "DELETED" {
		id := czEventID(cid, user, when)
		return chat.Event{RoomID: room, Kind: "deletion", RelatedID: id, Text: "消息已撤回"}, id != ""
	}
	if !profileOK || status != "" && status != "NORMAL" {
		return chat.Event{}, false
	}
	var x struct {
		IsAnonymous                      bool
		PayType                          string
		PayAmount                        json.Number
		Nickname, DonationType, TierName string
		Month, TierNo                    int
		Emojis                           json.RawMessage
	}
	if !czUnpack(d.Extras, &x) {
		return chat.Event{}, false
	}
	if x.IsAnonymous {
		user = ""
	}
	id := czEventID(cid, user, when)
	e := chat.Event{RoomID: room, EventID: id, Kind: "text", AuthorID: user, Text: firstNonempty(d.Msg, d.Content), Emotes: czEmotes(x.Emojis)}
	if !x.IsAnonymous {
		e.AuthorName = firstNonempty(p.Nickname, x.Nickname)
		e.Badges = p.tags()
	}
	if when > 0 && when < 253402300800000 {
		e.PublishedAt = time.UnixMilli(when).UTC()
	}
	kind, _ := d.MsgTypeCode.Int64()
	if kind == 0 {
		kind, _ = d.MessageTypeCode.Int64()
	}
	switch kind {
	case 1, 2, 3, 4, 5:
		czBindIcons(&e, x.Emojis)
		return e, e.Text != "" || e.Emotes != ""
	case 10:
		if !czDonation(&e, x.PayAmount) {
			return chat.Event{}, false
		}
		e.SourceUnits = x.PayType
		czBindIcons(&e, x.Emojis)
	case 11:
		czSubscription(&e, x.TierName, x.TierNo, x.Month)
	default:
		return chat.Event{}, false
	}
	return e, true
}

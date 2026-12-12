package huya

import (
	"strconv"
	"strings"

	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/chat"
)

const (
	cmdPush         = 7
	cmdDeregistered = 9
	cmdUnverified   = 15
	cmdSubscribe    = 16
	cmdSubscribed   = 17
	cmdUnsubscribed = 19
	cmdHeartbeat    = 20
	cmdHeartbeatAck = 21
	cmdBatch        = 22
	chatNotice      = 1400
	giftNotice      = 6501
)

type broadcast struct {
	room      string // The authorized URL slug is the local room key.
	canonical int64
	presenter int64
	liveID    int64
}

// Only two outbound command shapes. A positive int64 is at most 19 digits,
// so all string and byte counts fit the one-byte Tars forms.
func (b broadcast) subscribe() []byte {
	id := strconv.FormatInt(b.presenter, 10)
	body := []byte{tList, tByte, 2}
	for _, prefix := range []string{"live:", "chat:"} {
		body = append(body, tStr8, byte(len(prefix)+len(id)))
		body = append(body, prefix+id...)
	}
	body = append(body, 0x10|tStr8, 0)
	return append([]byte{tByte, cmdSubscribe, 0x10 | tBytes, tByte, tByte, byte(len(body))}, body...)
}

func heartbeat() []byte { return []byte{tByte, cmdHeartbeat, 0x10 | tBytes, tByte, tZero} }

func command(raw []byte) (int64, fields) {
	frame := parse(raw)
	cmd, ok := frame.at(0).integer()
	if !ok {
		return 0, nil
	}
	switch cmd {
	case cmdPush, cmdBatch, cmdSubscribed:
		payload := frame.at(1)
		if payload.kind == tBytes {
			return cmd, parse(payload.raw)
		}
	}
	return cmd, nil
}

func (b broadcast) push(cmd int64, data fields, emit func(chat.Event)) {
	var group field
	switch cmd {
	case cmdPush:
		group = data.at(4)
	case cmdBatch:
		group = data.at(0)
	default:
		return
	}
	name, ok := group.str(40)
	if !group.missing() && !ok {
		return
	}
	pid := strconv.FormatInt(b.presenter, 10)
	grouped := name != ""
	if grouped && name != "live:"+pid && name != "chat:"+pid {
		return
	}
	if cmd == cmdPush {
		b.notice(data.at(1), data.at(2), data.at(5), grouped, emit)
		return
	}
	items := data.at(1)
	if items.kind != tList || len(items.children) > 256 {
		return
	}
	for _, item := range items.children {
		if item.kind != tStruct {
			continue
		}
		fs := item.children
		b.notice(fs.at(0), fs.at(1), fs.at(2), grouped, emit)
	}
}

// Never accept a contradictory presenter or group. Some older broadcasts
// omit one of them, in which case the other must identify this presenter.
func (b broadcast) matches(f field, grouped bool) bool {
	if f.missing() {
		return grouped
	}
	pid, ok := f.integer()
	return ok && (pid == b.presenter || pid == 0 && grouped)
}

func (b broadcast) notice(uri, body, messageID field, grouped bool, emit func(chat.Event)) {
	kind, ok := uri.integer()
	if !ok || body.kind != tBytes || (kind != chatNotice && kind != giftNotice) {
		return
	}
	data := parse(body.raw)
	e := chat.Event{RoomID: b.room}
	switch kind {
	case chatNotice:
		if !b.matches(data.at(11), grouped) {
			return
		}
		message, ok := data.at(3).str(8192)
		if !ok || strings.TrimSpace(message) == "" {
			return
		}
		e.Kind, e.Text = "text", strings.TrimSpace(message)
		if author := data.at(0); author.kind == tStruct {
			name, _ := author.children.at(2).str(512)
			e.AuthorName = strings.TrimSpace(name)
			if v, ok := author.children.at(5).integer(); ok && v > 0 && v <= 255 {
				e.Badges = "贵族 Lv." + strconv.FormatInt(v, 10)
			}
		}
	case giftNotice:
		if !b.matches(data.at(3), grouped) || !b.matches(data.at(25), true) {
			return
		}
		if room := data.at(24); !room.missing() {
			id, valid := room.integer()
			if !valid || id != 0 && id != b.canonical {
				return
			}
		}
		item, validItem := data.at(0).integer()
		count, validCount := data.at(2).integer()
		if !validItem || item <= 0 || !validCount || count <= 0 || count > 1<<31-1 {
			return
		}
		// Avoid exposing payment identifiers or identifying a masked sender.
		name, _ := data.at(20).str(256)
		e.Kind, e.Text = "gift", strings.TrimSpace(name)
		if e.Text == "" {
			e.Text = "礼物 #" + strconv.FormatInt(item, 10)
		}
		e.SourceUnits = "× " + strconv.FormatInt(count, 10)
	}
	if id, ok := messageID.integer(); ok && id > 0 {
		e.EventID = "huya:" + strconv.FormatInt(id, 10)
	}
	emit(e)
}

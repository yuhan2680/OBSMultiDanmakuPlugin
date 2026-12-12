package extra

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/coder/websocket"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/chat"
)

// The six-digit length in the SOOP header counts UTF-8 bytes, not runes.
func soopPacket(kind int, body string) []byte {
	return []byte(fmt.Sprintf("\x1b\t%04d%06d00%s", kind, len(body), body))
}

func soopFrames(data []byte, visit func(int, []string) error) error {
	if len(data) == 0 {
		return protocolError
	}
	for i := 0; len(data) != 0; i++ {
		if i >= 128 || len(data) < 14 || data[0] != 0x1b || data[1] != '\t' {
			return protocolError
		}
		for _, c := range data[2:12] {
			if c < '0' || c > '9' {
				return protocolError
			}
		}
		if data[12] != '0' || data[13] != '0' {
			return errSoopAccess
		}
		kind, _ := strconv.Atoi(string(data[2:6]))
		n, _ := strconv.Atoi(string(data[6:12]))
		if n > len(data)-14 {
			return protocolError
		}
		body := data[14 : 14+n]
		data = data[14+n:]
		switch kind {
		case 1, 2, 5, 7, 11, 16, 18, 65, 87, 88, 91, 93, 105, 108, 109:
		default:
			// Includes potentially huge viewer lists and private notices.
			continue
		}
		if len(body) == 0 || body[0] != '\f' || bytes.Count(body, []byte{'\f'}) > 256 || !utf8.Valid(body) {
			return protocolError
		}
		if err := visit(kind, strings.Split(string(body), "\f")); err != nil {
			return err
		}
	}
	return nil
}

func soopFailed(fields []string) bool {
	for _, field := range fields {
		var status struct{ Error json.RawMessage }
		if strings.HasPrefix(field, "{") && json.Unmarshal([]byte(field), &status) == nil &&
			len(status.Error) > 0 && string(status.Error) != "null" {
			return true
		}
	}
	return false
}

// SOOP's upgrade service times out with Go's canonical "Sec-Websocket-Key".
// Preserve RFC 6455 spelling only for this upgrade, including on the wire.
type soopUpgrade struct{ base http.RoundTripper }

func (u soopUpgrade) RoundTrip(req *http.Request) (*http.Response, error) {
	next := req.Clone(req.Context())
	for _, suffix := range []string{"Key", "Version", "Protocol", "Extensions"} {
		key := "Sec-Websocket-" + suffix
		if values, ok := next.Header[key]; ok {
			delete(next.Header, key)
			next.Header["Sec-WebSocket-"+suffix] = values
		}
	}
	base := u.base
	if base == nil {
		base = http.DefaultTransport
	}
	return base.RoundTrip(next)
}

func (r soopRoom) session(parent context.Context, heartbeat time.Duration, emit Emit, report Report) error {
	start, stop := context.WithTimeout(parent, 12*time.Second)
	socketClient := *client
	socketClient.Transport = soopUpgrade{client.Transport}
	ws, resp, err := websocket.Dial(start, r.address, &websocket.DialOptions{
		HTTPClient:   &socketClient,
		HTTPHeader:   http.Header{"Origin": []string{soopOrigin}},
		Subprotocols: []string{"chat"},
	})
	stop()
	if err != nil {
		if resp != nil && resp.StatusCode >= 400 && resp.StatusCode < 500 {
			return errSoopAccess
		}
		return errors.New("无法连接 SOOP 聊天室")
	}
	defer ws.CloseNow()
	ws.SetReadLimit(2 << 20)
	ctx, cancel := context.WithCancelCause(parent)
	var workers sync.WaitGroup
	defer func() { cancel(nil); workers.Wait() }()
	send := func(kind int, body string) error {
		if err := write(ctx, ws, websocket.MessageBinary, soopPacket(kind, body)); err != nil {
			return errors.New("SOOP 聊天连接写入失败")
		}
		return nil
	}
	if err = send(1, "\f\f\f16\f"); err != nil {
		return err
	}
	login, ready := false, false
	deadline := time.Now().Add(15 * time.Second)
	for {
		timeout := 2*heartbeat + 15*time.Second
		if !ready {
			timeout = time.Until(deadline)
		}
		raw, err := read(ctx, ws, timeout)
		if err != nil {
			if cause := context.Cause(ctx); cause != nil {
				return cause
			}
			return errors.New("SOOP 聊天连接中断或超时")
		}
		err = soopFrames(raw, func(kind int, f []string) error {
			switch kind {
			case 1, 16:
				if login || (kind == 16 && r.ticket == "") || soopFailed(f) {
					return errSoopAccess
				}
				login = true
				join := "\f" + r.chatNo + "\f"
				if r.ticket != "" {
					join += r.ticket + "\f5\f\f\f"
				} else {
					join += "\f\f\f\f"
				}
				return send(2, join)
			case 2, 65:
				if !login || ready || (kind == 65 && r.ticket == "") || soopFailed(f) ||
					len(f) < 3 || f[1] != r.chatNo || f[2] != r.channel {
					return errSoopAccess
				}
				ready = true
				report("CONNECTED", "")
				workers.Go(func() {
					tick := time.NewTicker(heartbeat)
					defer tick.Stop()
					for {
						select {
						case <-ctx.Done():
							return
						case <-tick.C:
							if err := send(0, "\f"); err != nil {
								cancel(err)
								return
							}
						}
					}
				})
			case 11:
				return errSoopAccess
			case 7, 88:
				if kind == 88 || len(f) > 1 && f[1] == "0" {
					return chat.ErrEnded
				}
			default:
				if ready {
					if event, ok := r.event(kind, f); ok {
						emit(event)
					}
				}
			}
			return nil
		})
		if err != nil {
			return err
		}
	}
}

func (r soopRoom) event(kind int, f []string) (chat.Event, bool) {
	field := func(i int) string {
		if i >= len(f) {
			return ""
		}
		return strings.TrimSpace(f[i])
	}
	positive := func(i int) int {
		value := field(i)
		n, err := strconv.ParseUint(value, 10, 31)
		if err != nil {
			return 0
		}
		return int(n)
	}
	e := chat.Event{RoomID: r.room, Kind: "text"}
	switch kind {
	case 5:
		e.Text, e.AuthorID, e.AuthorName = field(1), field(2), field(6)
	case 18, 105, 87:
		to, amount := 1, 4
		unit := "별풍선"
		e.Kind, e.Text = "gift", "送出星气球"
		if kind == 105 {
			to, amount, e.Text = 2, 5, "送出视频星气球"
		} else if kind == 87 {
			to, amount, e.Text, unit = 2, 10, "送出广告气球", "애드벌룬"
		}
		n := positive(amount)
		if field(to) != r.channel || n == 0 {
			return chat.Event{}, false
		}
		e.AuthorID, e.AuthorName = field(to+1), field(to+2)
		e.SourceUnits = fmt.Sprintf("%s × %d", unit, n)
	case 91, 93:
		if field(1) != r.channel || positive(4) == 0 {
			return chat.Event{}, false
		}
		e.AuthorID, e.AuthorName = field(2), field(3)
		czSubscription(&e, "", positive(8), positive(4))
	case 108:
		if field(1) == "" || positive(7) == 0 {
			return chat.Event{}, false
		}
		e.AuthorID, e.AuthorName = field(3), field(4)
		e.Kind, e.Text = "subscription", "赠送订阅"
		e.SourceUnits = fmt.Sprintf("구독권 × %d", positive(7))
	case 109:
		if field(3) == "" || len(field(3)) > 128 {
			return chat.Event{}, false
		}
		e.AuthorID, e.AuthorName = field(6), field(7)
		e.Text, e.Emotes = "[OGQ]", "OGQ "+field(3)
	default:
		return chat.Event{}, false
	}
	return e, e.AuthorID != "" && e.AuthorName != "" && e.Text != ""
}

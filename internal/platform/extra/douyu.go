package extra

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/binary"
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

const douyuEndpoint = "wss://danmuproxy.douyu.com:8506/"

var douyuHTTP = func() *http.Client {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	// The public barrage gateway currently negotiates TLS 1.2 with static
	// RSA and AES-256-GCM. Limit this compatibility setting to the dedicated
	// Douyu transport. TLS 1.3 and certificate/hostname checks stay enabled.
	transport.TLSClientConfig = &tls.Config{
		MinVersion: tls.VersionTLS12,
		CipherSuites: []uint16{
			tls.TLS_ECDHE_ECDSA_WITH_AES_128_GCM_SHA256, tls.TLS_ECDHE_RSA_WITH_AES_128_GCM_SHA256,
			tls.TLS_ECDHE_ECDSA_WITH_AES_256_GCM_SHA384, tls.TLS_ECDHE_RSA_WITH_AES_256_GCM_SHA384,
			tls.TLS_ECDHE_ECDSA_WITH_CHACHA20_POLY1305_SHA256, tls.TLS_ECDHE_RSA_WITH_CHACHA20_POLY1305_SHA256,
			tls.TLS_RSA_WITH_AES_256_GCM_SHA384,
		},
	}
	dedicated := *client
	dedicated.Transport = transport
	return &dedicated
}()

// Douyu joins the public barrage group as a read-only guest. All outbound
// packet bodies consist of fixed protocol commands and a canonical room ID.
func Douyu(ctx context.Context, c chat.Config, emit Emit, report Report) error {
	return douyuSession(ctx, douyuEndpoint, c.Room, 45*time.Second, emit, report)
}

func douyuSession(ctx context.Context, endpoint, room string, heartbeat time.Duration, emit Emit, report Report) error {
	id, err := strconv.ParseUint(room, 10, 63)
	if err != nil || id == 0 {
		return fmt.Errorf("请填写斗鱼直播间的数字房间号：%w", chat.ErrAction)
	}
	room = strconv.FormatUint(id, 10)
	ws, err := dialWithClient(ctx, douyuHTTP, endpoint, "https://www.douyu.com")
	if err != nil {
		return err
	}
	defer ws.CloseNow()
	active, cancel := context.WithCancelCause(ctx)
	var workers sync.WaitGroup
	defer func() { cancel(nil); workers.Wait() }()
	send := func(body string) error {
		if err := write(active, ws, websocket.MessageBinary, douyuPacket(689, body)); err != nil {
			return errors.New("斗鱼弹幕连接写入失败")
		}
		return nil
	}
	if err := send("type@=loginreq/roomid@=" + room + "/"); err != nil {
		return err
	}
	loggedIn := false
	loginDeadline := time.Now().Add(12 * time.Second)
	for {
		deadline := loginDeadline
		if loggedIn {
			deadline = time.Now().Add(2*heartbeat + 10*time.Second)
		}
		readCtx, stop := context.WithDeadline(active, deadline)
		kind, data, err := ws.Read(readCtx)
		stop()
		if err != nil {
			if cause := context.Cause(active); cause != nil {
				return cause
			}
			return errors.New("斗鱼弹幕连接中断或超时")
		}
		if kind != websocket.MessageBinary {
			return protocolError
		}
		err = readDouyuPackets(data, 690, func(fields map[string]string) error {
			switch fields["type"] {
			case "error":
				return fmt.Errorf("斗鱼拒绝了本次弹幕连接，请核对房间及平台访问条件：%w", chat.ErrAction)
			case "loginres":
				if loggedIn {
					return protocolError
				}
				if rid := fields["roomid"]; rid != "" && rid != room {
					return protocolError
				}
				if err := send("type@=joingroup/rid@=" + room + "/gid@=-9999/"); err != nil {
					return err
				}
				if err := send("type@=mrkl/"); err != nil {
					return err
				}
				loggedIn = true
				report("CONNECTED", "")
				workers.Add(1)
				go func() {
					defer workers.Done()
					t := time.NewTicker(heartbeat)
					defer t.Stop()
					for {
						select {
						case <-active.Done():
							return
						case <-t.C:
							if err := send("type@=mrkl/"); err != nil {
								cancel(err)
								return
							}
						}
					}
				}()
			default:
				if loggedIn {
					return douyuEvent(room, fields, emit)
				}
			}
			return nil
		})
		if err != nil {
			return err
		}
	}
}

func douyuPacket(kind uint16, body string) []byte {
	packet := make([]byte, 12+len(body)+1)
	size := uint32(len(packet) - 4)
	binary.LittleEndian.PutUint32(packet[:4], size)
	binary.LittleEndian.PutUint32(packet[4:8], size)
	binary.LittleEndian.PutUint16(packet[8:10], kind)
	copy(packet[12:], body)
	return packet
}

func readDouyuPackets(data []byte, kind uint16, visit func(map[string]string) error) error {
	if len(data) == 0 {
		return protocolError
	}
	for n := 0; len(data) > 0; n++ {
		if len(data) < 13 || n >= 1024 {
			return protocolError
		}
		size := binary.LittleEndian.Uint32(data[:4])
		if size < 9 || size > 256<<10 || size > uint32(len(data)-4) || size != binary.LittleEndian.Uint32(data[4:8]) || binary.LittleEndian.Uint16(data[8:10]) != kind || data[10] != 0 || data[11] != 0 {
			return protocolError
		}
		body := data[12 : 4+size]
		data = data[4+size:]
		if body[len(body)-1] != 0 || !utf8.Valid(body) || bytes.IndexByte(body[:len(body)-1], 0) >= 0 {
			return protocolError
		}
		fields, err := douyuFields(string(body[:len(body)-1]))
		if err != nil {
			return err
		}
		if err := visit(fields); err != nil {
			return err
		}
	}
	return nil
}

var douyuEscape = strings.NewReplacer("@A", "@", "@S", "/")

func douyuFields(body string) (map[string]string, error) {
	fields := make(map[string]string)
	for pair := range strings.SplitSeq(strings.TrimSuffix(body, "/"), "/") {
		key, value, ok := strings.Cut(pair, "@=")
		if !ok || key == "" || len(key) > 64 || len(fields) >= 256 {
			return nil, protocolError
		}
		if _, duplicate := fields[key]; duplicate {
			return nil, protocolError
		}
		fields[key] = douyuEscape.Replace(value)
	}
	return fields, nil
}

func douyuEvent(room string, m map[string]string, emit Emit) error {
	if rid := m["rid"]; rid != "" && rid != room {
		return nil
	}
	e := chat.Event{Platform: "douyu", RoomID: room, AuthorID: m["uid"], AuthorName: m["nn"], ReceivedAt: time.Now().UTC()}
	switch m["type"] {
	case "chatmsg":
		e.Kind, e.Text, e.EventID = "text", m["txt"], m["cid"]
		if badge := m["bnn"]; badge != "" {
			e.Badges = badge
			if lv, err := strconv.ParseUint(m["bl"], 10, 16); err == nil && lv > 0 {
				e.Badges += " " + strconv.FormatUint(lv, 10) + "级"
			}
		}
	case "dgb":
		count := m["gfcnt"]
		if count == "" {
			count = "1"
		}
		n, err := strconv.ParseUint(count, 10, 32)
		if err != nil || n == 0 || m["gfid"] == "" {
			return nil
		}
		e.Kind, e.Text = "gift", "礼物 #"+m["gfid"]
		e.SourceUnits = strconv.FormatUint(n, 10) + " 个"
	case "spbc":
		// Some site-wide broadcasts concern a different receiving room.
		if m["drid"] != room || m["gn"] == "" {
			return nil
		}
		e.Kind, e.AuthorName, e.Text = "gift_notice", m["sn"], m["gn"]
		if n, err := strconv.ParseUint(m["gc"], 10, 32); err == nil && n > 0 {
			e.SourceUnits = strconv.FormatUint(n, 10) + " 个"
		}
	case "bc_buy_deserve":
		e.Kind, e.Text = "membership", "赠送酬勤"
		if user := m["sui"]; user != "" {
			fields, err := douyuFields(user)
			if err == nil {
				e.AuthorName, e.AuthorID = fields["nick"], fields["id"]
			}
		}
		if n, err := strconv.ParseUint(m["cnt"], 10, 32); err == nil && n > 0 {
			e.SourceUnits = strconv.FormatUint(n, 10) + " 份"
		}
	case "uenter":
		e.Kind, e.Text = "join", "进入直播间"
	case "rss":
		switch m["ss"] {
		case "0":
			return chat.ErrEnded
		case "1":
			e.Kind, e.Text = "stream_start", "直播已开始"
		default:
			return nil
		}
	default:
		return nil
	}
	if e.Text != "" {
		emit(e)
	}
	return nil
}

package extra

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/coder/websocket"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/chat"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/platform/gifticon"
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
	if err := checkDouyuRoom(ctx, c.Room); err != nil {
		return err
	}
	return douyuSession(ctx, douyuEndpoint, c.Room, 45*time.Second, emit, report, douyuGifts, douyuProps)
}

// Login at the barrage gateway alone doesn't establish that the requested
// room is live or available to a guest. Recheck on every connection. Never
// follow a room URL supplied by the metadata or silently join a different ID.
func checkDouyuRoom(ctx context.Context, id string) error {
	if !douyuID(id) || len(id) > 13 {
		return fmt.Errorf("请填写斗鱼直播间的数字房间号：%w", chat.ErrAction)
	}
	var data struct {
		Room struct {
			ID       json.Number `json:"room_id"`
			Status   int         `json:"show_status"`
			Password *int        `json:"is_password"`
			Locked   *bool       `json:"pwd"`
			AgeLimit *bool       `json:"chat_age_limit"`
			Category struct {
				Limit *int `json:"limit_type"`
			} `json:"cate_limit"`
		} `json:"room"`
	}
	if err := request(ctx, "https://www.douyu.com/betard/"+id, nil, &data); err != nil {
		return err
	}
	r := data.Room
	if r.ID.String() != id || r.Password == nil || r.Locked == nil || r.AgeLimit == nil || r.Category.Limit == nil {
		return protocolError
	}
	if *r.Password != 0 || *r.Locked || *r.AgeLimit || *r.Category.Limit != 0 {
		return fmt.Errorf("该斗鱼房间有访问限制，请在平台网页核对：%w", chat.ErrAction)
	}
	switch r.Status {
	case 1:
		return nil
	case 2:
		return chat.ErrWaiting
	default:
		return protocolError
	}
}

type douyuGift struct {
	ID        json.Number
	Name      string
	chatPic   string
	PriceInfo struct {
		Price     json.Number
		PriceType string
	}
}

type douyuCatalog map[string]douyuGift

// Public room catalog. A network error, malformed entry, or an early gift
// must not stop the chat socket or cause us to guess the item's identity.
func douyuGifts(ctx context.Context, room string) douyuCatalog {
	var result struct {
		Error *int
		Data  struct{ GiftList []json.RawMessage }
	}
	if !douyuID(room) {
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	if request(ctx, "https://gift.douyucdn.cn/api/gift/v3/web/list?rid="+room, nil, &result) != nil ||
		result.Error == nil || *result.Error != 0 || len(result.Data.GiftList) > 4096 {
		return nil
	}
	catalog := make(douyuCatalog, len(result.Data.GiftList))
	for _, raw := range result.Data.GiftList {
		var g douyuGift
		if json.Unmarshal(raw, &g) != nil {
			continue
		}
		id := g.ID.String()
		g.Name = strings.TrimSpace(g.Name)
		if !douyuID(id) || !douyuName(g.Name) {
			continue
		}
		// Optional artwork must not prevent a valid name and price from
		// being shown. Accept only the room catalog's small chat image.
		var art struct {
			PicURLPrefix string
			BasicInfo    struct{ ChatPic string }
		}
		if json.Unmarshal(raw, &art) == nil {
			g.chatPic = gifticon.Douyu(art.PicURLPrefix, art.BasicInfo.ChatPic)
		}
		if old, exists := catalog[id]; exists && old != g {
			if old.Name != g.Name || old.PriceInfo != g.PriceInfo {
				return nil
			}
			g.chatPic = ""
		}
		catalog[id] = g
	}
	return catalog
}

func douyuName(s string) bool {
	return s != "" && len(s) <= 160 && strings.IndexFunc(s, unicode.IsControl) < 0
}

const douyuPropsURL = "https://webconf.douyucdn.cn/resource/common/prop_gift_list/prop_gift_config.json"

type douyuPropCache struct {
	until time.Time
	props douyuCatalog
}

var cachedProps atomic.Pointer[douyuPropCache]

// The cross-room public prop list complements the room-specific paid gifts.
// Cache only display names and validated artwork paths for reconnects.
// A JSONP wrapper is data: only accept the known callback and a single JSON value.
func douyuProps(ctx context.Context, _ string) douyuCatalog {
	if entry := cachedProps.Load(); entry != nil && time.Now().Before(entry.until) {
		return entry.props
	}
	ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	var props douyuCatalog
	err := requestWithDecoder(ctx, douyuPropsURL, nil, func(raw []byte) error {
		props = decodeDouyuProps(raw)
		if len(props) == 0 {
			return protocolError
		}
		return nil
	})
	if err != nil {
		return nil
	}
	cachedProps.Store(&douyuPropCache{time.Now().Add(time.Hour), props})
	return props
}

func decodeDouyuProps(raw []byte) douyuCatalog {
	raw, ok := bytes.CutPrefix(bytes.TrimSpace(raw), []byte("DYConfigCallback("))
	if !ok {
		return nil
	}
	raw, ok = bytes.CutSuffix(raw, []byte(");"))
	var envelope struct {
		Error    *int
		Callback string
		Data     map[string]struct {
			Name string
			CImg json.RawMessage
		}
	}
	if !ok || json.Unmarshal(raw, &envelope) != nil || envelope.Error == nil || *envelope.Error != 0 || envelope.Callback != "propGiftConfig" || len(envelope.Data) > 8192 {
		return nil
	}
	props := make(douyuCatalog, len(envelope.Data))
	for id, p := range envelope.Data {
		if name := strings.TrimSpace(p.Name); douyuID(id) && douyuName(name) {
			g := douyuGift{ID: json.Number(id), Name: name}
			var picture string
			if len(p.CImg) <= 160 && json.Unmarshal(p.CImg, &picture) == nil {
				g.chatPic = gifticon.DouyuProp(picture)
			}
			props[id] = g
		}
	}
	return props
}

type douyuLoader func(context.Context, string) douyuCatalog

type douyuUpdate struct {
	primary bool
	items   douyuCatalog
}

func (gifts douyuCatalog) merge(update douyuUpdate) {
	for id, g := range update.items {
		if _, ok := gifts[id]; !ok || update.primary {
			gifts[id] = g
		}
	}
}

func douyuID(value string) bool {
	n, err := strconv.ParseUint(value, 10, 63)
	return err == nil && n > 0 && strconv.FormatUint(n, 10) == value
}

func douyuSession(ctx context.Context, endpoint, room string, heartbeat time.Duration, emit Emit, report Report, catalogs ...douyuLoader) error {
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
	gifts := make(douyuCatalog)
	loaded := make(chan douyuUpdate, len(catalogs))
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
				for i, load := range catalogs {
					workers.Add(1)
					go func() {
						defer workers.Done()
						loaded <- douyuUpdate{primary: i == 0, items: load(active, room)}
					}()
				}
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
					for len(loaded) > 0 {
						gifts.merge(<-loaded)
					}
					return gifts.event(room, fields, emit)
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

func (gifts douyuCatalog) event(room string, m map[string]string, emit Emit) error {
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
		if err != nil || n == 0 || !douyuID(m["gfid"]) {
			return nil
		}
		e.Kind, e.Text = "gift", "礼物 #"+m["gfid"]
		e.SourceUnits = strconv.FormatUint(n, 10) + " 个"
		if hits, err := strconv.ParseUint(m["hits"], 10, 32); err == nil && hits > 1 {
			e.SourceUnits += fmt.Sprintf(" · %d 连击", hits)
		}
		if g, ok := gifts[m["gfid"]]; ok {
			e.Text = "送出 " + g.Name
			if g.chatPic != "" && gifticon.ValidCaption(e.Text) {
				e.AddIcon(e.Text, g.chatPic)
			}
			// Catalog price in the provider's raw denomination. It isn't a
			// transaction amount. Combo counters are cumulative, not invoices.
			unit := g.PriceInfo.PriceType
			if price, err := g.PriceInfo.Price.Int64(); err == nil && price > 0 && (unit == "YUCHI" || unit == "YUWAN") {
				e.SourceUnits += fmt.Sprintf(" · 标价 %d %s/个", price, unit)
			}
		}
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

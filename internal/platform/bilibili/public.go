package bilibili

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/chat"
)

const roomAPI = "https://api.live.bilibili.com"
const accountURL = "https://api.bilibili.com/x/web-interface/nav"

var webPermission = fmt.Errorf("房间 Web 接入与开播查询需要哔哩哔哩对本客户端的书面许可，请在设置中确认：%w", chat.ErrAction)

func publicClient() *http.Client {
	return &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
}

// Only contact the configured Bilibili service. All room data is untrusted;
// neither credentials nor raw endpoint or response text belong in UI errors.
type webCookies struct{ session, device string }

type webAccess struct {
	endpoint, token string
	cookies         webCookies
}

func readWebAccess(c chat.Config) (webAccess, error) {
	var a webAccess
	for _, field := range []struct {
		name string
		dest *string
	}{
		{"webEndpoint", &a.endpoint}, {"webToken", &a.token}, {"sessdata", &a.cookies.session}, {"buvid3", &a.cookies.device},
	} {
		if c.OptionalSecret != nil {
			value, err := c.OptionalSecret(field.name)
			if err != nil {
				return webAccess{}, fmt.Errorf("无法读取已配置的哔哩哔哩凭据 %s，请解锁凭据库、重新填写或清除旧凭据：%w", field.name, chat.ErrAction)
			}
			*field.dest = value
		} else if c.Secret != nil {
			*field.dest = c.Secret(field.name)
		}
	}
	for _, value := range []string{a.cookies.session, a.cookies.device} {
		if value == "" {
			continue
		}
		// RFC 6265 cookie-octet values only; never accept a whole Cookie header.
		if len(value) > 4096 || strings.ContainsAny(value, ",;\"\\") || (&http.Cookie{Name: "v", Value: value}).Valid() != nil || strings.Contains(value, " ") {
			return webAccess{}, fmt.Errorf("请分别填写主播本人有效的单个 Cookie 值：%w", chat.ErrAction)
		}
	}
	if (a.endpoint != "" || a.token != "") && (!webSocketAllowed(a.endpoint) || a.token == "") {
		return webAccess{}, fmt.Errorf("请配对填写获准的哔哩哔哩房间节点与短期令牌：%w", chat.ErrAction)
	}
	return a, nil
}

func roomGET(ctx context.Context, client *http.Client, address string, cookies webCookies, out any) error {
	deadline, done := context.WithTimeout(ctx, 8*time.Second)
	defer done()
	req, err := http.NewRequestWithContext(deadline, http.MethodGet, address, nil)
	if err != nil {
		return errFrame
	}
	if cookies != (webCookies{}) {
		account := req.URL.Scheme == "https" && req.URL.Host == "api.bilibili.com" && req.URL.Path == "/x/web-interface/nav"
		discovery := req.URL.Scheme == "https" && req.URL.Host == "api.live.bilibili.com" && req.URL.Path == "/xlive/web-room/v1/index/getDanmuInfo"
		if !account && !discovery {
			return fmt.Errorf("当前地址不能接收直播间 Cookie：%w", chat.ErrAction)
		}
		if cookies.session != "" {
			req.AddCookie(&http.Cookie{Name: "SESSDATA", Value: cookies.session})
		}
		if cookies.device != "" {
			req.AddCookie(&http.Cookie{Name: "buvid3", Value: cookies.device})
		}
	}
	resp, err := client.Do(req)
	if err != nil {
		return errors.New("哔哩哔哩公开房间服务连接失败")
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 500 {
		return errors.New("哔哩哔哩房间服务暂不可用")
	}
	if resp.StatusCode != 200 {
		return fmt.Errorf("哔哩哔哩未允许当前公开房间请求（HTTP %d），请在平台核对接入权限：%w", resp.StatusCode, chat.ErrAction)
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxWire+1))
	var reply struct {
		Code *int
		Data json.RawMessage
	}
	if err != nil || len(raw) > maxWire || json.Unmarshal(raw, &reply) != nil || reply.Code == nil {
		return errFrame
	}
	// The nav service returns account status -101 for a guest, including
	// its guest navigation metadata. Never downgrade a configured login.
	guestNav := address == accountURL && cookies.session == "" && *reply.Code == -101
	if *reply.Code != 0 && !guestNav {
		return fmt.Errorf("公开接口拒绝了房间请求（%d），请核对房间号与平台许可：%w", *reply.Code, chat.ErrAction)
	}
	if json.Unmarshal(reply.Data, out) != nil {
		return errFrame
	}
	return nil
}

type roomState struct {
	ID        int64 `json:"room_id"`
	Owner     int64 `json:"uid"`
	Live      int   `json:"live_status"`
	Locked    bool  `json:"is_locked"`
	Hidden    bool  `json:"is_hidden"`
	Encrypted bool  `json:"encrypted"`
}

func readRoom(ctx context.Context, client *http.Client, base, room string) (roomState, error) {
	id, err := strconv.ParseInt(room, 10, 64)
	if err != nil || id <= 0 {
		return roomState{}, fmt.Errorf("请填写自己的哔哩哔哩直播间数字房间号：%w", chat.ErrAction)
	}
	var r roomState
	err = roomGET(ctx, client, base+"/room/v1/Room/room_init?id="+strconv.FormatInt(id, 10), webCookies{}, &r)
	if err == nil && (r.ID <= 0 || r.Locked || r.Hidden || r.Encrypted) {
		err = fmt.Errorf("无法读取该公开直播间，请检查房间访问权限：%w", chat.ErrAction)
	}
	return r, err
}

// IsLive is an opt-in public metadata lookup. Account-gated rooms or service
// denial stop polling. A returning true value does not authorize chat access.
func IsLive(ctx context.Context, c chat.Config) (bool, error) {
	if !c.DirectReadApproved {
		return false, webPermission
	}
	if _, err := readWebAccess(c); err != nil {
		return false, err
	}
	r, err := readRoom(ctx, publicClient(), roomAPI, c.Room)
	return r.Live == 1, err
}
func webSocketAllowed(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil || !allowedSocket(raw) || u.Path != "/sub" || u.RawQuery != "" || u.ForceQuery {
		return false
	}
	if port := u.Port(); port != "" {
		n, err := strconv.ParseUint(port, 10, 16)
		if err != nil || n == 0 {
			return false
		}
	}
	return strings.HasSuffix(strings.ToLower(u.Hostname()), ".chat.bilibili.com")
}
func RunPublic(ctx context.Context, c chat.Config, emit func(chat.Event), state func(string, string)) error {
	return publicSession(ctx, c, publicClient(), roomAPI, emit, state)
}
func publicSession(ctx context.Context, c chat.Config, client *http.Client, base string, emit func(chat.Event), state func(string, string)) error {
	if !c.DirectReadApproved {
		return webPermission
	}
	id, err := strconv.ParseInt(c.Room, 10, 64)
	if err != nil || id <= 0 {
		return fmt.Errorf("请填写自有主播房间号：%w", chat.ErrAction)
	}
	access, err := readWebAccess(c)
	if err != nil {
		return err
	}
	cookies, token := access.cookies, access.token
	var links []string
	manual := access.endpoint != ""
	if manual {
		links = []string{access.endpoint}
	}
	var uid int64
	var account navigation
	if !manual || cookies != (webCookies{}) {
		room, err := readRoom(ctx, client, base, c.Room)
		if err != nil {
			return err
		}
		id = room.ID
		if room.Live != 1 {
			return fmt.Errorf("公开直播间尚未开播：%w", chat.ErrWaiting)
		}
		if !manual || cookies.session != "" {
			if err := roomGET(ctx, client, accountURL, cookies, &account); err != nil {
				return err
			}
		}
		if cookies.session != "" {
			if !account.LoggedIn || account.ID <= 0 {
				return fmt.Errorf("主播网页会话已失效，请重新提供本人的登录凭据：%w", chat.ErrAction)
			}
			if room.Owner != account.ID {
				return fmt.Errorf("登录账号与配置的主播房间不匹配：%w", chat.ErrAction)
			}
			uid = account.ID
		}
	}
	if !manual {
		var reply struct {
			Token string
			Hosts []struct {
				Host string
				Port int `json:"wss_port"`
			} `json:"host_list"`
		}
		query, err := account.discovery(id, time.Now())
		if err != nil {
			return err
		}
		err = roomGET(ctx, client, base+query, cookies, &reply)
		if err != nil {
			return err
		}
		token = reply.Token
		for _, h := range reply.Hosts {
			if h.Port < 1 || h.Port > 65535 || strings.ContainsAny(h.Host, "/:@?#%\\") {
				continue
			}
			link := "wss://" + net.JoinHostPort(h.Host, strconv.Itoa(h.Port)) + "/sub"
			if webSocketAllowed(link) {
				links = append(links, link)
			}
			if len(links) == 4 {
				break
			}
		}
		if token == "" || len(links) == 0 {
			return fmt.Errorf("平台未授予可用的弹幕令牌或安全节点，请核对授权：%w", chat.ErrAction)
		}
	}
	if len(token) > 8192 {
		return fmt.Errorf("弹幕连接令牌过长：%w", chat.ErrAction)
	}
	auth, _ := json.Marshal(struct {
		UID      int64  `json:"uid"`
		RoomID   int64  `json:"roomid"`
		Proto    int    `json:"protover"`
		Platform string `json:"platform"`
		Type     int    `json:"type"`
		Key      string `json:"key"`
		Buvid    string `json:"buvid,omitempty"`
	}{uid, id, 3, "web", 2, token, cookies.device})
	s := session{api: api{client: client}, wsBeat: 30 * time.Second, deadAfter: 75 * time.Second}
	return s.receive(ctx, links, auth, func(raw []byte) error { return webEvent(raw, strconv.FormatInt(id, 10), emit) }, state)
}

func webEvent(raw []byte, room string, emit func(chat.Event)) error {
	var envelope struct{ Cmd string }
	if json.Unmarshal(raw, &envelope) != nil {
		return errFrame
	}
	cmd, _, _ := strings.Cut(envelope.Cmd, ":")
	switch cmd {
	case "DANMU_MSG", "SEND_GIFT", "SEND_GIFT_V2", "SUPER_CHAT_MESSAGE", "SUPER_CHAT_MESSAGE_DELETE", "GUARD_BUY", "LIKE_INFO_V3_CLICK", "INTERACT_WORD", "INTERACT_WORD_V2", "LIVE", "PREPARING":
	default:
		return nil
	}
	var m struct {
		Info   []json.RawMessage
		RoomID json.Number `json:"roomid"`
		Room   json.Number `json:"room_id"`
		Data   struct {
			RoomID json.Number `json:"roomid"`
			ID     json.Number
			IDs    []json.Number
			UID    json.Number
			Uname  string
			Msg    string `json:"message"`
			User   struct {
				Uname   string
				Guard   int         `json:"guard_level"`
				Mystery mysteryFlag `json:"is_mystery"`
			} `json:"user_info"`
			Mystery   mysteryFlag     `json:"is_mystery"`
			Sender    webViewer       `json:"sender_uinfo"`
			Viewer    webViewer       `json:"uinfo"`
			Blind     json.RawMessage `json:"blind_gift"`
			Batch     json.RawMessage `json:"batch_combo_send"`
			Gift      string          `json:"giftName"`
			GiftInfo  json.RawMessage `json:"gift_info"`
			Num       int64
			CoinType  string `json:"coin_type"`
			Total     int64  `json:"total_coin"`
			Guard     int    `json:"guard_level"`
			UserName  string `json:"username"`
			Price     int64
			Time      int64           `json:"start_time"`
			Timestamp int64           `json:"timestamp"`
			PB        string          `json:"pb"`
			Type      int32           `json:"msg_type"`
			LikeText  string          `json:"like_text"`
			Likes     int64           `json:"like_count"`
			TID       json.RawMessage `json:"tid"`
			Medal     struct {
				Name  string `json:"medal_name"`
				Level int    `json:"medal_level"`
			} `json:"medal_info"`
			Room json.Number `json:"room_id"`
		}
	}
	if json.Unmarshal(raw, &m) != nil {
		return errFrame
	}
	d := m.Data
	for _, scope := range []json.Number{m.RoomID, m.Room, d.RoomID, d.Room} {
		if scope != "" && scope.String() != room {
			return nil
		}
	}
	mystery := d.Mystery || d.Sender.Base.Mystery || d.Viewer.Base.Mystery || d.User.Mystery
	e := chat.Event{Platform: "bilibili", RoomID: room, AuthorName: d.Uname, AuthorID: d.UID.String(), ReceivedAt: time.Now().UTC()}
	e.Badges = medal(d.Medal.Name, d.Medal.Level)
	e.PublishedAt = webStamp(d.Time)
	if e.PublishedAt.IsZero() {
		e.PublishedAt = webStamp(d.Timestamp)
	}

	switch cmd {
	case "DANMU_MSG":
		if len(m.Info) < 3 || json.Unmarshal(m.Info[1], &e.Text) != nil {
			return errFrame
		}
		var who []json.RawMessage
		if json.Unmarshal(m.Info[2], &who) != nil || len(who) < 2 || json.Unmarshal(who[1], &e.AuthorName) != nil {
			return errFrame
		}
		var uid json.Number
		if json.Unmarshal(who[0], &uid) == nil {
			e.AuthorID = uid.String()
		}
		var admin int
		if len(who) > 2 && json.Unmarshal(who[2], &admin) == nil && admin == 1 {
			e.Badges = "房管"
		}
		hasMedal := false
		if len(m.Info) > 3 {
			var fields []json.RawMessage
			var name string
			var level int
			if json.Unmarshal(m.Info[3], &fields) == nil && len(fields) >= 2 && json.Unmarshal(fields[0], &level) == nil && json.Unmarshal(fields[1], &name) == nil {
				label := medal(name, level)
				hasMedal = label != ""
				e.Badges = joinBadges(e.Badges, label)
			}
		}
		var meta []json.RawMessage
		var stamp int64
		if json.Unmarshal(m.Info[0], &meta) == nil && len(meta) > 4 && json.Unmarshal(meta[4], &stamp) == nil {
			e.PublishedAt = webStamp(stamp)
		}
		webDanmaku(&e, meta, hasMedal)
		e.Kind = "text"
	case "SEND_GIFT":
		if d.Gift == "" {
			return nil
		}
		addGuard(&e, d.Guard)
		if mystery {
			privateViewer(&e)
		}
		var batch struct {
			Count int64       `json:"batch_combo_num"`
			Gift  string      `json:"gift_name"`
			UID   json.Number `json:"uid"`
		}
		if webObject(d.Batch, &batch) && batch.Count > 1 && batch.Count >= d.Num && batch.Gift == d.Gift && d.UID != "" && d.UID == batch.UID {
			e.SourceUnits = "连击 ×" + strconv.FormatInt(batch.Count, 10)
		}
		var blind struct {
			ID   json.Number `json:"original_gift_id"`
			Name string      `json:"original_gift_name"`
		}
		if webObject(d.Blind, &blind) {
			if n, err := blind.ID.Int64(); err == nil && n > 0 {
				d.Gift = blindGift(d.Gift, blind.Name)
			}
		}
		var transaction string
		if json.Unmarshal(d.TID, &transaction) != nil {
			var number json.Number
			if json.Unmarshal(d.TID, &number) == nil {
				transaction = number.String()
			}
		}
		var material struct {
			Basic string `json:"img_basic"`
		}
		if len(d.GiftInfo) > 16<<10 || !webObject(d.GiftInfo, &material) {
			material.Basic = ""
		}
		publishGift(e, d.Gift, d.Num, d.Total, d.CoinType, transaction, material.Basic, emit)
		return nil
	case "SEND_GIFT_V2", "INTERACT_WORD_V2":
		return webProtoEvent(cmd, d.PB, e, bool(mystery), emit)
	case "INTERACT_WORD":
		e.Kind, e.Text = interaction(d.Type)
	case "LIKE_INFO_V3_CLICK":
		e.Kind, e.Text = "like", d.LikeText
		if e.Text == "" {
			e.Text = "点赞"
		}
		if d.Likes > 0 {
			e.SourceUnits = strconv.FormatInt(d.Likes, 10) + " 次"
		}
	case "SUPER_CHAT_MESSAGE":
		e.Kind = "super_chat"
		e.AuthorName = d.User.Uname
		addGuard(&e, d.User.Guard)
		e.Text = d.Msg
		if d.ID != "" {
			e.EventID = "sc:" + d.ID.String()
		}
		if d.Price > 0 {
			e.Amount = &chat.Money{Decimal: strconv.FormatInt(d.Price, 10), Currency: "CNY"}
		}
	case "SUPER_CHAT_MESSAGE_DELETE":
		for _, id := range d.IDs[:min(256, len(d.IDs))] {
			if n, err := id.Int64(); err == nil && n > 0 {
				emit(chat.Event{Platform: "bilibili", RoomID: room, Kind: "deletion", RelatedID: "sc:" + id.String(), Text: "醒目留言已撤回"})
			}
		}
		return nil
	case "GUARD_BUY":
		e.Kind = "membership"
		e.AuthorName = d.UserName
		e.Text = guardName(d.Guard)
		if d.Num > 0 {
			e.SourceUnits = strconv.FormatInt(d.Num, 10) + " 份"
		}
		if d.Price > 0 {
			e.SourceUnits = joinBadges(e.SourceUnits, "标价 "+strconv.FormatInt(d.Price, 10)+" 金瓜子")
		}
	case "LIVE":
		e.Kind = "stream_start"
		e.Text = "直播已开始"
	case "PREPARING":
		return fmt.Errorf("哔哩哔哩直播已结束：%w", chat.ErrEnded)
	default:
		return nil
	}
	if mystery {
		privateViewer(&e)
	}
	if e.Text != "" {
		emit(e)
	}
	return nil
}

func webStamp(stamp int64) time.Time {
	switch {
	case stamp <= 0:
		return time.Time{}
	case stamp <= 253402300799:
		return time.Unix(stamp, 0).UTC()
	case stamp < 253402300800000:
		return time.UnixMilli(stamp).UTC()
	default:
		return time.Time{}
	}
}

func guardName(level int) string {
	switch level {
	case 1:
		return "总督"
	case 2:
		return "提督"
	case 3:
		return "舰长"
	default:
		return "大航海"
	}
}

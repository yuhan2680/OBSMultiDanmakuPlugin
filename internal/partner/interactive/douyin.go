package interactive

import (
	"crypto/md5" // Required by the Douyin live data callback specification.
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/chat"
)

// https://developer.open-douyin.com/docs/resource/zh-CN/interaction/develop/server/live-room-scope/data-open/data-open-desc
func douyinSignature(kind, nonce, room, stamp string, body []byte, secret string) string {
	hash := md5.New()
	fmt.Fprintf(hash, "x-msg-type=%s&x-nonce-str=%s&x-roomid=%s&x-timestamp=%s", kind, nonce, room, stamp)
	hash.Write(body)
	hash.Write([]byte(secret))
	return base64.StdEncoding.EncodeToString(hash.Sum(nil))
}

type douyinEvent struct {
	ID        string `json:"msg_id"`
	Nickname  string `json:"nickname"`
	Timestamp int64  `json:"timestamp"`
	Content   string `json:"content"`
	Likes     int64  `json:"like_num"`
	Count     int64  `json:"gift_num"`
	Value     *int64 `json:"gift_value"`
	Level     int    `json:"fansclub_level"`
	Reason    int    `json:"fansclub_reason_type"`
	Test      bool   `json:"test"`
}

func (s *Server) douyin(r *http.Request, b []byte, now time.Time) ([]chat.Event, int) {
	kind, room := header(r, "X-Msg-Type"), header(r, "X-Roomid")
	stamp, nonce := header(r, "X-Timestamp"), header(r, "X-Nonce-Str")
	when, err := strconv.ParseInt(stamp, 10, 64)
	if err != nil || room != s.cfg.RoomID || kind == "" || nonce == "" || strings.Contains(kind+nonce, "&") || !fresh(time.UnixMilli(when), now) || !equal(header(r, "X-Signature"), douyinSignature(kind, nonce, room, stamp, b, s.cfg.Secret)) {
		return nil, 401
	}
	var rows []douyinEvent
	if json.Unmarshal(b, &rows) != nil || rows == nil || len(rows) > 512 {
		return nil, 400
	}
	var out []chat.Event
	for _, d := range rows {
		if d.Test || !valid(d.ID, 128) {
			continue
		}
		at := time.UnixMilli(when)
		if d.Timestamp > 0 {
			// The platform specifies milliseconds but has also published examples
			// with Unix seconds. The signed delivery time above is always in ms.
			if d.Timestamp < 10_000_000_000 {
				at = time.Unix(d.Timestamp, 0)
			} else {
				at = time.UnixMilli(d.Timestamp)
			}
		}
		e := chat.Event{EventID: "dy/" + kind + "/" + d.ID, PublishedAt: at, AuthorName: d.Nickname}
		switch kind {
		case "live_comment":
			if strings.TrimSpace(d.Content) == "" {
				continue
			}
			e.Kind, e.Text = "text", d.Content
		case "live_gift":
			if d.Count < 1 || d.Value != nil && *d.Value < 0 {
				continue
			}
			e.Kind, e.Text, e.SourceUnits = "gift", "送出礼物", fmt.Sprintf("× %d", d.Count)
			if d.Value != nil {
				e.Amount = &chat.Money{Decimal: strconv.FormatInt(*d.Value, 10), Currency: "分"}
			}
		case "live_like":
			if d.Likes <= 0 {
				continue
			}
			e.Kind, e.Text, e.SourceUnits = "like", "点赞", fmt.Sprintf("× %d", d.Likes)
		case "live_fansclub":
			if d.Level < 1 || d.Reason != 1 && d.Reason != 2 {
				continue
			}
			e.Kind, e.Text, e.Badges = "membership", "粉丝团升级", fmt.Sprintf("粉丝团 Lv.%d", d.Level)
			if d.Reason == 2 {
				e.Text = "加入粉丝团"
			}
		default:
			continue
		}
		out = append(out, e)
	}
	return out, 200
}

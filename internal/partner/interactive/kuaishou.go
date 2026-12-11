package interactive

import (
	"crypto/md5" // Required by the Kuaishou push signature specification.
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/chat"
)

// Kuaishou's callback signature covers the original UTF-8 request body,
// not a sorted query or re-encoded JSON. The latter is used for outbound APIs.
// https://open.kuaishou.com/docs/develop/server/epay/appendix.html
func kwaiSignature(b []byte, key string) string {
	h := md5.New()
	h.Write(b)
	h.Write([]byte(key))
	return hex.EncodeToString(h.Sum(nil))
}

// https://open.kuaishou.com/miniPlayDocs/technologyrelated/Affiliatedability/basicability/localdevelopment.html
type kwaiPush struct {
	Event     string
	App       string `json:"app_id"`
	Timestamp int64
	Data      struct {
		ID      string `json:"unique_message_id"`
		Host    string `json:"author_open_id"`
		Room    string `json:"room_code"`
		Kind    string `json:"push_type"`
		Payload []struct {
			Content            string
			GiftName           string
			GiftCount          int64
			GiftTotalPrice     *int64
			Count              int64
			NobleType          int
			TradeType          int
			SuperFansGroupType int
			OpenType           int
			UserInfo           struct{ UserID, UserName string }
		}
	}
}

func (s *Server) kuaishou(r *http.Request, b []byte, now time.Time) ([]chat.Event, int) {
	if !equal(header(r, "Kwaisign"), kwaiSignature(b, s.cfg.Secret)) {
		return nil, 401
	}
	var p kwaiPush
	if json.Unmarshal(b, &p) != nil || len(p.Data.Payload) > 512 {
		return nil, 400
	}
	d := p.Data
	at := time.UnixMilli(p.Timestamp)
	if !fresh(at, now) || p.App != s.cfg.AppID || d.Host != s.cfg.HostID || d.Room != s.cfg.RoomID {
		return nil, 403
	}
	if p.Event != "LIVE_INTERACTION_DATA" || strings.HasPrefix(d.ID, "stress_") {
		return nil, 200
	}
	if !valid(d.ID, 128) || d.Payload == nil {
		return nil, 400
	}
	var out []chat.Event
	for i, v := range d.Payload {
		if strings.HasPrefix(v.UserInfo.UserID, "stress_") {
			continue
		}
		e := chat.Event{PublishedAt: at, EventID: fmt.Sprintf("ks/%s/%d", d.ID, i), AuthorName: v.UserInfo.UserName}
		switch d.Kind {
		case "liveComment":
			if strings.TrimSpace(v.Content) == "" {
				continue
			}
			e.Kind, e.Text = "text", v.Content
		case "giftSend":
			if v.GiftCount <= 0 || v.GiftTotalPrice != nil && *v.GiftTotalPrice < 0 {
				continue
			}
			e.Kind, e.Text, e.SourceUnits = "gift", strings.TrimSpace(v.GiftName), fmt.Sprintf("× %d", v.GiftCount)
			if e.Text == "" {
				e.Text = "送出礼物"
			}
			if v.GiftTotalPrice != nil {
				e.Amount = &chat.Money{Decimal: strconv.FormatInt(*v.GiftTotalPrice, 10), Currency: "快币"}
			}
		case "liveLike":
			// The public examples use this type for two payload shapes. Only
			// recognize paid membership when both documented fields are present.
			if v.SuperFansGroupType > 0 && v.OpenType > 0 {
				e.Kind, e.Text = "membership", "开通或续费超粉团"
				if v.SuperFansGroupType == 1 {
					e.Badges = "金粉团"
				} else if v.SuperFansGroupType == 2 {
					e.Badges = "钻粉团"
				}
			} else if v.Count > 0 {
				e.Kind, e.Text, e.SourceUnits = "like", "点赞", fmt.Sprintf("× %d", v.Count)
			} else {
				continue
			}
		case "follow":
			e.Kind, e.Text = "follow", "关注了主播"
		case "share":
			e.Kind, e.Text = "share", "分享了直播间"
		case "fansGroupJoin":
			e.Kind, e.Text = "membership", "加入粉丝团"
		case "noble":
			if v.NobleType <= 0 || v.TradeType <= 0 {
				continue
			}
			e.Kind, e.Text = "membership", "开通或续费贵族"
			if v.TradeType == 4 {
				e.Text = "试用贵族"
			}
			e.Badges = map[int]string{10: "骑士", 20: "伯爵", 30: "国王"}[v.NobleType]
		default:
			continue
		}
		out = append(out, e)
	}
	return out, 200
}

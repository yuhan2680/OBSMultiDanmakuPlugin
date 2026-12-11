package bilibili

import (
	"encoding/base64"
	"strconv"

	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/chat"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/platform/bilibili/webpb"
	"google.golang.org/protobuf/proto"
)

func medal(name string, level int) string {
	if name == "" || level <= 0 {
		return ""
	}
	return name + " " + strconv.Itoa(level) + "级"
}
func joinBadges(a, b string) string {
	if a == "" {
		return b
	}
	if b == "" {
		return a
	}
	return a + " · " + b
}
func interaction(kind int32) (string, string) {
	switch kind {
	case 1:
		return "join", "进入直播间"
	case 2:
		return "follow", "关注了主播"
	case 3:
		return "share", "分享了直播间"
	case 4:
		return "follow", "特别关注了主播"
	case 5:
		return "follow", "与主播互相关注"
	case 6:
		return "like", "点赞"
	default:
		return "", ""
	}
}

func publishGift(e chat.Event, name string, count, total int64, coin, transaction string, emit func(chat.Event)) {
	if name == "" || count <= 0 {
		return
	}
	e.Kind = "gift"
	e.Text = name + " ×" + strconv.FormatInt(count, 10)
	if (coin == "gold" || coin == "silver") && total > 0 {
		e.SourceUnits = strconv.FormatInt(total, 10) + " " + coin
	}
	if transaction != "" && transaction != "0" {
		e.EventID = "gift:" + transaction
	}
	emit(e)
}

func webProtoEvent(cmd, encoded string, e chat.Event, emit func(chat.Event)) error {
	if encoded == "" || len(encoded) > 128<<10 {
		return errFrame
	}
	data, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return errFrame
	}
	dec := proto.UnmarshalOptions{DiscardUnknown: true, RecursionLimit: 12}
	switch cmd {
	case "INTERACT_WORD_V2":
		var user webpb.Interaction
		if err := dec.Unmarshal(data, &user); err != nil {
			return errFrame
		}
		e.Kind, e.Text = interaction(user.Type)
		if e.Text != "" {
			if user.Uid > 0 {
				e.AuthorID = strconv.FormatInt(user.Uid, 10)
			}
			e.AuthorName = user.Name
			e.PublishedAt = webStamp(user.Timestamp)
			emit(e)
		}
	case "SEND_GIFT_V2":
		var batch webpb.GiftBatch
		if err := dec.Unmarshal(data, &batch); err != nil || len(batch.Gifts) > 256 {
			return errFrame
		}
		e.AuthorName = batch.Name
		if batch.Uid > 0 {
			e.AuthorID = strconv.FormatInt(batch.Uid, 10)
		}
		if batch.GuardLevel >= 1 && batch.GuardLevel <= 3 {
			e.Badges = guardName(int(batch.GuardLevel))
		}
		for _, g := range batch.Gifts {
			e.PublishedAt = webStamp(g.Timestamp)
			publishGift(e, g.Name, g.Count, g.Total, g.Coin, g.Transaction, emit)
		}
	}
	return nil
}

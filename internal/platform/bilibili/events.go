package bilibili

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"strconv"
	"strings"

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

// Keep a stable, namespaced key for replays and both gift encodings.
// Neither payment transaction references nor combo IDs belong in exports.
func biliKey(kind string, parts ...string) string {
	h := sha256.New()
	for _, s := range parts {
		h.Write([]byte(strconv.Itoa(len(s)) + ":" + s))
	}
	return kind + ":" + hex.EncodeToString(h.Sum(nil)[:16])
}

func privateViewer(e *chat.Event) {
	e.AuthorName, e.AuthorID, e.Badges = "匿名", "", ""
}

func addGuard(e *chat.Event, level int) {
	if level >= 1 && level <= 3 {
		e.Badges = joinBadges(e.Badges, guardName(level))
	}
}

func blindGift(name, original string) string {
	if label := strings.TrimSpace(original); label != "" && label != name && len(label) <= 256 {
		return label + " · " + name
	}
	return "盲盒 · " + name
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

func publishGift(e chat.Event, name string, count, total int64, coin, transaction, artwork string, emit func(chat.Event)) {
	if name == "" || count <= 0 {
		return
	}
	e.Kind = "gift"
	e.Text = name + " ×" + strconv.FormatInt(count, 10)
	noteGift(&e, name, artwork)
	if (coin == "gold" || coin == "silver") && total > 0 {
		e.SourceUnits = joinBadges(e.SourceUnits, strconv.FormatInt(total, 10)+" "+coin)
	}
	if transaction = strings.TrimSpace(transaction); transaction != "" && transaction != "0" {
		e.EventID = biliKey("gift", transaction)
	}
	emit(e)
}

func webProtoEvent(cmd, encoded string, e chat.Event, mystery bool, emit func(chat.Event)) error {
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
		if user.RoomId != 0 && strconv.FormatInt(user.RoomId, 10) != e.RoomID {
			return nil
		}
		e.Kind, e.Text = interaction(user.Type)
		if e.Text != "" {
			if user.Uid > 0 {
				e.AuthorID = strconv.FormatInt(user.Uid, 10)
			}
			e.AuthorName = user.Name
			e.Badges = medal(user.FansMedal.GetName(), int(user.FansMedal.GetLevel()))
			addGuard(&e, int(user.Viewer.GetGuard().GetLevel()))
			if mystery || user.IsMystery || user.Viewer.GetBase().GetIsMystery() {
				privateViewer(&e)
			}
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
		e.Badges = medal(batch.Medal.GetName(), int(batch.Medal.GetLevel()))
		guard := batch.GuardLevel
		if guard == 0 {
			guard = batch.Sender.GetGuard().GetLevel()
		}
		addGuard(&e, int(guard))
		if mystery || batch.Sender.GetBase().GetIsMystery() {
			privateViewer(&e)
		}
		for _, g := range batch.Gifts {
			e.PublishedAt = webStamp(g.Timestamp)
			name := g.Name
			if name != "" && batch.BlindGift.GetOriginalId() > 0 {
				name = blindGift(name, batch.BlindGift.GetOriginalName())
			}
			var material webpb.GiftMaterial
			if len(g.GiftInfo) > 16<<10 || dec.Unmarshal(g.GiftInfo, &material) != nil {
				material.ImgBasic = ""
			}
			publishGift(e, name, g.Count, g.Total, g.Coin, g.Transaction, material.ImgBasic, emit)
		}
	}
	return nil
}

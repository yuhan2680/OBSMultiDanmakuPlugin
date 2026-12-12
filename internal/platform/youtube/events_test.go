package youtube

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	yt "google.golang.org/api/youtube/v3"
	"google.golang.org/protobuf/encoding/protojson"

	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/chat"
	pb "github.com/yuhan2680/OBSMultiDanmakuPlugin/proto/youtube"
)

// Exercise the actual generated REST and gRPC schemas with the same
// public fields. A fallback between transports must not alter the event.
func readOfficialFixture(t *testing.T, grpc bool, raw, restType, streamType string, emit func(chat.Event)) {
	t.Helper()
	if grpc {
		raw = strings.NewReplacer("TYPE", streamType, `"permanent"`, `"PERMANENT"`, `"temporary"`, `"TEMPORARY"`).Replace(raw)
		var item pb.LiveChatMessage
		if err := protojson.Unmarshal([]byte(raw), &item); err != nil {
			t.Fatal(err)
		}
		if grpcItem(&item, "video", "room", emit) {
			t.Fatal("unexpected end")
		}
		return
	}
	var item yt.LiveChatMessage
	if err := json.Unmarshal([]byte(strings.ReplaceAll(raw, "TYPE", restType)), &item); err != nil {
		t.Fatal(err)
	}
	if restItem(&item, "video", "room", emit) {
		t.Fatal("unexpected end")
	}
}

func TestYouTubeRichEventsBothTransports(t *testing.T) {
	const frame = `{"id":"1","authorDetails":{"isVerified":true,"isChatOwner":true,"isChatModerator":true,"isChatSponsor":true,"displayName":"A"},"snippet":{"type":"TYPE","liveChatId":"room","authorChannelId":"channel",%s}}`
	for _, tt := range []struct{ rest, stream, details, kind, text, units, related string }{
		{"textMessageEvent", "TEXT_MESSAGE_EVENT", `"textMessageDetails":{"messageText":"ok"}`, "text", "ok", "", ""},
		{"superStickerEvent", "SUPER_STICKER_EVENT", `"superStickerDetails":{"currency":"CAD","amountMicros":"5000001","superStickerMetadata":{"altText":"A waving bird"}}`, "super_sticker", "A waving bird", "", ""},
		{"superChatEvent", "SUPER_CHAT_EVENT", `"superChatDetails":{"amountDisplayString":"£5","userComment":"hi!"}`, "super_chat", "hi!", "£5", ""},
		{"newSponsorEvent", "NEW_SPONSOR_EVENT", `"newSponsorDetails":{"memberLevelName":"blue","isUpgrade":true}`, "membership", "频道会员活动", "会员升级 · blue", ""},
		{"memberMilestoneChatEvent", "MEMBER_MILESTONE_CHAT_EVENT", `"memberMilestoneChatDetails":{"memberLevelName":"A","memberMonth":6,"userComment":"谢谢"}`, "membership", "谢谢", "会员里程碑 · A · 6 个月", ""},
		{"membershipGiftingEvent", "MEMBERSHIP_GIFTING_EVENT", `"membershipGiftingDetails":{"giftMembershipsCount":7,"giftMembershipsLevelName":"Blue"}`, "membership", "频道会员活动", "赠送会员 · Blue · 7 份", ""},
		{"giftMembershipReceivedEvent", "GIFT_MEMBERSHIP_RECEIVED_EVENT", `"giftMembershipReceivedDetails":{"memberLevelName":"Blue","associatedMembershipGiftingMessageId":"parent"}`, "membership", "频道会员活动", "获赠会员 · Blue", "parent"},
		{"giftEvent", "GIFT_EVENT", `"giftDetails":{"giftName":"flower","jewelsAmount":80,"comboCount":3,"altText":"fallback"}`, "gift", "flower", "80 Jewels · 连击 ×3", ""},
		{"giftEvent", "GIFT_EVENT", `"giftDetails":{"altText":"balloon","jewelsAmount":0}`, "gift", "balloon", "", ""},
	} {
		t.Run(tt.rest, func(t *testing.T) {
			for _, grpc := range []bool{false, true} {
				var got []chat.Event
				readOfficialFixture(t, grpc, fmt.Sprintf(frame, tt.details), tt.rest, tt.stream, func(e chat.Event) { got = append(got, e) })
				if len(got) != 1 {
					t.Fatal("event count", len(got))
				}
				e := got[0]
				if e.AuthorID != "channel" || e.AuthorName != "A" || e.Kind != tt.kind || e.Text != tt.text || e.SourceUnits != tt.units || e.Badges != "主播 · 房管 · 会员 · 已验证" || e.RelatedID != tt.related {
					t.Fatalf("grpc=%t: %#v", grpc, e)
				}
				if e.Kind == "super_sticker" {
					if e.Amount == nil || *e.Amount != (chat.Money{Decimal: "5.000001", Currency: "CAD"}) {
						t.Fatal(e.Amount)
					}
				} else if e.Amount != nil {
					t.Fatal("unknown value became money")
				}
			}
		})
	}
}

func TestYouTubeModerationBothTransports(t *testing.T) {
	const hide = `{"id":"action","authorDetails":{"channelId":"mod","displayName":"manager"},"snippet":{"type":"TYPE","authorChannelId":"mod","displayMessage":"not public","liveChatId":"room","publishedAt":"2026-01-02T03:04:05Z","userBannedDetails":{"banType":"permanent","bannedUserDetails":{"channelId":"target"}}}}`
	const removed = `{"id":"delete","snippet":{"type":"TYPE","authorChannelId":"target","liveChatId":"room","displayMessage":"hidden"}}`
	for _, grpc := range []bool{true, false} {
		b := chat.NewBuffer()
		emit := func(e chat.Event) { e.Protocol = "official"; b.Publish(e) }
		invalid := func(chat.Event) { t.Error("unexpected moderation action") }
		for _, bad := range []string{
			strings.Replace(hide, `"permanent"`, `"temporary"`, 1),
			strings.Replace(hide, `"banType":"permanent",`, "", 1),
			strings.Replace(hide, "target", "", 1),
			strings.Replace(hide, "room", "foreign", 1),
			strings.Replace(hide, "room", "", 1),
			strings.Replace(hide, "2026-01-02T03:04:05Z", "invalid", 1),
		} {
			readOfficialFixture(t, grpc, bad, "userBannedEvent", "USER_BANNED_EVENT", invalid)
		}
		for _, bad := range []string{strings.Replace(removed, "delete", "", 1), strings.Replace(removed, "room", "foreign", 1), strings.Replace(removed, "room", "", 1)} {
			readOfficialFixture(t, grpc, bad, "tombstone", "TOMBSTONE", invalid)
		}
		cut := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
		comment := chat.Event{Platform: "youtube", RoomID: "video", Protocol: "official", EventID: "old", AuthorID: "target", Kind: "text", Text: "earlier", PublishedAt: cut.Add(-time.Second)}
		b.Publish(comment)
		other := comment
		other.AuthorID, other.EventID = "mod", "moderator"
		b.Publish(other)
		other = comment
		other.Kind, other.EventID = "gift", "gift"
		b.Publish(other)
		other = comment
		other.PublishedAt, other.EventID = cut.Add(time.Second), "later"
		b.Publish(other)
		other = comment
		other.Protocol, other.EventID = "web", "other-source"
		b.Publish(other)
		other = comment
		other.AuthorID, other.EventID = "someone", "delete"
		b.Publish(other)
		readOfficialFixture(t, grpc, hide, "userBannedEvent", "USER_BANNED_EVENT", emit)
		readOfficialFixture(t, grpc, removed, "tombstone", "TOMBSTONE", emit)
		b.Publish(comment)
		b.Publish(other)
		rows, _, close := b.Subscribe()
		close()
		if len(rows) != 4 || rows[0].EventID != "moderator" || rows[1].EventID != "gift" || rows[2].EventID != "later" || rows[3].EventID != "other-source" {
			t.Fatalf("wrong scope grpc=%t %#v", grpc, rows)
		}
	}
}

func TestWebModerationAfterReconnect(t *testing.T) {
	b := chat.NewBuffer()
	old := chat.Event{Platform: "youtube", RoomID: "video", Protocol: "web", EventID: "msg", AuthorID: "matched", Text: "test", Kind: "text"}
	b.Publish(old)
	different := old
	different.EventID, different.AuthorID = "other", "not-matched"
	b.Publish(different)
	var action webAction
	if json.Unmarshal([]byte(`{"markChatItemsByAuthorAsDeletedAction":{"externalChannelId":"matched"}}`), &action) != nil {
		t.Fatal("bad fixture")
	}
	webChatAction("video", action, b.Publish)
	b.Publish(old)
	h, _, done := b.Subscribe()
	defer done()
	if len(h) != 1 || h[0].AuthorID != "not-matched" {
		t.Fatal("wrong moderation after reconnect", h)
	}
}

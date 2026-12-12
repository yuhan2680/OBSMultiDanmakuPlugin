package twitch

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/chat"
)

func noticeFixture(t *testing.T, subscription, fields string) chat.Event {
	t.Helper()
	in := fmt.Sprintf(`{"metadata":{"message_id":"delivery","subscription_type":%q},"payload":{"event":{
		"message_id":"message","broadcaster_user_id":"7","chatter_user_id":"private-id","chatter_user_name":"Ada",
		"badges":[{"set_id":"sub","id":"5"}],%s}}}`, subscription, fields)
	var m message
	if err := json.Unmarshal([]byte(in), &m); err != nil {
		t.Fatal(err)
	}
	e, ok := m.event(user{ID: "7", Login: "owner"})
	if !ok || e.RoomID != "owner" || e.EventID != "message" {
		t.Fatal("notification missing", e)
	}
	if _, ok = m.event(user{ID: "123", Login: "foreign"}); ok {
		t.Fatal("cross-channel delivery")
	}
	return e
}

func ircFixture(t *testing.T, cmd, tags string) chat.Event {
	t.Helper()
	m, ok := parseIRC("@id=message;user-id=private-id;display-name=Ada;badges=sub/5;" + tags + " :tmi.twitch.tv " + cmd + " #owner :hello")
	if !ok {
		t.Fatal("parse", cmd, tags)
	}
	if _, ok := m.event("other"); ok {
		t.Fatal("cross-room delivery")
	}
	e, ok := m.event("owner")
	if !ok || e.EventID != "message" || e.RoomID != "owner" {
		t.Fatal(e)
	}
	return e
}

func TestTwitchNoticesBothSources(t *testing.T) {
	for _, tt := range []struct {
		notice, details, tags, kind, units string
	}{
		{"resub", `{"sub_tier":"2000","cumulative_months":12,"streak_months":4}`, "msg-id=resub;msg-param-sub-plan=2000;msg-param-should-share-streak=1;msg-param-streak-months=4;msg-param-cumulative-months=12", "subscription", "Tier 2 · 累计 12 个月 · 连续 4 个月"},
		{"resub", `{"sub_tier":"1000","is_prime":true,"streak_months":null}`, "msg-id=resub;msg-param-sub-plan=Prime;msg-param-streak-months=99;msg-param-should-share-streak=0", "subscription", "Prime"},
		{"sub", `{"is_free_trial":true,"sub_tier":"1000"}`, "msg-id=sub;msg-param-is-free-trial=true;msg-param-sub-plan=1000", "subscription", "免费试用"},
		{"sub_gift", `{"duration_months":3,"cumulative_total":100,"sub_tier":"3000"}`, "msg-id=subgift;msg-param-gift-months=3;msg-param-months=99;msg-param-sub-plan=3000", "subscription", "Tier 3 · 赠订 3 个月"},
		{"shared_chat_community_sub_gift", `{"total":7,"cumulative_total":100,"sub_tier":"1000"}`, "msg-id=sharedchatnotice;source-msg-id=submysterygift;msg-param-mass-gift-count=7;msg-param-sender-count=100;msg-param-sub-plan=1000", "subscription", "Tier 1 · 赠订 7 份"},
		{"raid", `{"viewer_count":38}`, "msg-id=raid;msg-param-viewerCount=38", "raid", "38 人"},
		{"watch_streak", `{"streak_count":23}`, "msg-id=viewermilestone;msg-param-category=watch-streak;msg-param-value=23", "milestone", "连续 23 场"},
		{"modiversary", `{"months":11}`, "msg-id=modiversary;msg-param-months=11", "milestone", "担任房管 11 个月"},
		{"bits_badge_tier", `{"tier":5000}`, "msg-id=bitsbadgetier;msg-param-threshold=5000", "milestone", "徽章等级 5000 Bits"},
	} {
		t.Run(tt.notice, func(t *testing.T) {
			raw := fmt.Sprintf(`"notice_type":%q,%q:%s,"message":{"text":"hello"}`, tt.notice, tt.notice, tt.details)
			for _, e := range []chat.Event{noticeFixture(t, "channel.chat.notification", raw), ircFixture(t, "USERNOTICE", tt.tags)} {
				if e.SourceUnits != tt.units || e.Kind != tt.kind || e.Amount != nil || e.AuthorName != "Ada" || e.Text != "hello" ||
					strings.Contains(e.Badges, "Shared Chat") != strings.HasPrefix(tt.notice, "shared_chat_") {
					t.Fatal(e)
				}
			}
		})
	}
}

func TestTwitchAnonymousGiftsAndUpgrades(t *testing.T) {
	for _, e := range []chat.Event{
		noticeFixture(t, "channel.chat.notification", `"notice_type":"community_sub_gift","chatter_is_anonymous":true,"system_message":"Ada gave to private-id","community_sub_gift":{"total":3,"cumulative_total":500}`),
		ircFixture(t, "USERNOTICE", `msg-id=submysterygift;login=AnAnonymousGifter;msg-param-mass-gift-count=3;system-msg=Ada\sgave`),
		ircFixture(t, "USERNOTICE", `msg-id=anonsubmysterygift;msg-param-mass-gift-count=3;system-msg=Ada\sgave`),
	} {
		if e.Kind != "subscription" || e.AuthorName != "匿名" || e.AuthorID != "" || e.Badges != "" || e.SourceUnits != "赠订 3 份" || strings.Contains(e.Text, "Ada") || strings.Contains(e.Text, "private-id") {
			t.Fatal(e)
		}
	}
	for _, e := range []chat.Event{
		noticeFixture(t, "channel.chat.notification", `"notice_type":"gift_paid_upgrade","gift_paid_upgrade":{"gifter_is_anonymous":true,"gifter_user_name":"hidden"},"system_message":"hidden gave to Ada","message":{"text":"hello"}`),
		noticeFixture(t, "channel.chat.notification", `"notice_type":"resub","resub":{"gifter_is_anonymous":true,"streak_months":"bad"},"system_message":"hidden gave to Ada","message":{"text":"hello"}`),
		ircFixture(t, "USERNOTICE", `msg-id=anongiftpaidupgrade;system-msg=hidden\sgave\sto\sAda`),
	} {
		if e.AuthorName != "Ada" || e.AuthorID != "private-id" || e.Text != "hello" {
			t.Fatal("gifter anonymity wrongly handled", e)
		}
	}
	if _, ok := parseIRC("@msg-id=anonsubgift;msg-id=subgift :tmi.twitch.tv USERNOTICE #demo"); ok {
		t.Fatal("conflicting tags accepted")
	}
}

func TestTwitchCharityMoney(t *testing.T) {
	const official = `"notice_type":"charity_donation","charity_donation":{"charity_name":"Trees","amount":{"value":%s,"currency":%q%s}}`
	for _, tt := range []struct{ raw, code, places, decimal string }{
		{"1", "USD", "2", "0.01"}, {"1000", "USD", "2", "10.00"}, {"501", "JPY", "0", "501"},
		{"9007199254740993", "BHD", "3", "9007199254740.993"},
		{"10", "USD", "", ""}, {"10", "USD", "-1", ""}, {"2", "CNY", "12", ""}, {"1", "$", "2", ""}, {"0", "GBP", "2", ""},
	} {
		exponent := ""
		if tt.places != "" {
			exponent = `,"decimal_places":` + tt.places
		}
		event := noticeFixture(t, "channel.chat.notification", fmt.Sprintf(official, tt.raw, tt.code, exponent))
		irc := ircFixture(t, "USERNOTICE", fmt.Sprintf("msg-id=charitydonation;msg-param-charity-name=Trees;msg-param-donation-amount=%s;msg-param-donation-currency=%s;msg-param-exponent=%s", tt.raw, tt.code, tt.places))
		for _, e := range []chat.Event{irc, event} {
			if e.Kind != "charity" || e.SourceUnits != "Trees" {
				t.Fatal(e)
			}
			if tt.decimal == "" {
				if e.Amount != nil {
					t.Fatal("invented amount", *e.Amount)
				}
			} else if e.Amount == nil || e.Amount.Decimal != tt.decimal || e.Amount.Currency != tt.code {
				t.Fatal(e, tt)
			}
		}
	}
}

func TestTwitchRewardsAndPowerUps(t *testing.T) {
	for _, tt := range []struct{ event, irc, units string }{
		{`"message_type":"channel_points_highlighted"`, "msg-id=highlighted-message", "频道积分 · 高亮消息"},
		{`"message_type":"channel_points_sub_only"`, "msg-id=skip-subs-mode-message", "频道积分 · 订阅专属发言"},
		{`"message_type":"text","channel_points_custom_reward_id":"hidden"`, "custom-reward-id=hidden", "频道积分 · 自定义奖励"},
	} {
		for _, e := range []chat.Event{noticeFixture(t, "channel.chat.message", tt.event+`,"message":{"text":"hello"}`), ircFixture(t, "PRIVMSG", tt.irc)} {
			if e.Kind != "reward" || e.SourceUnits != tt.units || e.Text != "hello" {
				t.Fatal(e)
			}
		}
	}
	e := noticeFixture(t, "channel.chat.message", `"message_type":"power_ups_message_effect","message":{"text":"fx"}`)
	if e.Kind != "power_up" || e.SourceUnits != "消息特效" {
		t.Fatal(e)
	}
	e = noticeFixture(t, "channel.chat.message", `"message_type":"power_ups_gigantified_emote","message":{"text":"Kappa","fragments":[{"text":"Kappa","emote":{"id":"25"}}]}`)
	if e.Kind != "power_up" || e.Emotes != "Kappa (25)" {
		t.Fatal(e)
	}
	e = noticeFixture(t, "channel.chat.message", `"message_type":"channel_points_highlighted","cheer":{"bits":80},"message":{"text":"Cheer80"}`)
	if e.Kind != "cheer" || e.SourceUnits != "80 Bits" {
		t.Fatal(e)
	}
}

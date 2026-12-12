package twitch

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/chat"
)

// Only extract attributes of the selected notice. For shared chat the
// payload is in shared_chat_* rather than in the home channel object.
type noticeInfo struct {
	Plan        string        `json:"sub_tier"`
	Prime       bool          `json:"is_prime"`
	Trial       bool          `json:"is_free_trial"`
	Duration    int64         `json:"duration_months"`
	TotalMonths int64         `json:"cumulative_months"`
	Streak      int64         `json:"streak_months"`
	Total       int64         `json:"total"`
	PrivateGift bool          `json:"gifter_is_anonymous"`
	Viewers     int64         `json:"viewer_count"`
	BadgeTier   int64         `json:"tier"`
	Charity     string        `json:"charity_name"`
	Amount      charityAmount `json:"amount"`
	Watched     int64         `json:"streak_count"`
	Points      int64         `json:"channel_points_awarded"`
	ModMonths   int64         `json:"months"`
	Recipients  int64         `json:"recipient_count"`
}

func (e *channelEvent) UnmarshalJSON(raw []byte) error {
	type fields channelEvent
	var decoded fields
	if err := json.Unmarshal(raw, &decoded); err != nil {
		return err
	}
	*e = channelEvent(decoded)
	if e.Notice == "" {
		return nil
	}
	var objects map[string]json.RawMessage
	if err := json.Unmarshal(raw, &objects); err != nil {
		return err
	}
	var n noticeInfo
	if data := objects[e.Notice]; len(data) != 0 {
		if json.Unmarshal(data, &n) != nil {
			// A malformed nested object can't attest to the gifter's visibility.
			n = noticeInfo{PrivateGift: true}
		}
		e.details = n
	}
	return nil
}

type charityAmount struct {
	Value    int64  `json:"value"`
	Places   *int   `json:"decimal_places"`
	Currency string `json:"currency"`
}

// Twitch sends integer minor units. A missing exponent is not a zero
// exponent. Never infer a default currency or convert through float64.
func (a charityAmount) money() *chat.Money {
	if a.Value <= 0 || a.Places == nil || *a.Places < 0 || *a.Places > 9 || len(a.Currency) != 3 || strings.Trim(a.Currency, "ABCDEFGHIJKLMNOPQRSTUVWXYZ") != "" {
		return nil
	}
	s := strconv.FormatInt(a.Value, 10)
	if p := *a.Places; p > 0 {
		if len(s) <= p {
			s = strings.Repeat("0", p+1-len(s)) + s
		}
		s = s[:len(s)-p] + "." + s[len(s)-p:]
	}
	return &chat.Money{Decimal: s, Currency: a.Currency}
}

func (n noticeInfo) planLabel() string {
	if n.Trial {
		return "免费试用"
	}
	if n.Prime || strings.EqualFold(n.Plan, "prime") {
		return "Prime"
	}
	switch n.Plan {
	case "1000", "2000", "3000":
		return "Tier " + n.Plan[:1]
	}
	return ""
}

func (n noticeInfo) apply(e *chat.Event, kind, system, body string, anonymous bool) {
	var units []string
	add := func(value string) {
		if value != "" {
			units = append(units, value)
		}
	}
	number := func(v int64, label string) {
		if v > 0 {
			add(fmt.Sprintf(label, v))
		}
	}
	e.Kind = "notice"
	var fallback string
	switch kind {
	case "sub", "resub", "sub_gift", "community_sub_gift", "gift_paid_upgrade", "prime_paid_upgrade", "pay_it_forward":
		e.Kind, fallback = "subscription", "频道订阅"
		add(n.planLabel())
		switch kind {
		case "sub", "resub":
			number(n.TotalMonths, "累计 %d 个月")
			number(n.Streak, "连续 %d 个月")
			if n.Duration > 1 {
				number(n.Duration, "本次 %d 个月")
			}
		case "sub_gift", "pay_it_forward":
			fallback = "赠送订阅"
			number(n.Duration, "赠订 %d 个月")
		case "community_sub_gift":
			fallback = "赠送订阅"
			number(n.Total, "赠订 %d 份")
		}
	case "raid", "unraid":
		e.Kind = "raid"
		if kind == "raid" {
			fallback = "Raid"
			number(n.Viewers, "%d 人")
		}
	case "bits_badge_tier":
		// This is a badge threshold, not another cheer.
		e.Kind, fallback = "milestone", "获得 Bits 徽章"
		number(n.BadgeTier, "徽章等级 %d Bits")
	case "watch_streak":
		e.Kind, fallback = "milestone", "连续观看"
		number(n.Watched, "连续 %d 场")
		number(n.Points, "%d 频道积分")
	case "modiversary":
		e.Kind, fallback = "milestone", "房管纪念日"
		number(n.ModMonths, "担任房管 %d 个月")
	case "gifted_drops_summary":
		e.Kind, fallback = "reward", "Drops"
		number(n.Recipients, "%d 人获赠")
	case "charity_donation":
		e.Kind, fallback = "charity", "公益捐款"
		e.Amount = n.Amount.money()
		if name := strings.TrimSpace(n.Charity); name != "" && len(name) <= 192 {
			add(name)
		}
	}
	// An anonymous gifter and an anonymous chatter are different actors.
	// In both cases avoid replaying a system sentence containing an identity.
	if anonymous || n.PrivateGift {
		system = ""
	}
	if anonymous {
		e.AuthorID, e.AuthorName, e.Badges, e.Emotes = "", "匿名", "", ""
	}
	e.SourceUnits = strings.Join(units, " · ")
	e.Text = strings.TrimSpace(system + " " + body)
	if e.Text == "" {
		e.Text = fallback
	}
}

func positive(s string) int64 {
	if s == "" || len(s) > 19 || strings.Trim(s, "0123456789") != "" {
		return 0
	}
	n, err := strconv.ParseInt(s, 10, 64)
	if err != nil {
		return 0
	}
	return n
}

func ircNotice(t map[string]string, e *chat.Event, body string) {
	id := t["msg-id"]
	shared := id == "sharedchatnotice"
	if shared {
		id = t["source-msg-id"]
	}
	anon := strings.EqualFold(t["login"], "ananonymousgifter") || strings.EqualFold(t["display-name"], "ananonymousgifter")
	var n noticeInfo
	n.Plan = t["msg-param-sub-plan"]
	kind := id
	switch id {
	case "sub", "resub":
		n.TotalMonths = positive(t["msg-param-cumulative-months"])
		n.Trial = t["msg-param-is-free-trial"] == "true" || t["msg-param-is-free-trial"] == "1"
		if t["msg-param-should-share-streak"] == "1" || t["msg-param-should-share-streak"] == "true" {
			n.Streak = positive(t["msg-param-streak-months"])
		}
	case "subgift", "anonsubgift":
		kind = "sub_gift"
		anon = anon || id == "anonsubgift"
		n.Duration = positive(t["msg-param-gift-months"])
	case "submysterygift", "anonsubmysterygift":
		kind = "community_sub_gift"
		anon = anon || id == "anonsubmysterygift"
		n.Total = positive(t["msg-param-mass-gift-count"])
	case "giftpaidupgrade", "anongiftpaidupgrade":
		kind = "gift_paid_upgrade"
		n.PrivateGift = id == "anongiftpaidupgrade"
	case "primepaidupgrade":
		kind = "prime_paid_upgrade"
	case "raid":
		n.Viewers = positive(t["msg-param-viewerCount"])
	case "bitsbadgetier":
		kind = "bits_badge_tier"
		n.BadgeTier = positive(t["msg-param-threshold"])
	case "viewermilestone":
		if t["msg-param-category"] == "watch-streak" {
			kind = "watch_streak"
			n.Watched = positive(t["msg-param-value"])
		}
	case "modiversary":
		n.ModMonths = positive(t["msg-param-months"])
	case "charitydonation":
		kind = "charity_donation"
		n.Charity = t["msg-param-charity-name"]
		if scale := t["msg-param-exponent"]; len(scale) == 1 && scale[0] >= '0' && scale[0] <= '9' {
			p := int(scale[0] - '0')
			n.Amount = charityAmount{Value: positive(t["msg-param-donation-amount"]), Places: &p, Currency: t["msg-param-donation-currency"]}
		}
	}
	n.apply(e, kind, t["system-msg"], body, anon)
	if shared && !anon {
		e.Badges = sharedBadge(e.Badges)
	}
}

func sharedBadge(s string) string {
	if s == "" {
		return "Shared Chat"
	}
	return s + ", Shared Chat"
}

func chatReward(e *chat.Event, kind string, custom bool) {
	if e.Kind != "text" {
		return
	}
	switch kind {
	case "channel_points_highlighted", "highlighted-message":
		e.Kind, e.SourceUnits = "reward", "频道积分 · 高亮消息"
	case "channel_points_sub_only", "skip-subs-mode-message":
		e.Kind, e.SourceUnits = "reward", "频道积分 · 订阅专属发言"
	case "power_ups_message_effect":
		e.Kind, e.SourceUnits = "power_up", "消息特效"
	case "power_ups_gigantified_emote":
		e.Kind, e.SourceUnits = "power_up", "放大表情"
	default:
		if custom {
			e.Kind, e.SourceUnits = "reward", "频道积分 · 自定义奖励"
		}
	}
}

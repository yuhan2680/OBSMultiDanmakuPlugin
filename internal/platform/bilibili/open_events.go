package bilibili

import (
	"encoding/json"
	"strconv"
	"strings"
	"unicode"

	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/chat"
)

type openGift struct {
	Gift      string          `json:"gift_name"`
	GiftID    json.Number     `json:"gift_id"`
	Icon      json.RawMessage `json:"gift_icon"`
	Num       int64           `json:"gift_num"`
	Price     int64
	Value     int64 `json:"r_price"`
	Paid      bool
	Blind     json.RawMessage `json:"blind_gift"`
	ComboGift bool            `json:"combo_gift"`
	Combo     json.RawMessage `json:"combo_info"`
}

func (g openGift) fill(e *chat.Event) bool {
	if g.Gift == "" || g.Num <= 0 {
		return false
	}
	e.Kind, e.Text = "gift", g.Gift
	var blind struct{ Status bool }
	if json.Unmarshal(g.Blind, &blind) == nil && blind.Status {
		e.Text = blindGift(e.Text, "")
	}
	var icon string
	if len(g.Icon) > 0 && len(g.Icon) <= 256 && json.Unmarshal(g.Icon, &icon) == nil {
		noteGift(e, e.Text, icon)
	}
	// Only the platform's explicit streak counter is cumulative. GiftNum
	// and the price on a single push must not be added to previous pushes.
	var c struct {
		Base  int64  `json:"combo_base_num"`
		Count int64  `json:"combo_count"`
		ID    string `json:"combo_id"`
	}
	if g.ComboGift && json.Unmarshal(g.Combo, &c) == nil && c.Count > 0 && c.ID != "" && c.ID != "0" && len(c.ID) <= 256 {
		e.EventID = biliKey("combo", c.ID, e.AuthorID, g.GiftID.String(), e.Text)
		e.GiftCombo = c.Count
		e.SourceUnits = "连击 " + strconv.FormatInt(c.Count, 10) + " 次"
		if c.Base > 0 {
			e.SourceUnits += " · 每次 " + strconv.FormatInt(c.Base, 10) + " 个"
		}
	} else {
		e.Text += " ×" + strconv.FormatInt(g.Num, 10)
	}
	if g.Paid {
		if g.Price > 0 {
			e.SourceUnits = joinBadges(e.SourceUnits, strconv.FormatInt(g.Price, 10)+" 金瓜子/个")
		}
		if g.Value > 0 && g.Value != g.Price {
			e.SourceUnits = joinBadges(e.SourceUnits, "实际价值 "+strconv.FormatInt(g.Value, 10)+" 金瓜子/个")
		}
	}
	return true
}

func guardUnits(count int64, unit string, price int64) string {
	// Non-month units already contain the entire duration (e.g. *3天).
	s := strings.TrimSpace(unit)
	if s == "月" || s == "" {
		if s == "" {
			s = "份"
		}
		if count > 0 {
			s = strconv.FormatInt(count, 10) + " " + s
		} else {
			s = ""
		}
	}
	if price > 0 {
		s = joinBadges(s, strconv.FormatInt(price, 10)+" 金瓜子")
	}
	return s
}

func withReply(text, name string) string {
	name = strings.TrimSpace(name)
	if text == "" || name == "" || len(name) > 256 || strings.IndexFunc(name, unicode.IsControl) >= 0 {
		return text
	}
	prefix := "@" + name
	if text == prefix || strings.HasPrefix(text, prefix+" ") {
		return text
	}
	return prefix + " " + text
}

package overlay

import (
	"errors"
	"regexp"
	"slices"
)

// Style matches the allowlisted browser theme. No markup, expressions, asset
// URLs or file paths are interpreted by the native renderer.
type Style struct {
	Font            string  `json:"font"`
	Size            int     `json:"size"`
	Weight          int     `json:"weight"`
	Line            float64 `json:"line"`
	Gap             int     `json:"gap"`
	Text            string  `json:"text"`
	Author          string  `json:"author"`
	Time            string  `json:"time"`
	Background      string  `json:"background"`
	Youtube         string  `json:"youtube"`
	Bilibili        string  `json:"bilibili"`
	Twitch          string  `json:"twitch"`
	Opacity         int     `json:"opacity"`
	BackgroundAlpha int     `json:"backgroundAlpha"`
	Radius          int     `json:"radius"`
	Border          string  `json:"border"`
	Shadow          bool    `json:"shadow"`
	Outline         bool    `json:"outline"`
	TextShadow      bool    `json:"textShadow"`
	Align           string  `json:"align"`
	Compact         bool    `json:"compact"`
	ShowRoom        bool    `json:"showRoom"`
	ShowTime        bool    `json:"showTime"`
	ShowHeader      bool    `json:"showHeader"`
	ShowActions     bool    `json:"showActions"`
	Limit           int     `json:"limit"`
	Stay            int     `json:"stay"`
	Animate         bool    `json:"animate"`
	Mode            string  `json:"mode"`
	Speed           int     `json:"speed"`
	Rows            int     `json:"rows"`
	Area            int     `json:"area"`
}

var hexColor = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)

func (s *Style) validate() error {
	err := errors.New("悬浮窗样式超出支持范围，请检查聊天视图设置")
	if !slices.Contains([]string{"系统默认", "Microsoft YaHei UI", "Segoe UI", "SimHei", "Consolas"}, s.Font) || !slices.Contains([]string{"none", "solid", "dashed"}, s.Border) || !slices.Contains([]string{"left", "center", "right"}, s.Align) || !slices.Contains([]string{"list", "fly"}, s.Mode) {
		return err
	}
	for _, s := range []string{s.Text, s.Author, s.Time, s.Background, s.Youtube, s.Bilibili, s.Twitch} {
		if !hexColor.MatchString(s) {
			return err
		}
	}
	if s.Size < 10 || s.Size > 48 || s.Weight < 100 || s.Weight > 900 || s.Line < 1 || s.Line > 2.5 || s.Gap < 0 || s.Gap > 24 || s.Opacity < 25 || s.Opacity > 100 || s.BackgroundAlpha < 0 || s.BackgroundAlpha > 100 || s.Radius < 0 || s.Radius > 30 || s.Limit < 1 || s.Limit > 1500 || s.Stay < 0 || s.Stay > 600 || s.Speed < 30 || s.Speed > 350 || s.Rows < 1 || s.Rows > 12 || s.Area < 15 || s.Area > 100 {
		return err
	}
	return nil
}

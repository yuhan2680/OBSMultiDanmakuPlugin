package synccheck

import (
	_ "embed"
	"fmt"
	"html/template"
	"io"
	"math"
)

//go:embed players.html
var playersTemplate string

// All graphs share the same time scale. A dot denotes the signed median,
// while the reference status always uses the uncorrected absolute peak.
type playbackRow struct {
	Label, Status, Offset, Delta, Peak, Note string
	Pairs                                    int
	Position                                 float64
	Valid, Over                              bool
}
type playbackPage struct {
	Date, Title, Advice               string
	Scale, Limit, Good, Over, Unknown int
	Band, Left                        float64
	Rows                              [4]playbackRow
}

func (p Players) page() playbackPage {
	d := playbackPage{Date: p.Measured.Local().Format("2006-01-02 15:04:05 -07:00"), Scale: 2 * LimitMS, Limit: LimitMS}
	for _, r := range p.Samples {
		if r.Result != nil && math.Abs(r.MedianMS) > float64(d.Scale) {
			d.Scale = int(math.Ceil(math.Abs(r.MedianMS)/float64(LimitMS))) * LimitMS
		}
	}
	d.Band = 100 * float64(LimitMS) / float64(d.Scale)
	d.Left = 50 - d.Band/2
	for i, s := range p.Samples {
		row := &d.Rows[i]
		row.Label = names[i]
		if s.Result == nil || s.Problem != "" || s.DuplicateOf != "" {
			row.Status = "需重测"
			row.Note = s.Problem
			d.Unknown++
			continue
		}
		row.Valid = true
		if s.WithinBudget {
			row.Status = "范围内"
			d.Good++
		} else {
			row.Status = "超过上限"
			row.Over = true
			d.Over++
		}
		row.Pairs = s.Pairs
		row.Peak = fmt.Sprintf("%.1f 毫秒", s.PeakMS)
		row.Offset = "基本同步"
		if s.MedianMS > 0 {
			row.Offset = fmt.Sprintf("声音晚 %.1f 毫秒", s.MedianMS)
		}
		if s.MedianMS < 0 {
			row.Offset = fmt.Sprintf("声音早 %.1f 毫秒", -s.MedianMS)
		}
		row.Position = 50 + 50*s.MedianMS/float64(d.Scale)
		if i == 0 {
			row.Delta = "本机基准"
		} else if s.DifferenceMS != nil {
			row.Delta = fmt.Sprintf("%+.1f 毫秒", *s.DifferenceMS)
		} else {
			row.Delta = "缺本机对照"
		}
	}
	switch {
	case d.Unknown > 0:
		d.Title = "有录屏需要重新检查"
	case d.Over > 0:
		d.Title = "录屏中出现音画偏差"
	default:
		d.Title = "四段录屏均在参考范围内"
	}
	switch {
	case !d.Rows[0].Valid || d.Rows[0].Over:
		d.Advice = "请先检查本机对照。确认只录入播放器声音，白色方块位于画面中央，再用相同录屏设置重测。"
	case d.Unknown > 0:
		d.Advice = "请为标记为「需重测」的项目选择独立录像。每段建议录制 10 至 20 秒，避免遮挡测试方块。"
	case d.Over > 0:
		d.Advice = "请重放偏差较大的录像，检查卡顿、录屏音源和播放器状态。不要直接把相对差值设为推流补偿。"
	default:
		d.Advice = "请另外核对直播场次、画面中的秒数和重连前后的播放情况。此结果不会自动勾选实播清单。"
	}
	return d
}

func (p Players) WriteHTML(w io.Writer) error {
	t, err := template.New("players").Parse(playersTemplate)
	if err != nil {
		return err
	}
	return t.Execute(w, p.page())
}

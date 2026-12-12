package livecheck

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"strings"
	"time"

	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/synccheck"
)

const ReviewSchema = "multistream.review/v1"
const MaxReportBytes = 64 << 10

var (
	ErrTrialReport  = errors.New("第一份请选择本版本实播联调生成的原始 multistream-check-*.json")
	ErrPlayerReport = errors.New("第二份请选择本版本播放器比对生成的原始 multistream-players-*.json")
)

// Review keeps the original observations intact. It never treats the order
// of supplied recordings, platform identity or a checkbox as verified.
type Review struct {
	Schema     string          `json:"schema"`
	Started    time.Time       `json:"startedUtc"`
	Measured   time.Time       `json:"measuredUtc"`
	LimitMS    int             `json:"limitMs"`
	AVMS       int64           `json:"longestThreeAudioVideoMs"`
	CombinedMS int64           `json:"longestAudioVideoAndChatsMs"`
	LocalExit  bool            `json:"localExitWithinBudget"`
	Checked    int             `json:"operatorChecksMarked"`
	Count      int             `json:"operatorChecksTotal"`
	Usable     int             `json:"samplesMeasured"`
	InRange    int             `json:"samplesInRange"`
	Samples    [4]ReviewSample `json:"samples"`
	Notes      []string        `json:"notes"`
	trial      Report
}

type ReviewSample struct {
	Name string `json:"label"`
	*synccheck.Result
	Operator     *bool    `json:"operatorSync,omitempty"`
	DifferenceMS *float64 `json:"differenceFromLocalMs,omitempty"`
	Comment      string   `json:"comment"`
}

// Input is the app's own unmodified pair of files. Compare a round trip,
// ignoring indentation, to reject duplicate/case-aliased keys, unknown or
// missing fields, truncated arrays and extra JSON. Never echo parse errors.
func originalReport(input io.Reader, dst any) bool {
	data, err := io.ReadAll(io.LimitReader(input, MaxReportBytes+1))
	if err != nil || len(data) > MaxReportBytes || json.Unmarshal(data, dst) != nil {
		return false
	}
	var compact bytes.Buffer
	out, err := json.Marshal(dst)
	return err == nil && json.Compact(&compact, data) == nil && bytes.Equal(out, compact.Bytes())
}

func (s Span) consistent(elapsed int64) bool {
	return 0 <= s.CurrentMS && s.CurrentMS <= s.LongestMS && s.LongestMS <= s.TotalMS && s.TotalMS <= elapsed && (s.CurrentMS == 0 || s.Active)
}

func (r Report) consistent() bool {
	if r.Schema != Schema || r.Started.IsZero() || r.Started.Location() != time.UTC || r.ElapsedMS < 0 || r.Gaps < 0 || uint64(r.Gaps) > r.Samples ||
		len(r.Channels) != len(platforms) || r.Exit == nil ||
		(r.OS != "windows" && r.OS != "darwin" && r.OS != "linux") || (r.Arch != "amd64" && r.Arch != "arm64") ||
		(r.Revision != "" && (len(r.Revision) != 40 || strings.Trim(r.Revision, "0123456789abcdef") != "")) {
		return false
	}
	required := New(r.Started).r.Manual
	if len(r.Manual) != len(required) {
		return false
	}
	for k := range required {
		if _, ok := r.Manual[k]; !ok {
			return false
		}
	}
	if !r.AV.consistent(r.ElapsedMS) || !r.Chat.consistent(r.ElapsedMS) || !r.Media.consistent(r.ElapsedMS) ||
		!r.AVChat.consistent(r.ElapsedMS) || !r.Combined.consistent(r.ElapsedMS) ||
		r.AVChat.LongestMS > min(r.AV.LongestMS, r.Chat.LongestMS, r.Combined.LongestMS) || r.AV.LongestMS > r.Media.LongestMS {
		return false
	}
	for _, id := range platforms {
		c, ok := r.Channels[id]
		if !ok || !c.Media.consistent(r.ElapsedMS) || !c.AV.consistent(r.ElapsedMS) || !c.Chat.consistent(r.ElapsedMS) ||
			c.Media.LongestMS < r.Media.LongestMS || c.AV.LongestMS < r.AV.LongestMS || c.Chat.LongestMS < r.Chat.LongestMS ||
			(c.AV.LongestMS > 0 && (c.AudioPackets == 0 || c.VideoFrames == 0 || c.WrittenBytes == 0)) ||
			min(c.Grants, c.Renewals, c.Rotations, c.FailedRenewals, c.Revocations, c.IngestReads, c.QueueResets, c.Reconnects, c.Resumptions, c.Recovery.Automatic, c.Recovery.Reconfigured) < 0 ||
			c.Recovery.LastWindowMS < 0 || c.PeakP95MS < 0 {
			return false
		}
	}
	p := r.Project
	if min(p.Starts, p.Heartbeats, p.EndConfirmed, p.StartUnconfirmed, p.EndUnconfirmed) < 0 {
		return false
	}
	x := r.Exit
	if x.ProcessMS < 0 || min(x.MediaReleased, x.CallbackReleased) < 0 || x.MediaPorts < x.MediaReleased || x.CallbackPorts < x.CallbackReleased || max(x.MediaPorts, x.CallbackPorts) > 65535 {
		return false
	}
	// Millisecond reports round down. A failing 10.0001s observation
	// therefore remains a failure even when its displayed value is 10000.
	return !x.WithinBudget || x.Requested && x.CleanExit && x.ControllerClosed && x.ProcessMS <= 10000 && x.UIReleased && x.RemovedProfile &&
		x.MediaPorts > 0 && x.MediaReleased == x.MediaPorts && x.CallbackPorts == x.CallbackReleased && (x.CallbackPorts > 0 || r.Channels["youtube"].Grants == 0)
}

func ReviewReports(session, recordings io.Reader) (Review, error) {
	var r Report
	if !originalReport(session, &r) || !r.consistent() {
		return Review{}, ErrTrialReport
	}
	var p synccheck.Players
	if !originalReport(recordings, &p) || p.Schema != synccheck.PlayerSchema || p.Measured.IsZero() || p.Measured.Location() != time.UTC || p.LimitMS != synccheck.LimitMS {
		return Review{}, ErrPlayerReport
	}
	page := r.page()
	v := Review{Schema: ReviewSchema, Started: r.Started, Measured: p.Measured, LimitMS: p.LimitMS,
		AVMS: r.AV.LongestMS, CombinedMS: r.AVChat.LongestMS, LocalExit: r.Exit.WithinBudget, Checked: page.Checked, Count: page.Count, trial: r}
	if p.Measured.Before(r.Started) {
		v.Notes = append(v.Notes, "录屏比对早于试播开始。请核对电脑时间和两份文件是否属于同一场直播。")
	}
	names := synccheck.PlayerNames()
	roles := [...]string{"local", "youtube", "bilibili", "twitch"}
	for i, s := range p.Samples {
		if s.Source != roles[i] {
			return Review{}, ErrPlayerReport
		}
		row := ReviewSample{Name: names[i], Result: s.Result}
		marked := r.Manual[s.Source+".sync"]
		if i > 0 {
			row.Operator = &marked
		}
		switch {
		case s.Result == nil:
			if s.Problem == "" || s.DifferenceMS != nil {
				return Review{}, ErrPlayerReport
			}
			row.Comment = "需补录"
			if s.DuplicateOf != "" {
				found := false
				for j := 0; j < i; j++ {
					if roles[j] == s.DuplicateOf {
						row.Comment = "重复录屏"
						v.Notes = append(v.Notes, names[i]+" 与"+names[j]+" 使用了相同的录屏。请重新选择独立录屏。")
						found = true
						break
					}
				}
				if !found {
					return Review{}, ErrPlayerReport
				}
			}
			if marked {
				v.Notes = append(v.Notes, names[i]+" 已勾选同步，但缺少独立、可测量的录屏。请核对后补录。")
			}
		default:
			if s.Problem != "" || s.DuplicateOf != "" || !s.Result.Consistent() {
				return Review{}, ErrPlayerReport
			}
			if i != 0 && p.Samples[0].Result != nil {
				delta := math.Round((s.MedianMS-p.Samples[0].MedianMS)*10) / 10
				if s.DifferenceMS == nil || *s.DifferenceMS != delta {
					return Review{}, ErrPlayerReport
				}
				row.DifferenceMS = &delta
			} else if s.DifferenceMS != nil {
				return Review{}, ErrPlayerReport
			}
			v.Usable++
			if s.WithinBudget {
				v.InRange++
				row.Comment = "范围内"
			} else {
				row.Comment = "超出参考值"
				if marked {
					v.Notes = append(v.Notes, fmt.Sprintf("%s 已勾选同步，录屏最大偏差为 %.1f 毫秒。请复查原生播放器和录制音轨。", names[i], s.PeakMS))
				} else if i > 0 {
					v.Notes = append(v.Notes, names[i]+" 录屏超出参考值。请先检查录屏设置，再与原生播放器对照。")
				}
			}
		}
		v.Samples[i] = row
	}
	if s := v.Samples[0]; s.Result == nil || !s.WithinBudget {
		v.Notes = append(v.Notes, "本机对照缺失或超出参考值。请先检查 OBS 场景和录屏设置，再判断偏差来自哪一路。")
	}
	if v.AVMS == 0 {
		v.Notes = append(v.Notes, "联调未记录三路音画持续写出。单独的录屏无法确认同播。")
	}
	for i, id := range platforms {
		c := r.Channels[id]
		if (r.Manual[id+".video"] && c.VideoFrames == 0) || (r.Manual[id+".audio"] && c.AudioPackets == 0) || (r.Manual[id+".sync"] && c.AV.LongestMS == 0) {
			v.Notes = append(v.Notes, names[i+1]+" 已勾选播放器观察，本机缺少对应的音画写出记录。请核对场次。")
		}
		if r.Manual[id+".chat"] && (c.OfficialEvents == 0 || c.Chat.LongestMS == 0) {
			v.Notes = append(v.Notes, names[i+1]+" 已勾选聊天一致，缺少持续授权连接或消息记录。请复查接入方式与场次。")
		}
	}
	if r.Manual["bilibiliApproval"] && (r.Project.Starts == 0 || r.Project.Heartbeats == 0) {
		v.Notes = append(v.Notes, "已勾选客户端许可，仍缺少本次哔哩哔哩项目启动或心跳记录。")
	}
	v.Notes = append(v.Notes, "请核对录屏所属场次与来源。退出后仍需在各平台确认停播、场次清理及授权状态。")
	return v, nil
}

func (v Review) MeasuredLocal() string {
	return v.Measured.Local().Format("2006-01-02 15:04:05 -07:00")
}

func (v Review) WriteHTML(w io.Writer) error {
	p := v.trial.page()
	p.Platform = v.trial.OS + " / " + v.trial.Arch
	p.Review = &v
	return p.writeHTML(w)
}

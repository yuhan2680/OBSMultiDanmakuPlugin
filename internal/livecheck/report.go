package livecheck

import (
	_ "embed"
	"fmt"
	"html/template"
	"io"
	"runtime"
	"strings"
)

// Only fixed presentation fields cross the template boundary. In particular
// never range over a user-supplied key, display a URL or embed the JSON.
type checkLabel struct {
	Text    string
	Checked bool
}

type metricCard struct {
	Name string
	Span Span
}

type channelCard struct {
	Name       string
	Stats      Channel
	Checks     []checkLabel
	OwnerOAuth bool
}

type pageData struct {
	Started, Platform, Build, Summary string
	Samples                           uint64
	ElapsedMS                         int64
	Gaps, Checked, Count              int
	Metrics                           []metricCard
	Channels                          []channelCard
	Checks                            []checkLabel
	Project                           Project
	Exit                              *Exit
	Next                              []string
}

//go:embed report.html
var reportTemplate string

func duration(ms int64) string {
	if ms <= 0 {
		return "0 秒"
	}
	if ms < 1000 {
		return fmt.Sprintf("%d 毫秒", ms)
	}
	if ms < 60000 {
		return fmt.Sprintf("%.2f 秒", float64(ms)/1000)
	}
	seconds := ms / 1000
	if seconds < 3600 {
		return fmt.Sprintf("%d 分 %02d 秒", seconds/60, seconds%60)
	}
	return fmt.Sprintf("%d 小时 %02d 分 %02d 秒", seconds/3600, seconds/60%60, seconds%60)
}

func bytesWritten(n uint64) string {
	if n < 1024 {
		return fmt.Sprintf("%d B", n)
	}
	if n < 1<<20 {
		return fmt.Sprintf("%.1f KiB", float64(n)/1024)
	}
	if n < 1<<30 {
		return fmt.Sprintf("%.1f MiB", float64(n)/(1<<20))
	}
	return fmt.Sprintf("%.2f GiB", float64(n)/(1<<30))
}

func (r Report) page() pageData {
	p := pageData{
		Started:  r.Started.Local().Format("2006-01-02 15:04:05 -07:00"),
		Platform: runtime.GOOS + " / " + runtime.GOARCH,
		Samples:  r.Samples, ElapsedMS: r.ElapsedMS, Gaps: r.Gaps,
		Exit: r.Exit, Project: r.Project,
		Metrics: []metricCard{{"三路同时写出", r.Media}, {"三路授权聊天在线", r.Chat}, {"推流和聊天同时在线", r.Combined}},
	}
	if len(r.Revision) == 40 && strings.Trim(r.Revision, "0123456789abcdef") == "" {
		p.Build = r.Revision[:10]
	}
	check := func(key, label string) checkLabel {
		checked := r.Manual[key]
		p.Count++
		if checked {
			p.Checked++
		}
		return checkLabel{label, checked}
	}
	names := map[string]string{"youtube": "YouTube", "bilibili": "哔哩哔哩", "twitch": "Twitch"}
	var resumed bool
	for _, id := range platforms {
		c := r.Channels[id]
		resumed = resumed || c.Resumptions > 0
		p.Channels = append(p.Channels, channelCard{
			Name: names[id], Stats: c, OwnerOAuth: id != "bilibili",
			Checks: []checkLabel{check(id+".video", "画面"), check(id+".audio", "声音"), check(id+".sync", "音画同步"), check(id+".chat", "聊天一致")},
		})
	}
	p.Checks = []checkLabel{
		check("visibility", "频道与可见范围"),
		check("bilibiliApproval", "B 站客户端接入许可"),
		check("independentRecovery", "单路恢复与其余两路播放"),
		check("sourceLabels", "消息来源与撤回"),
		check("revocationChecked", "平台授权状态"),
	}
	switch {
	case r.Combined.LongestMS > 0:
		p.Summary = "三路推流与授权聊天曾同时在线"
	case r.Media.LongestMS > 0 && r.Chat.LongestMS > 0:
		p.Summary = "三路推流与三路聊天尚未同时在线"
	case r.Media.LongestMS > 0:
		p.Summary = "已观测到三路推流，授权聊天待验证"
	case r.Chat.LongestMS > 0:
		p.Summary = "已观测到三路授权聊天，推流待验证"
	default:
		p.Summary = "尚未记录到完整的三路连接"
	}
	if r.Exit == nil || !r.Exit.WithinBudget {
		p.Next = append(p.Next, "核对下方退出检查。请至少启用一次本机推流接入，再从控制台显式退出。")
	}
	if r.Project.EndUnconfirmed > 0 || r.Project.Starts > r.Project.EndConfirmed {
		p.Next = append(p.Next, "存在未确认结束的 B 站项目。请先到开放平台核对场次状态。")
	}
	if r.Media.LongestMS == 0 {
		p.Next = append(p.Next, "若本次要验证同播，请先检查可见范围与接入点，再确认 OBS 有输入且三个目标都在持续写出。")
	} else if !resumed || !r.Manual["independentRecovery"] {
		p.Next = append(p.Next, "尚未同时记录到写出恢复与人工确认。单路断开再恢复时，请在另两路原生播放器核对连续播放。")
	}
	if r.Chat.LongestMS == 0 {
		p.Next = append(p.Next, "请核对三个频道的官方授权和聊天状态。公开 API Key、访客直连和浏览器导入不计入授权时长。")
	} else if r.Media.LongestMS > 0 && r.Combined.LongestMS == 0 {
		p.Next = append(p.Next, "请让三路推流和三路官方聊天在同一时段持续运行，再核对各平台的消息来源和时间。")
	}
	if r.Gaps > 0 {
		p.Next = append(p.Next, "检测到间隔超过 2.5 秒的采样。空白时段未计入连续时长，请检查电脑负载与休眠设置。")
	}
	if p.Checked < p.Count {
		p.Next = append(p.Next, "仍有未确认的观察项。请仅在原生播放器、聊天室和账号后台核对实际结果后勾选。")
	}
	p.Next = append(p.Next, "请在三个平台分别核对停播、回放和授权状态。本机释放端口不能证明平台已经完成清理。")
	return p
}

// WriteHTML renders a self-contained read-only companion to the JSON report.
func (r Report) WriteHTML(out io.Writer) error {
	t, err := template.New("report").Funcs(template.FuncMap{
		"duration": duration, "bytes": bytesWritten,
	}).Parse(reportTemplate)
	if err != nil {
		return err
	}
	return t.Execute(out, r.page())
}

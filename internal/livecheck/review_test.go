package livecheck

import (
	"bytes"
	"encoding/json"
	"errors"
	"html"
	"strings"
	"testing"
	"time"

	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/synccheck"
)

func reviewFixture() (Report, synccheck.Players) {
	start := time.Date(2026, 12, 12, 1, 0, 0, 0, time.UTC)
	tracker := New(start)
	for i := 1; i <= 4; i++ {
		data := map[string]Sample{}
		for _, role := range platforms {
			data[role] = Sample{Generation: 1, Publishing: true, AuthorizedChat: true, BytesSent: uint64(i * 1000), VideoFrames: uint64(i * 30), AudioPackets: uint64(i * 40)}
		}
		tracker.Observe(start.Add(time.Duration(i)*time.Second), data)
	}
	tracker.Mark("youtube.sync", true)
	tracker.Mark("twitch.sync", true)
	tracker.Mark("bilibiliApproval", true)
	tracker.Mark("twitch.chat", true)
	r := tracker.Snapshot()
	r.Exit = &Exit{Requested: true, ControllerClosed: true, CleanExit: true, UIReleased: true, MediaPorts: 1, MediaReleased: 1, RemovedProfile: true, WithinBudget: true, ProcessMS: 175}
	p := synccheck.Players{Schema: synccheck.PlayerSchema, LimitMS: synccheck.LimitMS, Measured: start.Add(time.Minute)}
	for i, id := range []string{"local", "youtube", "bilibili", "twitch"} {
		s := &p.Samples[i]
		s.Source = id
		if i == 3 {
			s.Problem = "sensitive text should not be displayed"
			s.DuplicateOf = "youtube"
			continue
		}
		peak := []float64{20, 300, 125}[i]
		s.Result = &synccheck.Result{Pairs: 9, PeakMS: peak, MedianMS: peak, WithinBudget: peak <= 125}
		if i > 0 {
			delta := peak - 20
			s.DifferenceMS = &delta
		}
	}
	return r, p
}

func encodeOriginal(v any) *bytes.Reader {
	b, _ := json.MarshalIndent(v, "", "  ")
	return bytes.NewReader(append(b, '\n'))
}

func TestReviewSeparatesExternalChecksFromMeasurements(t *testing.T) {
	r, p := reviewFixture()
	v, err := ReviewReports(encodeOriginal(r), encodeOriginal(p))
	if err != nil || v.Usable != 3 || v.InRange != 2 || v.AVMS != 3000 || v.CombinedMS != 3000 || !v.LocalExit || v.Checked != 4 || v.Count != 17 {
		t.Fatal(err, v)
	}
	var page bytes.Buffer
	if err = v.WriteHTML(&page); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"YouTube 已勾选同步", "300.0 毫秒", "重复录屏", "Twitch 已勾选聊天一致", "Twitch 已勾选同步", "仍缺少本次哔哩哔哩项目", "待核对", "本机对照", "+105.0 毫秒", "复核不会修改人工观察", "default-src 'none'"} {
		if !strings.Contains(html.UnescapeString(page.String()), want) {
			t.Error("missing", want)
		}
	}
	if !*v.Samples[1].Operator || *v.Samples[2].Operator || v.Samples[0].Operator != nil {
		t.Fatal("overwrote manual observations")
	}
	data, _ := json.Marshal(v)
	for _, bad := range []string{"sensitive", "<script", "javascript:", "file:///", "<img", "https://", "127.0.0.1", "ZgotmplZ", "验收已通过"} {
		if strings.Contains(page.String(), bad) || bytes.Contains(data, []byte(bad)) {
			t.Fatal("unexpected output", bad)
		}
	}
	if v.WriteHTML(fullDisk{}) == nil {
		t.Fatal("ignored write failure")
	}
}

func TestReviewIncompleteAndMismatched(t *testing.T) {
	r, p := reviewFixture()
	empty := New(r.Started).Snapshot()
	empty.Exit = &Exit{}
	p.Measured = r.Started.Add(-time.Minute)
	p.Samples[0] = synccheck.PlayerSample{Source: "local", Problem: "private error"}
	for i := range p.Samples {
		p.Samples[i].DifferenceMS = nil
	}
	p.Samples[2].WithinBudget = false // A raw value just above 125 rounds down to 125.0.
	v, err := ReviewReports(encodeOriginal(empty), encodeOriginal(p))
	if err != nil || v.LocalExit || v.InRange != 0 || v.Usable != 2 {
		t.Fatal(err, v)
	}
	var page bytes.Buffer
	if err = v.WriteHTML(&page); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"比对早于试播", "本机对照缺失", "无法确认同播", "需补录", "0 / 4", "尚未记录到完整的三路连接"} {
		if !strings.Contains(page.String(), want) {
			t.Error("missing", want)
		}
	}
}

func TestReviewRejectsBadFiles(t *testing.T) {
	r, p := reviewFixture()
	for name, alter := range map[string]func(*Report){
		"release":  func(r *Report) { r.Exit.MediaReleased = 0 },
		"callback": func(r *Report) { r.Exit.CallbackPorts = 1 },
		"exit":     func(r *Report) { r.Exit = nil },
		"negative": func(r *Report) { r.Project.Heartbeats = -1 },
		"platform": func(r *Report) { r.OS = "private-platform" },
		"extra":    func(r *Report) { r.Manual["extra"] = true },
		"missing":  func(r *Report) { delete(r.Channels, "youtube") },
		"duration": func(r *Report) { r.AVChat.LongestMS = 2000000 },
		"schema":   func(r *Report) { r.Schema = "next" },
	} {
		bad, _ := reviewFixture()
		alter(&bad)
		if _, err := ReviewReports(encodeOriginal(bad), encodeOriginal(p)); !errors.Is(err, ErrTrialReport) {
			t.Error(name, err)
		}
	}
	for name, alter := range map[string]func(*synccheck.Players){
		"limit":     func(p *synccheck.Players) { p.LimitMS = 999 },
		"roles":     func(p *synccheck.Players) { p.Samples[1].Source = "twitch" },
		"offset":    func(p *synccheck.Players) { *p.Samples[2].DifferenceMS = 9 },
		"peak":      func(p *synccheck.Players) { p.Samples[1].WithinBudget = true },
		"pairs":     func(p *synccheck.Players) { p.Samples[0].Pairs = 0 },
		"duplicate": func(p *synccheck.Players) { p.Samples[3].DuplicateOf = "twitch" },
		"missing":   func(p *synccheck.Players) { p.Samples[3].Problem = "" },
	} {
		_, bad := reviewFixture()
		alter(&bad)
		if _, err := ReviewReports(encodeOriginal(r), encodeOriginal(bad)); !errors.Is(err, ErrPlayerReport) {
			t.Error(name, err)
		}
	}
	raw, _ := json.Marshal(r)
	for _, value := range []string{"", string(raw) + "{}", strings.Repeat(" ", MaxReportBytes) + string(raw), `{"schema":"other",` + string(raw[1:]), `{"secret":"private",` + string(raw[1:])} {
		if _, err := ReviewReports(strings.NewReader(value), encodeOriginal(p)); !errors.Is(err, ErrTrialReport) {
			t.Fatal("accepted non-original report", err)
		}
	}
}

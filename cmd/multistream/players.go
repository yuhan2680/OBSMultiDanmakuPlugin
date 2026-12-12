package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"

	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/synccheck"
)

var errPlayerInputs = errors.New("请在 -sync-check -players 后按本机、YouTube、哔哩哔哩、Twitch 的顺序指定四段录像")

func playerInputs(paths []string, ffmpeg, jsonResult bool, choose func(bool, string) (string, error)) ([4]string, bool, error) {
	var files [4]string
	if len(paths) == len(files) {
		copy(files[:], paths)
		return files, true, nil
	}
	if len(paths) != 0 || jsonResult {
		return files, false, errPlayerInputs
	}
	for i, label := range synccheck.PlayerNames() {
		file, err := choose(ffmpeg, fmt.Sprintf("%d / 4　选择%s录屏", i+1, label))
		if errors.Is(err, errSelectRecording) {
			return files, false, errPlayerInputs
		}
		if err != nil || file == "" {
			return [4]string{}, false, err
		}
		files[i] = file
	}
	return files, true, nil
}

func playersCommand(paths []string, ffmpeg, jsonResult bool) error {
	inputs, ok, err := playerInputs(paths, ffmpeg, jsonResult, chooseRecording)
	if err != nil || !ok {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	return compareRecordings(ctx, os.Stdout, inputs, ffmpeg, jsonResult)
}

func compareRecordings(ctx context.Context, out io.Writer, inputs [4]string, ffmpeg, jsonResult bool) error {
	if !jsonResult {
		fmt.Fprintln(out, "正在本机比对四段录屏，请稍候。")
	}
	report, err := synccheck.ComparePlayers(ctx, inputs, ffmpeg)
	if err != nil {
		return errors.New("录屏比对已取消")
	}
	if jsonResult {
		if err = json.NewEncoder(out).Encode(report); err != nil {
			return err
		}
	} else {
		for i, label := range synccheck.PlayerNames() {
			sample := report.Samples[i]
			if sample.Result == nil {
				fmt.Fprintf(out, "%s　无法判断。%s\n", label, sample.Problem)
				continue
			}
			fmt.Fprintf(out, "%s　%d 组信号，声音相对画面 %+.1f 毫秒，最大偏差 %.1f 毫秒\n", label, sample.Pairs, sample.MedianMS, sample.PeakMS)
		}
		data, err := saveReportData("multistream-players-*.json", report)
		if err != nil {
			return err
		}
		fmt.Fprintln(out, "比对数据已保存到", data)
		page, err := saveCheckPage(data, report)
		if err != nil {
			return errors.New("无法写入离线比对页，已保留 JSON 数据")
		}
		fmt.Fprintln(out, "用浏览器打开比对报告", page)
		fmt.Fprintln(out, "正值表示声音较晚，负值表示声音较早。录屏来源需自行核对，结果不会更改实播清单。")
	}
	if !report.WithinBudget() {
		return errors.New("有录屏超过参考上限或需要重新核对")
	}
	return nil
}

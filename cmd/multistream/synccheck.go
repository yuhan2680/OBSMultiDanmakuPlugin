package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"os/signal"
	"time"

	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/synccheck"
)

type measurement struct {
	Sample            int `json:"sample"`
	*synccheck.Result `json:",omitempty"`
	Problem           string `json:"problem,omitempty"`
}

func syncCommand(paths []string, ffmpeg, jsonResult bool) error {
	if len(paths) == 0 && !jsonResult {
		path, err := chooseRecording(ffmpeg)
		if err != nil || path == "" {
			return err
		}
		paths = []string{path}
	}
	if len(paths) == 0 {
		return errSelectRecording
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	return checkRecordings(ctx, os.Stdout, paths, ffmpeg, jsonResult)
}

var errSelectRecording = errors.New("用法：multistream -sync-check [选项] 本机录像.mp4")

func checkRecordings(ctx context.Context, w io.Writer, paths []string, ffmpeg, jsonResult bool) error {
	var items []measurement
	ok := true
	if !jsonResult {
		fmt.Fprintf(w, "音画检查  ·  只读本机录像前 30 秒  ·  参考上限 %d 毫秒\n\n", synccheck.LimitMS)
	}
	for i, path := range paths {
		if !jsonResult {
			fmt.Fprintf(w, "样本 %d　", i+1)
		}
		child, cancel := context.WithTimeout(ctx, 45*time.Second)
		r, err := synccheck.Analyze(child, path, ffmpeg)
		cancel()
		m := measurement{Sample: i + 1}
		if err != nil {
			ok = false
			m.Problem = err.Error()
			if errors.Is(err, context.DeadlineExceeded) {
				m.Problem = "检查超时，请使用更短的录像"
			}
			if errors.Is(err, context.Canceled) {
				m.Problem = "检查已取消"
			}
			if !jsonResult {
				fmt.Fprintln(w, "无法判断。"+m.Problem)
			}
		} else {
			m.Result = &r
			ok = ok && r.WithinBudget
			if !jsonResult {
				status := "在参考范围内"
				if !r.WithinBudget {
					status = "超过参考上限"
				}
				difference := "起点一致"
				if r.MedianMS != 0 {
					direction := "晚"
					if r.MedianMS < 0 {
						direction = "早"
					}
					difference = fmt.Sprintf("声音比画面%s %.1f 毫秒", direction, math.Abs(r.MedianMS))
				}
				fmt.Fprintf(w, "%s\n        %d 组信号，%s（中位数），最大偏差 %.1f 毫秒\n", status, r.Pairs, difference, r.PeakMS)
			}
		}
		items = append(items, m)
		if ctx.Err() != nil {
			break
		}
	}
	if jsonResult {
		if err := json.NewEncoder(w).Encode(struct {
			LimitMS int           `json:"limitMs"`
			Samples []measurement `json:"samples"`
		}{synccheck.LimitMS, items}); err != nil {
			return err
		}
	} else {
		fmt.Fprintln(w, "\n测量包含录屏设备自身的延迟。测试片每 10 秒循环，整轮错位可能无法识别。\n请另行确认平台播放情况，本次检查不会修改实播清单。")
	}
	if !ok {
		return errors.New("存在超限或无法判断的样本")
	}
	return nil
}

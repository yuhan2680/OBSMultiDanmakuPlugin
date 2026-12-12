package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/livecheck"
)

var errReviewPaths = errors.New("用法：multistream -review [实播联调.json 播放器比对.json]")

// Accept a user-selected, bounded local file. Never include an operating
// system error or a chosen file name in the generated report.
func openReviewInput(name string, problem error) (*os.File, error) {
	if !strings.EqualFold(filepath.Ext(name), ".json") || strings.Contains(name, "://") || strings.HasPrefix(strings.ReplaceAll(name, `\`, "/"), "//") {
		return nil, problem
	}
	path, err := filepath.Abs(name)
	if err != nil || strings.HasPrefix(filepath.ToSlash(path), "//") {
		return nil, problem
	}
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() <= 0 || info.Size() > livecheck.MaxReportBytes {
		return nil, problem
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, problem
	}
	if st, err := f.Stat(); err != nil || !os.SameFile(info, st) || st.Size() != info.Size() {
		f.Close()
		return nil, problem
	}
	return f, nil
}

func reviewCommand(w io.Writer, paths []string, jsonResult bool, choose func(string) (string, error)) error {
	if len(paths) == 0 && !jsonResult {
		for _, prompt := range []string{"1 / 2　实播联调报告　multistream-check-*.json", "2 / 2　播放器比对报告　multistream-players-*.json"} {
			path, err := choose(prompt)
			if err != nil || path == "" {
				return err
			}
			paths = append(paths, path)
		}
	}
	if len(paths) != 2 {
		return errReviewPaths
	}
	session, err := openReviewInput(paths[0], livecheck.ErrTrialReport)
	if err != nil {
		return err
	}
	defer session.Close()
	players, err := openReviewInput(paths[1], livecheck.ErrPlayerReport)
	if err != nil {
		return err
	}
	defer players.Close()
	review, err := livecheck.ReviewReports(session, players)
	if err != nil {
		return err
	}
	if jsonResult {
		return json.NewEncoder(w).Encode(review)
	}
	data, err := saveReportData("multistream-review-*.json", review)
	if err != nil {
		return err
	}
	page, err := saveCheckPage(data, review)
	if err != nil {
		return errors.New("无法生成复核页，已保留 JSON 摘要")
	}
	fmt.Fprintf(w, "录屏测量 %d / 4　参考范围内 %d / 4　人工核对 %d / %d\n", review.Usable, review.InRange, review.Checked, review.Count)
	fmt.Fprintln(w, "用浏览器打开联调复核页", page)
	fmt.Fprintln(w, "核对场次、录屏顺序和平台后台结果。两份原始报告均已保留。")
	return nil
}

// Package release checks this project's GitHub release channel on operator request.
package release

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"runtime/debug"
	"strings"
	"time"
)

const project = "https://github.com/yuhan2680/OBSMultiDanmakuPlugin"

type Info struct {
	Current string `json:"current"`
	Latest  string `json:"latest"`
	URL     string `json:"url"`
}

func Check(ctx context.Context) (Info, error) {
	client := http.Client{Timeout: 6 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	req, err := http.NewRequestWithContext(ctx, "GET", "https://api.github.com/repos/yuhan2680/OBSMultiDanmakuPlugin/releases/latest", nil)
	if err != nil {
		return Info{}, err
	}
	req.Header.Set("User-Agent", "OBSMultiDanmakuPlugin-release-check")
	resp, err := client.Do(req)
	if err != nil {
		return Info{}, errors.New("无法连接 GitHub Releases")
	}
	defer resp.Body.Close()
	if resp.StatusCode == 404 {
		return Info{}, errors.New("仓库暂未发布正式版本")
	}
	if resp.StatusCode != 200 {
		return Info{}, errors.New("GitHub 暂时无法提供版本信息")
	}
	var data struct {
		Tag string `json:"tag_name"`
	}
	if json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&data) != nil || data.Tag == "" || len(data.Tag) > 128 || strings.ContainsAny(data.Tag, "\r\n/\\") {
		return Info{}, errors.New("版本信息无效")
	}
	current := "开发构建"
	if bi, ok := debug.ReadBuildInfo(); ok {
		if bi.Main.Version != "" && bi.Main.Version != "(devel)" {
			current = bi.Main.Version
		} else {
			for _, p := range bi.Settings {
				if p.Key == "vcs.revision" && len(p.Value) >= 12 {
					current = p.Value[:12]
				}
			}
		}
	}
	return Info{current, data.Tag, project + "/releases/tag/" + url.PathEscape(data.Tag)}, nil
}

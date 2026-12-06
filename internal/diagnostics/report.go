// Package diagnostics exports an allowlist of non-identifying operational data.
package diagnostics

import (
	"runtime"
	"time"

	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/media"
)

type Target struct {
	State     string `json:"state"`
	BytesSent uint64 `json:"bytesSent"`
	Bitrate   uint64 `json:"bitrate"`
	Retries   int    `json:"retries"`
}
type Report struct {
	Version int               `json:"version"`
	Time    time.Time         `json:"time"`
	OS      string            `json:"os"`
	Arch    string            `json:"arch"`
	Go      string            `json:"go"`
	Input   string            `json:"input"`
	Bitrate uint64            `json:"inputBitrate"`
	Uptime  int64             `json:"inputUptimeSeconds"`
	Outputs map[string]Target `json:"outputs"`
	Chats   map[string]string `json:"chats"`
}

// Capture never accepts configuration, credentials, addresses or chat messages.
func Capture(m media.Status, chats map[string]string) Report {
	r := Report{Version: 1, Time: time.Now().UTC(), OS: runtime.GOOS, Arch: runtime.GOARCH, Go: runtime.Version(), Input: m.Input, Bitrate: m.InputBitrate, Uptime: m.Uptime, Outputs: map[string]Target{}, Chats: map[string]string{}}
	for _, id := range []string{"youtube", "bilibili", "twitch"} {
		s := m.Targets[id]
		r.Outputs[id] = Target{s.State, s.BytesSent, s.Bitrate, s.Retries}
		r.Chats[id] = chats[id]
	}
	return r
}

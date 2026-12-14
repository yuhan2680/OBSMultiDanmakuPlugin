//go:build !windows

package overlay

import (
	"errors"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/chat"
)

type unavailable struct{}

func newDriver(*chat.Buffer, string, emoteSource) driver { return unavailable{} }
func (unavailable) status() Status {
	return Status{Windows: map[string]WindowState{}, Monitors: []Monitor{}}
}
func (unavailable) set(string, Options) error {
	return errors.New("原生悬浮窗需要 Windows 桌面")
}
func (unavailable) close()                        {}
func (u unavailable) group(string, Options) error { return u.set("", Options{}) }

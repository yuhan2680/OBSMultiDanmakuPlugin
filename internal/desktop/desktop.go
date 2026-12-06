// Package desktop owns local process activation and operating-system integration.
package desktop

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
)

var ErrUnavailable = errors.New("此操作需要 Windows 桌面")

type Command uint16

const (
	OpenConsole Command = iota + 1
	ToggleOverlays
	LockOverlays
	StartRelay
	StopRelay
	ConnectChats
	DisconnectChats
	Exit
)

var menu = []struct {
	cmd   Command
	label string
}{
	{OpenConsole, "打开控制台"}, {ToggleOverlays, "显示 / 隐藏悬浮窗"}, {LockOverlays, "切换穿透 / 编辑"},
	{StartRelay, "启动转推"}, {StopRelay, "停止转推"}, {ConnectChats, "连接所有聊天"}, {DisconnectChats, "断开所有聊天"}, {Exit, "退出直播台"},
}

func profileID(dir string) string {
	sum := sha256.Sum256([]byte(dir))
	return hex.EncodeToString(sum[:8])
}

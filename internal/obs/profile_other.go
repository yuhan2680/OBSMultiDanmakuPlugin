//go:build !windows && !darwin && !linux

package obs

import "errors"

func requireOBSClosed() error {
	return errors.New("当前系统请使用 OBS WebSocket 绑定")
}

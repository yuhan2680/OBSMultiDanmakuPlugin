//go:build !windows

package obs

import "errors"

func requireOBSClosed() error {
	return errors.New("离线配置向导适用于 Windows；当前系统可用 OBS WebSocket 绑定")
}

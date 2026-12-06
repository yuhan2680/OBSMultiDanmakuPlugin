package main

import (
	"errors"
	"fmt"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/app"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/config"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/desktop"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/overlay"
)

func startupCommand(value string) error {
	switch value {
	case "on", "off":
		if err := desktop.SetStartup(value == "on"); err != nil {
			return err
		}
	case "status":
	default:
		return errors.New("-autostart 需指定 on、off 或 status")
	}
	on, err := desktop.StartupEnabled()
	if err != nil {
		return err
	}
	if on {
		fmt.Println("已启用当前用户 Windows 登录时启动。")
	} else {
		fmt.Println("已关闭当前用户 Windows 登录时启动。")
	}
	return nil
}

type desktopActions struct {
	app          *app.App
	browse, exit func()
	hidden       map[string]overlay.Options
}

func (a *desktopActions) handle(cmd desktop.Command) error {
	switch cmd {
	case desktop.OpenConsole:
		a.browse()
	case desktop.Exit:
		a.exit()
	case desktop.StartRelay, desktop.StopRelay:
		return a.app.Session(cmd == desktop.StartRelay)
	case desktop.ConnectChats, desktop.DisconnectChats:
		action := "connect"
		if cmd == desktop.DisconnectChats {
			action = "disconnect"
		}
		var result error
		for _, id := range config.IDs {
			if err := a.app.Chat(a.app.Profiles().Active, id, action, false); err != nil {
				result = errors.Join(result, fmt.Errorf("%s：%w", id, err))
			}
		}
		return result
	case desktop.ToggleOverlays, desktop.LockOverlays:
		manager := a.app.Overlay
		status := manager.Status()
		if status.Error != "" && !status.Supported {
			return errors.New(status.Error)
		}
		var result error
		if cmd == desktop.LockOverlays {
			edit := false
			for _, s := range status.Windows {
				if !s.Editable {
					edit = true
				}
			}
			for id, s := range status.Windows {
				o := s.Options
				o.Editable = edit
				o.Monitor = 0
				result = errors.Join(result, manager.Set(id, o))
			}
			return result
		}
		if len(status.Windows) > 0 {
			a.hidden = map[string]overlay.Options{}
			for id, s := range status.Windows {
				o := s.Options
				o.Monitor = 0
				o.AllowCapture = false
				a.hidden[id] = o
				result = errors.Join(result, manager.Set(id, overlay.Options{}))
			}
			return result
		}
		if len(a.hidden) == 0 {
			a.hidden = map[string]overlay.Options{}
			for _, id := range config.IDs {
				a.hidden[id] = overlay.Options{Open: true}
			}
		}
		for id, o := range a.hidden {
			result = errors.Join(result, manager.Set(id, o))
		}
		return result
	}
	return nil
}

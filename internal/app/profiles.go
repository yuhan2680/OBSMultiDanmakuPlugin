package app

import (
	"errors"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/config"
)

func (a *App) Profiles() config.Profiles { return a.store.Profiles() }

// Call while holding op so a concurrent profile change cannot redirect an action.
func (a *App) checkProfile(expected string) error {
	if expected == "" || expected != a.store.Profiles().Active {
		return errors.New("当前直播方案已更改，请重新打开设置")
	}
	return nil
}
func (a *App) ExportSettings() config.Settings { return a.store.Settings() }
func (a *App) CreateProfile(name string, settings *config.Settings) (config.Profile, error) {
	a.op.Lock()
	defer a.op.Unlock()
	return a.store.CreateProfile(name, settings)
}

// Keep the publisher's destination list stable. Changing profiles is a
// deliberate idle-session operation and also ends the old chat authorization.
func (a *App) SelectProfile(id string) error {
	a.op.Lock()
	defer a.op.Unlock()
	if a.store.Profiles().Active == id {
		return nil
	}
	if a.bili != nil {
		return errLiveBusy
	}
	if a.engine.Status().Input != "IDLE" {
		return errors.New("切换方案前，请先停止转推")
	}
	a.stopExtra()
	for _, p := range config.IDs {
		a.stopJob(p)
	}
	if err := a.store.Select(id); err != nil {
		return err
	}
	a.resetEmotes()
	a.disconnectStudio()
	for _, p := range config.IDs {
		a.changeRecipient(p)
		a.Events.ForgetSource(p)
		if err := a.applyTarget(p, endpoint{}, false); err != nil {
			return err
		}
	}
	a.resetCustom()
	clear(a.autoJobs)
	clear(a.manualStop)
	return nil
}

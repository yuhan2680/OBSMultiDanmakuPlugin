package app

import (
	"crypto/rand"
	"errors"
)

const checkBiliProject = "上次互动场次未确认结束，请先在哔哩哔哩开放平台核对，再点击连接"

var errProjectChanged = errors.New("场次或设置已变化，请重新核对后再连接")

// Only keep a local acknowledgement ID, never the provider's project
// identifier or account. Stopping, saving, and switching profiles must
// not clear the warning or let an automatic job create another project.
func (a *App) markUnknownProject() {
	id := a.store.Profiles().Active
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.projectChecks == nil {
		a.projectChecks = make(map[string]string)
	}
	a.projectChecks[id] = rand.Text()
}

func (a *App) needsProjectCheck() bool {
	id := a.store.Profiles().Active
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.projectChecks[id] != ""
}

// ResumeBiliProject is only reached after the operator checks the
// platform. A stale tab cannot acknowledge a later project failure.
func (a *App) ResumeBiliProject(profile, revision, check string) error {
	a.op.Lock()
	defer a.op.Unlock()
	if err := a.checkProfile(profile); err != nil {
		return err
	}
	if revision == "" || check == "" || a.checkRevision(revision) != nil {
		return errProjectChanged
	}
	t := a.store.Settings().Get("bilibili")
	if !t.Approved || t.Mode != "" && t.Mode != "official" {
		return errProjectChanged
	}
	a.mu.Lock()
	if a.projectChecks[profile] != check || a.jobs["bilibili"] != nil {
		a.mu.Unlock()
		return errProjectChanged
	}
	delete(a.projectChecks, profile)
	a.mu.Unlock()
	delete(a.autoJobs, "bilibili")
	delete(a.manualStop, "bilibili")
	return a.chatAction("bilibili", "connect", true)
}

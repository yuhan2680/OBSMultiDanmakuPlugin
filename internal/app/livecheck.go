package app

import (
	"time"

	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/chat"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/config"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/livecheck"
)

// G3/G4 require authenticated official sources. Public chat, YouTube API
// keys, IRC, bridge input and local preview messages are tracked separately
// by the normal console and must not count as evidence of authorization.
func officialChat(t config.Target) bool {
	if t.Mode != "" && t.Mode != "official" {
		return false
	}
	switch t.ID {
	case "youtube":
		return !t.PublicAPIKey && t.ClientID != ""
	case "bilibili":
		return t.Approved && t.AppID != ""
	case "twitch":
		return t.ClientID != ""
	}
	return false
}

func (a *App) observeRenewal(id string) func(bool, bool) {
	if a.Check == nil || id != "youtube" && id != "twitch" {
		return nil
	}
	return func(saved, rotated bool) {
		switch {
		case !saved:
			a.Check.Record(id, livecheck.RenewalFailed)
		case rotated:
			a.Check.Record(id, livecheck.RenewalRotated)
		default:
			a.Check.Record(id, livecheck.RenewalSaved)
		}
	}
}

func (a *App) checkProject(step chat.ProjectStep) {
	switch step {
	case chat.ProjectStarted:
		a.Check.Record("bilibili", livecheck.ProjectStart)
	case chat.ProjectHeartbeat:
		a.Check.Record("bilibili", livecheck.ProjectHeartbeat)
	case chat.ProjectEnded:
		a.Check.Record("bilibili", livecheck.ProjectEnd)
	case chat.ProjectStartUnconfirmed:
		a.markUnknownProject()
		a.Check.Record("bilibili", livecheck.ProjectStartFailed)
	case chat.ProjectUnconfirmed:
		a.markUnknownProject()
		a.Check.Record("bilibili", livecheck.ProjectEndFailed)
	}
}

func (a *App) watchCheck() {
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	for {
		select {
		case <-a.root.Done():
			return
		case <-tick.C:
			a.sampleCheck(time.Now())
		}
	}
}

func (a *App) sampleCheck(now time.Time) {
	m := a.engine.Status()
	cfg := a.store.Settings()
	samples := make(map[string]livecheck.Sample, len(config.IDs))
	for _, t := range cfg.Targets {
		a.mu.Lock()
		connected := a.states[t.ID].State == "CONNECTED"
		a.mu.Unlock()
		o := m.Targets[t.ID]
		samples[t.ID] = livecheck.Sample{
			Generation:  o.Generation,
			VideoFrames: o.VideoFrames, AudioPackets: o.AudioPackets,
			Publishing:     m.Input == "RECEIVING" && o.State == "PUBLISHING",
			AuthorizedChat: connected && officialChat(t) && (t.ID == "bilibili" || a.store.Has(t.ID+"/token")),
			BytesSent:      o.BytesSent, Retries: o.Retries, Resets: o.QueueResets, LatencyP95MS: o.LatencyP95Ms,
		}
	}
	a.Check.Observe(now, samples)
}

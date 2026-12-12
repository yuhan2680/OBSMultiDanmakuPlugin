package app

import (
	"context"
	"errors"
	"time"

	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/config"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/obs"
)

type StudioStatus struct {
	Connected bool   `json:"connected"`
	Linked    bool   `json:"linked"`
	Port      int    `json:"port,omitempty"`
	Detail    string `json:"detail,omitempty"`
}

type PairRequest struct {
	Port     int    `json:"port"`
	Password string `json:"password"`
	Pairing  string `json:"pairing"`
	Link     bool   `json:"link"`
}

// All commands which change the client or arm the relay share the operator lock.
// A disconnected client's late notifications cannot affect its replacement.
func (a *App) Pair(ctx context.Context, r PairRequest) error {
	if r.Pairing != "" {
		var err error
		r.Port, r.Password, err = obs.ParsePairing(r.Pairing)
		if err != nil {
			return err
		}
	}
	if r.Port == 0 {
		r.Port = 4455
	}
	a.op.Lock()
	defer a.op.Unlock()
	if a.root.Err() != nil {
		return a.root.Err()
	}
	ctx, cancel := context.WithCancel(ctx)
	stop := context.AfterFunc(a.root, cancel)
	defer stop()
	defer cancel()
	c, err := obs.Dial(ctx, r.Port, r.Password)
	if err != nil {
		return err
	}
	// OBS may start the socket connection before delivering its STARTED event.
	// Prime the listener on explicit linkage so the first packet can arrive.
	owned := false
	active := false
	if r.Link {
		active, err = c.StreamActive(ctx)
		if err != nil && !errors.Is(err, obs.ErrNotReady) {
			c.Close()
			return err
		}
		owned = a.studioOwnsRelay
		if a.engine.Status().Input == "IDLE" {
			if err := a.armRelay(); err != nil {
				c.Close()
				return err
			}
			owned = true
		}
		// Transfer standby ownership to the new binding without dropping its socket.
		a.studioOwnsRelay = false
	}
	a.disconnectStudio()
	a.studio = c
	a.studioOwnsRelay = owned
	a.mu.Lock()
	a.studioStatus = StudioStatus{Connected: true, Linked: r.Link, Port: r.Port}
	a.mu.Unlock()
	if active && a.store.Settings().Automation.ChatOnArm {
		a.connectEnabled()
	}
	a.studioWatch.Go(func() { a.studioEvents(c) })
	return nil
}
func (a *App) studioEvents(c *obs.Client) {
	for {
		select {
		case <-a.root.Done():
			return
		case <-c.Done():
			a.studioLost(c)
			return
		case state, ok := <-c.Events():
			if !ok {
				a.studioLost(c)
				return
			}
			a.op.Lock()
			if a.studio == c && a.studioStatus.Linked && a.root.Err() == nil {
				switch state {
				case obs.Starting, obs.Started:
					if a.store.Settings().Automation.ChatOnArm {
						a.connectEnabled()
					}
				case obs.Stopped:
					// RTMP ends current outputs when the publisher disconnects.
					// Keep the socket open before OBS's next connection attempt.
					if a.studioOwnsRelay {
						a.stopAutoJobs()
					}
				}
			}
			a.op.Unlock()
		}
	}
}
func (a *App) studioLost(c *obs.Client) {
	a.op.Lock()
	defer a.op.Unlock()
	if a.studio != c {
		return
	}
	a.studio = nil
	a.releaseStudioRelay()
	a.mu.Lock()
	a.studioStatus = StudioStatus{Detail: "OBS WebSocket 连接已结束，请重新绑定"}
	a.mu.Unlock()
}
func (a *App) disconnectStudio() {
	if a.studio != nil {
		a.studio.Close()
		a.studio = nil
	}
	a.releaseStudioRelay()
	a.mu.Lock()
	a.studioStatus = StudioStatus{}
	a.mu.Unlock()
}
func (a *App) releaseStudioRelay() {
	if a.studioOwnsRelay && a.engine.StopIfUnpublished() {
		a.stopAutoJobs()
	}
	a.studioOwnsRelay = false
}
func (a *App) Unpair() { a.op.Lock(); defer a.op.Unlock(); a.disconnectStudio() }
func (a *App) InspectStudio(ctx context.Context) (obs.Diagnostics, error) {
	a.op.Lock()
	defer a.op.Unlock()
	if a.studio == nil {
		return obs.Diagnostics{}, errors.New("请先绑定本机 OBS")
	}
	return a.studio.Inspect(ctx)
}
func (a *App) ConfigureStudio(ctx context.Context) error {
	a.op.Lock()
	defer a.op.Unlock()
	if a.studio == nil {
		return errors.New("请先绑定本机 OBS")
	}
	key, err := a.store.Get("obs/key")
	if err != nil {
		return err
	}
	return a.studio.Configure(ctx, a.store.Settings().Port, key)
}
func (a *App) WriteProfile(expected string) (string, error) {
	a.op.Lock()
	defer a.op.Unlock()
	key, err := a.store.Get("obs/key")
	if err != nil {
		return "", err
	}
	return obs.ConfigureProfile(expected, a.store.Settings().Port, key)
}

// Automatic disconnects affect only sessions that this controller opened.
func (a *App) connectEnabled() {
	for _, t := range a.store.Settings().Targets {
		if !t.Enabled || a.manualStop[t.ID] {
			continue
		}
		a.mu.Lock()
		busy := a.jobs[t.ID] != nil
		a.mu.Unlock()
		if busy {
			continue
		}
		if err := a.chatAction(t.ID, "connect", false); err != nil {
			a.mu.Lock()
			a.states[t.ID] = State{"ACTION_REQUIRED", err.Error()}
			a.mu.Unlock()
		} else {
			a.autoJobs[t.ID] = true
		}
	}
}
func (a *App) stopAutoJobs() {
	for id := range a.autoJobs {
		a.stopJob(id)
		delete(a.autoJobs, id)
	}
}
func (a *App) watchInput() {
	tick := time.NewTicker(500 * time.Millisecond)
	defer tick.Stop()
	receiving := false
	var nextDiscovery time.Time
	for {
		select {
		case <-a.root.Done():
			return
		case <-tick.C:
			if !time.Now().Before(nextDiscovery) {
				now := time.Now()
				a.Events.Expire(now)
				a.emoteCache.Load().Expire(now)
				nextDiscovery = time.Now().Add(15 * time.Second)
				a.op.Lock()
				for _, t := range a.store.Settings().Targets {
					a.mu.Lock()
					idle := a.jobs[t.ID] == nil && a.states[t.ID].State == "DISCONNECTED"
					a.mu.Unlock()
					if t.AutoLive && idle && !a.manualStop[t.ID] && a.root.Err() == nil {
						if err := a.chatAction(t.ID, "connect", false); err != nil {
							a.mu.Lock()
							a.states[t.ID] = State{"ACTION_REQUIRED", err.Error()}
							a.mu.Unlock()
						}
					}
				}
				a.op.Unlock()
			}
			now := a.engine.Status().Input == "RECEIVING"
			if now == receiving {
				continue
			}
			receiving = now
			a.op.Lock()
			prefs := a.store.Settings().Automation
			if prefs.ChatOnInput && a.root.Err() == nil {
				if now && a.engine.Status().Input == "RECEIVING" {
					a.connectEnabled()
				} else if !prefs.ChatOnArm {
					a.stopAutoJobs()
				}
			}
			a.op.Unlock()
		}
	}
}
func (a *App) SetAutomation(prefs config.Automation) error {
	a.op.Lock()
	defer a.op.Unlock()
	s := a.store.Settings()
	s.Automation = prefs
	return a.store.Update(&s, nil, false)
}

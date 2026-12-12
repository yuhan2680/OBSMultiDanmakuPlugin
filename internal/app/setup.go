package app

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/chat"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/config"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/livecheck"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/media"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/platform/twitch"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/platform/youtube"
)

// A profile switch cancels and joins its workers while holding this lock. A
// worker committing a fetched key must be able to abandon its place in line.
type commandLock chan struct{}

func (m commandLock) Lock()   { m <- struct{}{} }
func (m commandLock) Unlock() { <-m }
func (m commandLock) lockContext(ctx context.Context) bool {
	select {
	case m <- struct{}{}:
		if ctx.Err() == nil {
			return true
		}
		m.Unlock()
	case <-ctx.Done():
	}
	return false
}

type SetupStatus struct {
	Stage       string `json:"stage"`
	IngestSaved bool   `json:"ingestSaved"`
	Detail      string `json:"detail,omitempty"`
}

type browserAuth func(context.Context, chat.Config, string, func(string) error, <-chan chat.Callback) error
type setupProvider struct {
	authorize browserAuth
	ingest    func(context.Context, chat.Config) (base, key, room string, err error)
	source    func(config.Target) (source, bool)
}

var setupProviders = map[string]setupProvider{
	"youtube": {youtube.Authorize, func(ctx context.Context, c chat.Config) (string, string, string, error) {
		return youtube.ResolveIngest(ctx, c, c.Room)
	}, sourceFor},
	"twitch": {twitch.Authorize, func(ctx context.Context, c chat.Config) (string, string, string, error) {
		base, key, err := twitch.Ingest(ctx, c)
		return base, key, c.Room, err
	}, sourceFor},
}

func (a *App) authorizeJob(ctx context.Context, id string, j *job, c chat.Config, authorize browserAuth, temporary bool) error {
	open := a.launch
	if open == nil {
		return fmt.Errorf("无法打开系统浏览器，请检查默认浏览器：%w", chat.ErrAction)
	}
	if id == "twitch" {
		open = j.callback.Browser(open)
	}
	redirect := fmt.Sprintf("http://localhost:%d/oauth/%s", a.uiPort, id)
	// The provider calls Save under the per-platform token mutex. Stage the
	// grant until it returns, so we can take op before the token mutex in
	// the same order as every other account edit. Failed or cancelled flows
	// cannot replace a working grant or its associated ingest information.
	var grant string
	c.Save = func(name, value string) error {
		if name != "token" || value == "" || grant != "" {
			return errors.New("无效的凭据字段")
		}
		grant = value
		return ctx.Err()
	}
	if err := authorize(ctx, c, redirect, open, j.callback.Replies()); err != nil {
		return err
	}
	if grant == "" {
		return fmt.Errorf("请在设置中先完成平台授权：%w", chat.ErrAction)
	}
	if !a.op.lockContext(ctx) {
		return ctx.Err()
	}
	defer a.op.Unlock()
	c.TokenMutex.Lock()
	defer c.TokenMutex.Unlock()
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := a.replaceOAuthAccess(id, grant, temporary); err != nil {
		return err
	}
	a.Check.Record(id, livecheck.Grant)
	return nil
}

// BeginSetup starts an operator-requested setup for the current profile. All
// subsequent progress is public status metadata; credentials stay in the vault.
func (a *App) BeginSetup(profileID, platform string, ingest, connect, sessionOnly bool) error {
	return a.setupForRoom(profileID, "", platform, nil, ingest, connect, sessionOnly)
}

// BeginRoomSetup binds a browser continuation to the room shown in its tab.
func (a *App) BeginRoomSetup(profileID, platform, expectedRoom string, ingest, connect, sessionOnly bool) error {
	return a.BeginRoomSetupAt(profileID, "", platform, expectedRoom, ingest, connect, sessionOnly)
}

func (a *App) BeginRoomSetupAt(profileID, revision, platform, expectedRoom string, ingest, connect, sessionOnly bool) error {
	return a.setupForRoom(profileID, revision, platform, &expectedRoom, ingest, connect, sessionOnly)
}

func (a *App) setupForRoom(profileID, revision, platform string, expectedRoom *string, ingest, connect, sessionOnly bool) error {
	provider, ok := setupProviders[platform]
	if !ok {
		return errors.New("此平台未提供浏览器授权设置")
	}
	return a.beginSetupAt(profileID, revision, platform, expectedRoom, ingest, connect, sessionOnly, provider)
}

func (a *App) beginSetup(profileID, id string, expectedRoom *string, ingest, connect, sessionOnly bool, provider setupProvider) error {
	return a.beginSetupAt(profileID, "", id, expectedRoom, ingest, connect, sessionOnly, provider)
}

func (a *App) beginSetupAt(profileID, revision, id string, expectedRoom *string, ingest, connect, sessionOnly bool, provider setupProvider) error {
	a.op.Lock()
	defer a.op.Unlock()
	if err := a.checkRevision(revision); err != nil {
		return err
	}
	if err := a.checkProfile(profileID); err != nil {
		return err
	}
	if !ingest && !connect {
		return errors.New("请选择获取推流信息或连接聊天")
	}
	t := a.store.Settings().Get(id)
	if expectedRoom != nil && t.Room != *expectedRoom {
		return errors.New("频道或直播间已更改，请重新打开平台设置")
	}
	if t.ClientID == "" {
		return errors.New("请先在平台设置中填写 OAuth Client ID")
	}
	adapter, ok := provider.source(t)
	if !ok {
		return errors.New("该协议当前不可用，请检查平台接入说明")
	}
	token, err := a.store.Get(id + "/token")
	if err != nil && !errors.Is(err, config.ErrMissing) {
		return err
	}
	a.mu.Lock()
	previous := a.jobs[id]
	restoreChat := !connect && previous != nil && previous.chat
	a.mu.Unlock()
	a.stopJob(id)
	authorize := token == ""
	t.IngestAccess = t.IngestAccess || ingest
	if connect {
		delete(a.autoJobs, id)
		delete(a.manualStop, id)
	}
	if authorize {
		a.resetEmotes()
		a.changeRecipient(id)
		a.Events.ForgetSource(id)
	}
	ctx, j, report := a.newJob(id, restoreChat)
	phaseCtx, endPhase := context.WithCancel(ctx)
	if ingest {
		j.cancelIngest = endPhase
	}
	tokenTemporary := a.store.Temporary(id + "/token")
	if authorize {
		tokenTemporary = sessionOnly
	}
	c := a.credentials(phaseCtx, t, tokenTemporary)
	progress := func(stage string, saved bool, detail string) {
		a.mu.Lock()
		defer a.mu.Unlock()
		if a.jobs[id] == j && ctx.Err() == nil {
			a.setups[id] = SetupStatus{stage, saved, detail}
		}
	}
	stage := "connecting"
	if authorize {
		stage = "authorizing"
		report("AUTHORIZING", "")
	} else if ingest {
		stage = "fetching"
	}
	progress(stage, false, "")
	go func() {
		defer a.finishJob(id, j)
		defer endPhase()
		if restoreChat {
			defer func() {
				if ctx.Err() != nil {
					return
				}
				current := a.store.Settings().Get(id)
				creds := a.credentials(ctx, current, a.store.Temporary(id+"/token"))
				a.runChat(ctx, current, creds, adapter, report)
			}()
		}
		fail := func(err error, fallback string) {
			detail := safeDetail(err, fallback)
			if phaseCtx.Err() != nil && ctx.Err() == nil {
				detail = "取流设置已取消"
			}
			progress("error", false, detail)
			report("ACTION_REQUIRED", detail)
		}
		grant := func() bool {
			progress("authorizing", false, "")
			report("AUTHORIZING", "")
			c = a.credentials(phaseCtx, t, sessionOnly)
			err := a.authorizeJob(phaseCtx, id, j, c, provider.authorize, sessionOnly)
			if err != nil {
				fail(err, "授权失败，请检查应用设置并重新授权")
				return false
			}
			a.changeRecipient(id)
			if phaseCtx.Err() != nil {
				fail(phaseCtx.Err(), "取流设置已取消")
				return false
			}
			return true
		}
		if authorize && !grant() {
			return
		}
		if phaseCtx.Err() != nil {
			fail(phaseCtx.Err(), "取流设置已取消")
			return
		}
		if ingest {
			fetch := func() (string, string, string, error) {
				progress("fetching", false, "")
				report("DISCONNECTED", "")
				fetchCtx, cancel := context.WithTimeout(phaseCtx, time.Minute)
				defer cancel()
				return provider.ingest(fetchCtx, c)
			}
			base, key, room, err := fetch()
			// Twitch validates the actual token scopes. An old checkbox is
			// insufficient to establish either consent or the need to sign in.
			if !authorize && phaseCtx.Err() == nil && errors.Is(err, twitch.ErrMissingScope) {
				a.resetEmotes()
				a.changeRecipient(id)
				a.Events.ForgetSource(id)
				if !grant() {
					return
				}
				base, key, room, err = fetch()
			}
			if err == nil {
				err = a.saveSetupIngest(phaseCtx, profileID, id, base, key, room, sessionOnly)
			}
			if err != nil {
				fail(err, "无法获取推流信息，请检查频道授权和推流设置")
				return
			}
			t.Room, c.Room = room, room
		}
		if !connect {
			progress("done", true, "")
			report("DISCONNECTED", "")
			return
		}
		progress("connecting", ingest, "")
		endPhase()
		c = a.credentials(ctx, t, a.store.Temporary(id+"/token"))
		a.mu.Lock()
		j.chat = true
		a.mu.Unlock()
		connected := false
		a.runChat(ctx, t, c, adapter, func(state, detail string) {
			report(state, detail)
			if connected {
				return
			}
			switch state {
			case "CONNECTED":
				connected = true
				progress("done", ingest, "")
			case "ACTION_REQUIRED", "ENDED":
				progress("error", ingest, detail)
			case "RETRY_WAIT":
				progress("connecting", ingest, detail)
			}
		})
	}()
	return nil
}

func (a *App) saveSetupIngest(ctx context.Context, profileID, id, base, key, room string, sessionOnly bool) error {
	if strings.TrimSpace(key) == "" || media.ValidateTarget(id, base, key) != nil {
		return errors.New("平台返回了无效的推流地址或密钥")
	}
	if !a.op.lockContext(ctx) {
		return ctx.Err()
	}
	defer a.op.Unlock()
	if err := a.checkProfile(profileID); err != nil {
		return err
	}
	settings := a.store.Settings()
	roomChanged := false
	for i := range settings.Targets {
		if settings.Targets[i].ID == id {
			roomChanged = settings.Targets[i].Room != room
			settings.Targets[i].IngestAccess = true
			settings.Targets[i].Room = room
		}
	}
	// An armed session keeps its current destination. Target() and armRelay()
	// load these records on the next explicit enable/start.
	if err := a.store.SaveOAuthIngest(&settings, id, base, key, sessionOnly); err != nil {
		return err
	}
	a.Check.Record(id, livecheck.Ingest)
	if roomChanged {
		a.changeRecipient(id)
		a.Events.ForgetSource(id)
	}
	return nil
}

// Cancel an unfinished setup without stopping an established manual chat.
// The caller holds op.
func (a *App) cancelSetup(id string) {
	a.mu.Lock()
	stage := a.setups[id].Stage
	a.mu.Unlock()
	if stage == "authorizing" || stage == "fetching" || stage == "connecting" {
		a.stopJob(id)
	}
}

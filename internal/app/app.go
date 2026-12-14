package app

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"math/rand/v2"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/chat"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/config"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/diagnostics"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/emotes"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/livecheck"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/media"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/obs"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/overlay"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/platform/oauth"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/platform/twitch"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/platform/youtube"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/rooms"
)

type State struct {
	State  string `json:"state"`
	Detail string `json:"detail,omitempty"`
}
type job struct {
	local          LocalPair
	browserSession string
	browserRoom    string
	browserPulse   chan struct{}
	cancelIngest   context.CancelFunc // only the setup phase; guarded by op
	chat           bool               // an active chat, or one to restore after ingest-only setup; guarded by mu
	cancel         context.CancelFunc
	done           chan struct{}
	callback       *oauth.CallbackReceiver
}
type App struct {
	kick            *kickTransfer           // separate from the chat job, guarded by op
	kickStatus      KickStatus              // non-sensitive SSE state, guarded by mu
	kickReply       *oauth.CallbackReceiver // guarded by mu
	kickWatch       sync.WaitGroup
	creators        map[string]*creatorSession // grants and temporary outputs, guarded by op
	creatorStatus   map[string]CreatorStatus   // sanitized copies, guarded by mu
	Check           *livecheck.Tracker         // nil outside an isolated -live-check session
	op              commandLock                // setup commits acquire it with a cancellable context
	mu              sync.Mutex                 // session generations and chat state
	root            context.Context
	cancel          context.CancelFunc
	store           *config.Store
	uiPort          int
	engine          *media.Engine
	Events          *chat.Buffer
	emoteCache      atomic.Pointer[emotes.Cache]
	jobs            map[string]*job
	states          map[string]State
	recipients      map[string]string // revisions of the current room/account, guarded by mu
	tokens          map[string]*sync.Mutex
	setupErrors     map[string]string
	setups          map[string]SetupStatus // guarded by mu
	launch          func(string) error
	Overlay         *overlay.Manager
	studio          *obs.Client     // guarded by op
	studioOwnsRelay bool            // guarded by op; the binding opened the local listener
	studioStatus    StudioStatus    // guarded by mu
	autoJobs        map[string]bool // guarded by op, only jobs created by an automatic trigger
	manualStop      map[string]bool
	inputWatch      sync.WaitGroup
	studioWatch     sync.WaitGroup
	bili            *biliSession // guarded by op, never stored in the profile
	biliStatus      BiliStatus   // snapshot guarded by mu
	biliWatch       sync.WaitGroup
	projectChecks   map[string]string // pending per-profile end checks, guarded by mu
}

func New(store *config.Store, launch func(string) error) *App {
	return NewAtPort(store, launch, config.UIPort)
}

func NewAtPort(store *config.Store, launch func(string) error, port int) *App {
	ctx, cancel := context.WithCancel(context.Background())
	a := &App{op: make(commandLock, 1), setups: map[string]SetupStatus{}, root: ctx, cancel: cancel, store: store, uiPort: port, engine: media.New(), Events: chat.NewBuffer(), jobs: map[string]*job{}, states: map[string]State{}, setupErrors: map[string]string{}, launch: launch}
	a.emoteCache.Store(emotes.New())
	// The desktop thread must never wait for a.op: config updates can
	// synchronously close the last pane while holding that lock.
	a.Overlay = overlay.NewWithEmotes(a.Events, store.Directory(), a.emoteCache.Load)
	a.creators = make(map[string]*creatorSession)
	a.creatorStatus = make(map[string]CreatorStatus)
	a.autoJobs = map[string]bool{}
	a.manualStop = map[string]bool{}
	a.tokens = map[string]*sync.Mutex{}
	a.recipients = map[string]string{}
	for _, id := range config.IDs {
		a.recipients[id] = config.Random()
		a.tokens[id] = new(sync.Mutex)
		a.states[id] = State{"DISCONNECTED", ""}
	}
	if store.LiveCheck() {
		a.Check = livecheck.New(time.Now())
		a.inputWatch.Go(a.watchCheck)
	}
	a.inputWatch.Go(a.watchInput)
	return a
}
func (a *App) Status() map[string]any {
	for {
		profileID := a.store.Profiles().Active
		state := a.status(profileID)
		if profileID == a.store.Profiles().Active {
			return state
		}
	}
}

func (a *App) status(profileID string) map[string]any {
	settings := a.store.Settings()
	rooms := make(map[string]string, len(settings.Targets))
	for _, t := range settings.Targets {
		rooms[t.ID] = t.Room
	}
	m := a.engine.Status()
	a.mu.Lock()
	states := make(map[string]State, len(a.states))
	for k, v := range a.states {
		states[k] = v
	}
	for id, detail := range a.setupErrors {
		m.Targets[id] = media.TargetStatus{State: "ACTION_REQUIRED", Error: detail}
	}
	setups := maps.Clone(a.setups)
	studio := a.studioStatus
	bili := a.biliStatus
	projectCheck := ""
	if t := settings.Get("bilibili"); t.Mode != "web" {
		projectCheck = a.projectChecks[profileID]
		if projectCheck != "" && a.jobs["bilibili"] == nil {
			states["bilibili"] = State{"ACTION_REQUIRED", checkBiliProject}
		}
	}
	creatorStatus := func(id string) CreatorStatus {
		status := a.creatorStatus[id]
		if status.Room != settings.Extra[id] || settings.ExtraMode(id) != "official" {
			return CreatorStatus{}
		}
		return status
	}
	twit, cz, ci, vk := creatorStatus(twitID), creatorStatus(czID), creatorStatus(ciID), creatorStatus(vkID)
	kick := a.kickStatus
	a.mu.Unlock()
	mix, until := a.Events.MixStatus()
	emoteCache := a.EmoteCache()
	return map[string]any{"biliProjectCheck": projectCheck, "biliLive": bili, "configRevision": a.store.Revision(), "emoteSession": emoteCache.Session, "emoteRevision": emoteCache.Expire(time.Now()), "youtubeMixCandidate": a.Events.MixCandidate(), "youtubeMixSession": mix, "youtubeMixUntil": until, "profileID": profileID, "extraRooms": settings.Extra, "extraModes": settings.ExtraModes, "extraReady": a.extraReady(settings), "rooms": rooms, "armed": m.Input != "IDLE", "obsURL": fmt.Sprintf("rtmp://127.0.0.1:%d/live", settings.Port),
		"kickOutput": kick, "twitcasting": twit, "chzzk": cz, "cime": ci, "vklive": vk, "input": map[string]any{"state": m.Input, "error": m.Error, "bitrate": m.InputBitrate, "codec": m.Codec, "uptime": m.Uptime}, "outputs": m.Targets, "chats": states, "setups": setups, "studio": studio}
}

func (a *App) Diagnostics() diagnostics.Report {
	m := a.engine.Status()
	a.mu.Lock()
	defer a.mu.Unlock()
	chats := map[string]string{}
	for id, s := range a.states {
		chats[id] = s.State
	}
	for id := range a.setupErrors {
		m.Targets[id] = media.TargetStatus{State: "ACTION_REQUIRED"}
	}
	return diagnostics.Capture(m, chats)
}

type TargetForm struct {
	config.Target
	SecretRevision string            `json:"secretRevision,omitempty"`
	OAuthIngest    map[string]bool   `json:"oauthIngest,omitempty"`
	Recipient      string            `json:"recipient,omitempty"`
	Protocols      []Protocol        `json:"protocols,omitempty"`
	Has            map[string]bool   `json:"has,omitempty"`
	Secrets        map[string]string `json:"secrets,omitempty"`
}
type Form struct {
	// Read-only projection for the console. Custom target mutations go
	// through the revision-checked destination commands.
	Destinations  []Destination      `json:"destinations,omitempty"`
	OBSRevision   string             `json:"obsRevision,omitempty"`
	Revision      string             `json:"revision,omitempty"`
	ExpectedRooms map[string]string  `json:"expectedRooms,omitempty"`
	ProfileID     string             `json:"profileID,omitempty"`
	Version       int                `json:"version"`
	Port          int                `json:"port"`
	Targets       []TargetForm       `json:"targets"`
	SessionOnly   bool               `json:"sessionOnly,omitempty"`
	Automation    *config.Automation `json:"automation,omitempty"`
}

func (a *App) Form() Form {
	a.op.Lock()
	defer a.op.Unlock()
	s := a.store.Settings()
	f := Form{ProfileID: a.store.Profiles().Active, ExpectedRooms: make(map[string]string, len(s.Targets)), Version: s.Version, Port: s.Port, Automation: &s.Automation}
	f.Revision = a.store.Revision()
	f.SessionOnly = a.store.LiveCheck()
	f.OBSRevision = a.store.SecretRevision("obs")
	f.Destinations = a.destinations(s.Custom)
	for _, t := range s.Targets {
		f.ExpectedRooms[t.ID] = t.Room
		has := map[string]bool{}
		for _, k := range config.SecretNames(t.ID) {
			has[k] = a.store.Has(t.ID + "/" + k)
		}
		a.mu.Lock()
		recipient := a.recipients[t.ID]
		a.mu.Unlock()
		f.Targets = append(f.Targets, TargetForm{Target: t, Has: has, SecretRevision: a.store.SecretRevision(t.ID), OAuthIngest: a.store.OAuthIngestFields(t.ID), Recipient: recipient, Protocols: protocolsFor(t.ID)})
	}
	return f
}

type endpoint struct{ url, key string }

func (a *App) checkRevision(expected string) error {
	if expected != "" && expected != a.store.Revision() {
		return errors.New("设置已更新，请载入最新设置后再操作。")
	}
	return nil
}

func (a *App) applyTarget(id string, ep endpoint, enabled bool) error {
	err := a.engine.SetTarget(id, ep.url, ep.key, enabled)
	a.mu.Lock()
	defer a.mu.Unlock()
	delete(a.setupErrors, id)
	return err
}

func (a *App) endpoint(id string, edits map[string]string) (endpoint, error) {
	get := func(name string) (string, error) {
		k := id + "/" + name
		if v, ok := edits[k]; ok {
			return v, nil
		}
		v, err := a.store.Get(k)
		if errors.Is(err, config.ErrMissing) {
			return "", nil
		}
		return v, err
	}
	u, err := get("ingestURL")
	if err != nil {
		return endpoint{}, err
	}
	key, err := get("streamKey")
	return endpoint{u, key}, err
}
func (a *App) Configure(f Form) error {
	_, err := a.SaveForm(f)
	return err
}

func (a *App) SaveForm(f Form) (string, error) {
	a.op.Lock()
	defer a.op.Unlock()
	if err := a.configure(f); err != nil {
		return "", err
	}
	return a.store.Revision(), nil
}

func (a *App) configure(f Form) error {
	old := a.store.Settings()
	if f.ProfileID != "" && f.ProfileID != a.store.Profiles().Active {
		return errors.New("当前直播方案已更改，请重新打开设置")
	}
	if err := a.checkRevision(f.Revision); err != nil {
		return err
	}
	if f.ExpectedRooms != nil {
		if len(f.ExpectedRooms) != len(config.IDs) {
			return errors.New("平台房间列表不完整，请重新打开设置")
		}
		for _, id := range config.IDs {
			if room, ok := f.ExpectedRooms[id]; !ok || room != old.Get(id).Room {
				return errors.New("频道或直播间已更改，请重新打开平台设置")
			}
		}
	}
	if f.Port == a.uiPort {
		return errors.New("推流与控制台必须使用不同端口")
	}
	if f.Port != old.Port && a.engine.Status().Input != "IDLE" {
		return errors.New("请先停止转推，再更改本机端口")
	}
	next := config.Settings{Version: f.Version, Port: f.Port, Automation: old.Automation, Custom: old.Custom, Extra: old.Extra, ExtraModes: old.ExtraModes}
	if f.Automation != nil {
		next.Automation = *f.Automation
	}
	edits := map[string]string{}
	chatChanged := map[string]bool{}
	resetEmotes := false
	mediaChanged := map[string]bool{}
	endpoints := map[string]endpoint{}
	for _, t := range f.Targets {
		prev := old.Get(t.ID)
		next.Targets = append(next.Targets, t.Target)
		chatChanged[t.ID] = t.Room != prev.Room || t.AppID != prev.AppID || t.Approved != prev.Approved || t.DirectReadApproved != prev.DirectReadApproved || t.ClientID != prev.ClientID || t.RESTFallback != prev.RESTFallback || t.Mode != prev.Mode || t.SendEnabled != prev.SendEnabled || t.PublicAPIKey != prev.PublicAPIKey || t.AutoLive != prev.AutoLive
		if (prev.ClientID != t.ClientID || prev.SendEnabled != t.SendEnabled || t.ID == "twitch" && (t.Mode == "irc") != (prev.Mode == "irc")) && t.ID != "bilibili" {
			edits[t.ID+"/token"] = ""
		}
		if t.ID == "bilibili" && t.Room != prev.Room {
			edits["bilibili/webEndpoint"] = ""
			edits["bilibili/webToken"] = ""
		}
		mediaChanged[t.ID] = t.Enabled != prev.Enabled
		for name, v := range t.Secrets {
			if !slices.Contains(config.SecretNames(t.ID), name) || name == "token" {
				return errors.New("未知的凭据字段")
			}
			if name == "streamKey" || name == "ingestURL" {
				v = strings.TrimSpace(v)
			}
			if v == "" {
				continue
			}
			edits[t.ID+"/"+name] = v
			if name == "streamKey" || name == "ingestURL" {
				mediaChanged[t.ID] = true
			} else {
				chatChanged[t.ID] = true
			}
		}
		resetEmotes = resetEmotes || chatChanged[t.ID]
		if raw := edits[t.ID+"/ingestURL"]; raw != "" {
			base, key, err := media.SplitIngest(t.ID, raw, edits[t.ID+"/streamKey"] == "")
			if err != nil {
				return err
			}
			edits[t.ID+"/ingestURL"] = base
			if key != "" {
				edits[t.ID+"/streamKey"] = key
			}
		}
		if t.ClientID != prev.ClientID && a.discardFetchedFields(t.ID, edits) {
			next.Targets[len(next.Targets)-1].Enabled = false
			mediaChanged[t.ID] = true
		}
	}
	if a.bili != nil && mediaChanged["bilibili"] {
		return errLiveBusy
	}
	if err := next.Validate(); err != nil {
		return err
	}
	for _, t := range next.Targets {
		if !mediaChanged[t.ID] {
			continue
		}
		ep, err := a.endpoint(t.ID, edits)
		if err != nil {
			return err
		}
		if t.Enabled || ep.url != "" && ep.key != "" {
			if err = media.ValidateTarget(t.ID, ep.url, ep.key); err != nil {
				return err
			}
		}
		endpoints[t.ID] = ep
	}
	for _, id := range config.IDs {
		if mediaChanged[id] && !chatChanged[id] {
			a.cancelSetup(id)
		}
		if chatChanged[id] {
			a.stopJob(id)
			a.Events.ForgetSource(id)
			delete(a.manualStop, id)
		}
	}
	if err := a.store.Update(&next, edits, f.SessionOnly); err != nil {
		return err
	}
	if resetEmotes {
		a.resetEmotes()
	}
	for _, t := range next.Targets {
		if old.Get(t.ID).IngestAccess && !t.IngestAccess {
			a.mu.Lock()
			if j := a.jobs[t.ID]; j != nil && j.cancelIngest != nil {
				j.cancelIngest()
			}
			a.mu.Unlock()
		}
		if chatChanged[t.ID] {
			a.changeRecipient(t.ID)
		}
		if ep, ok := endpoints[t.ID]; ok {
			if err := a.applyTarget(t.ID, ep, t.Enabled); err != nil {
				return err
			}
		}
	}
	return nil
}
func (a *App) Rotate(temporary bool) (string, error) {
	key, _, err := a.RotateAt("", "", temporary)
	return key, err
}
func (a *App) RotateAt(profileID, revision string, temporary bool) (string, string, error) {
	a.op.Lock()
	defer a.op.Unlock()
	if err := a.checkSettings(profileID, revision); err != nil {
		return "", "", err
	}
	if a.engine.Status().Input != "IDLE" {
		return "", "", errors.New("请先停止转推，再生成新的 OBS 密钥")
	}
	key := config.Random()
	if err := a.store.Update(nil, map[string]string{"obs/key": key}, temporary); err != nil {
		return "", "", err
	}
	return key, a.store.Revision(), nil
}
func (a *App) Session(start bool) error {
	return a.SessionAt("", "", start)
}
func (a *App) SessionAt(profileID, revision string, start bool) error {
	a.op.Lock()
	defer a.op.Unlock()
	if start {
		if err := a.checkSettings(profileID, revision); err != nil {
			return err
		}
	}
	if !start {
		// An explicit stop must win over OBS notifications already in flight.
		a.mu.Lock()
		a.studioStatus.Linked = false
		a.mu.Unlock()
		a.studioOwnsRelay = false
		a.engine.Stop()
		for _, id := range config.IDs {
			a.cancelSetup(id)
		}
		a.stopAutoJobs()
		return nil
	}
	idle := a.engine.Status().Input == "IDLE"
	if idle {
		if err := a.armRelay(); err != nil {
			return err
		}
	}
	if (idle || a.studioOwnsRelay) && a.store.Settings().Automation.ChatOnArm {
		a.connectEnabled()
	}
	a.studioOwnsRelay = false
	return nil
}

func (a *App) armRelay() error {
	cfg := a.store.Settings()
	key, err := a.store.Get("obs/key")
	if err != nil {
		if errors.Is(err, config.ErrMissing) {
			return errors.New("请先生成本机推流密钥并复制到 OBS")
		}
		return err
	}
	for _, t := range cfg.Targets {
		if !t.Enabled {
			continue
		}
		ep, err := a.endpoint(t.ID, nil)
		if err == nil {
			err = a.applyTarget(t.ID, ep, true)
		}
		if err != nil {
			// A session-only key can disappear on restart. Keep the other
			// destinations available while the operator reconfigures this one.
			_ = a.engine.SetTarget(t.ID, "", "", false)
			a.mu.Lock()
			a.setupErrors[t.ID] = err.Error()
			a.mu.Unlock()
		}
	}
	a.armCustom(cfg.Custom)
	if err = a.engine.Start(cfg.Port, key); err != nil {
		return err
	}
	if a.Check != nil {
		a.Check.Listen(cfg.Port)
	}
	clear(a.manualStop)
	return nil
}
func (a *App) Target(id string, start bool) error {
	return a.TargetAt("", "", id, start)
}

func (a *App) checkSettings(profileID, revision string) error {
	if profileID != "" {
		if err := a.checkProfile(profileID); err != nil {
			return err
		}
	}
	return a.checkRevision(revision)
}
func (a *App) TargetAt(profileID, revision, id string, start bool) error {
	a.op.Lock()
	defer a.op.Unlock()
	// Always allow a stop on the same profile, even from a stale tab.
	if !start {
		revision = ""
	}
	if err := a.checkSettings(profileID, revision); err != nil {
		return err
	}
	if a.bili != nil && id == "bilibili" {
		return errLiveBusy
	}
	s := a.store.Settings()
	ep := endpoint{}
	if start {
		var err error
		ep, err = a.endpoint(id, nil)
		if err != nil {
			return err
		}
		if err = media.ValidateTarget(id, ep.url, ep.key); err != nil {
			return err
		}
	}
	for i := range s.Targets {
		if s.Targets[i].ID == id {
			s.Targets[i].Enabled = start
		}
	}
	if err := a.store.Update(&s, nil, false); err != nil {
		return err
	}
	return a.applyTarget(id, ep, start)
}
func (a *App) ClearSecrets(profileID, id string) error {
	return a.ClearSecretsAt(profileID, "", id)
}
func (a *App) ClearSecretsAt(profileID, revision, id string) error {
	a.op.Lock()
	defer a.op.Unlock()
	if err := a.checkRevision(revision); err != nil {
		return err
	}
	if err := a.checkProfile(profileID); err != nil {
		return err
	}
	if a.bili != nil && id == "bilibili" {
		return errLiveBusy
	}
	a.stopJob(id)
	s := a.store.Settings()
	changes := map[string]string{}
	for _, n := range config.SecretNames(id) {
		changes[id+"/"+n] = ""
	}
	for i := range s.Targets {
		if s.Targets[i].ID == id {
			s.Targets[i].Enabled = false
		}
	}
	if err := a.store.Update(&s, changes, false); err != nil {
		return err
	}
	a.resetEmotes()
	a.changeRecipient(id)
	a.Events.ForgetSource(id)
	a.manualStop[id] = true
	delete(a.autoJobs, id)
	return a.applyTarget(id, endpoint{}, false)
}
func (a *App) stopJob(id string) {
	a.mu.Lock()
	j := a.jobs[id]
	a.mu.Unlock()
	if j != nil {
		j.cancel()
		<-j.done
	}
	a.mu.Lock()
	if a.states[id].State == "CONNECTED" {
		a.Check.Record(id, livecheck.ChatInterrupted)
	}
	a.states[id] = State{"DISCONNECTED", ""}
	delete(a.setups, id)
	a.mu.Unlock()
}
func (a *App) Chat(profileID, id, action string, temporary bool) error {
	return a.ChatAt(profileID, "", id, action, temporary)
}
func (a *App) ChatAt(profileID, revision, id, action string, temporary bool) error {
	a.op.Lock()
	defer a.op.Unlock()
	if err := a.checkRevision(revision); err != nil {
		return err
	}
	if err := a.checkProfile(profileID); err != nil {
		return err
	}
	if action != "clear" {
		delete(a.autoJobs, id)
	}
	if action == "disconnect" || action == "revoke" {
		a.manualStop[id] = true
	} else if action == "connect" || action == "begin" || action == "device" {
		delete(a.manualStop, id)
	}
	return a.chatAction(id, action, temporary)
}
func (a *App) chatAction(id, action string, temporary bool) error {
	if action == "clear" {
		a.Events.Clear(id)
		return nil
	}
	if action == "disconnect" {
		a.stopJob(id)
		return nil
	}
	t := a.store.Settings().Get(id)
	adapter, ok := sourceFor(t)
	if !ok {
		return errors.New("该协议当前不可用，请检查平台接入说明")
	}
	if id == "bilibili" {
		if action != "connect" {
			return errors.New("哔哩哔哩通过身份码授权")
		}
		if t.Mode != "web" && !t.Approved {
			return errors.New("请先确认自己的获批开放平台应用允许本机直连")
		}
	}
	if action != "connect" && action != "begin" && action != "revoke" && !(action == "device" && id == "twitch") {
		return errors.New("未知操作")
	}
	a.stopJob(id)
	if id == "bilibili" && t.Mode != "web" && a.needsProjectCheck() {
		return errors.New(checkBiliProject)
	}
	if action == "begin" || action == "revoke" || action == "device" {
		a.resetEmotes()
		a.changeRecipient(id)
		a.Events.ForgetSource(id)
	}
	if action == "revoke" {
		if err := a.replaceOAuthAccess(id, "", false); err != nil {
			return err
		}
	}
	ctx, j, report := a.newJob(id, action == "connect")
	// Twitch can renew the access token before revocation. Never promote
	// a session-only token to the OS keyring during that renewal.
	if action == "connect" || action == "revoke" {
		temporary = temporary || a.store.Temporary(id+"/token")
	}
	c := a.credentials(ctx, t, temporary)
	if action == "connect" {
		report("CONNECTING", "")
	} else {
		report("AUTHORIZING", "")
	}
	go func() {
		defer a.finishJob(id, j)
		if action != "connect" {
			authCtx, stop := context.WithTimeout(ctx, 5*time.Minute)
			defer stop()
			var err error
			if action != "revoke" {
				auth := youtube.Authorize
				if id == "twitch" {
					auth = twitch.Authorize
				}
				if action == "device" {
					auth = twitch.AuthorizeDevice
				}
				err = a.authorizeJob(authCtx, id, j, c, auth, temporary)
			} else {
				revoke := youtube.Revoke
				if id == "twitch" {
					revoke = twitch.Revoke
				}
				err = revoke(authCtx, c)
			}
			a.changeRecipient(id)
			if err != nil {
				report("ACTION_REQUIRED", safeDetail(err, "授权操作失败，请检查应用设置并重试"))
			} else if action != "revoke" {
				a.resetEmotes()
				report("DISCONNECTED", "授权完成，可以连接聊天")
			} else {
				a.resetEmotes()
				a.Events.ForgetSource(id)
				a.Check.Record(id, livecheck.Revoke)
				report("DISCONNECTED", "授权已撤销")
			}
			return
		}
		a.runChat(ctx, t, c, adapter, report)
	}()
	return nil
}
func (a *App) newJob(id string, activeChat bool) (context.Context, *job, func(string, string)) {
	ctx, cancel := context.WithCancel(a.root)
	j := &job{chat: activeChat, cancel: cancel, done: make(chan struct{}), callback: oauth.NewCallbackReceiver()}
	a.mu.Lock()
	a.jobs[id] = j
	a.mu.Unlock()
	report := func(state, detail string) {
		a.mu.Lock()
		defer a.mu.Unlock()
		if a.jobs[id] == j && ctx.Err() == nil {
			if a.states[id].State == "CONNECTED" && state != "CONNECTED" {
				a.Check.Record(id, livecheck.ChatInterrupted)
			}
			a.states[id] = State{state, detail}
		}
	}
	return ctx, j, report
}

func (a *App) finishJob(id string, j *job) {
	j.cancel()
	a.mu.Lock()
	delete(a.jobs, id)
	a.mu.Unlock()
	close(j.done)
}

func (a *App) runChat(ctx context.Context, t config.Target, c chat.Config, adapter source, report func(string, string)) {
	id := t.ID
	if id == "bilibili" && t.Mode != "web" {
		c.Project = a.checkProject
	}
	run := adapter.run
	if t.AutoLive {
		run = adapter.runWhileLive
	}
	backoff := time.Second
	for ctx.Err() == nil {
		report("CONNECTING", "")
		var channel, video, session string
		observed, oauthRead := false, false
		if id == "youtube" {
			c.VerifiedYouTubeSource = func(owner, room string, verified bool) {
				channel, video = owner, room
				observed, oauthRead = true, verified
			}
		}
		err := run(ctx, c, func(e chat.Event) {
			if ctx.Err() == nil {
				e.Platform = id
				e.Protocol = t.Mode
				if e.Protocol == "" {
					e.Protocol = "official"
				}
				if a.Check != nil && officialChat(t) {
					a.Check.Record(id, livecheck.OfficialEvent)
				}
				a.Events.Publish(e)
			}
		}, func(state, detail string) {
			if id == "youtube" {
				if state == "CONNECTED" && observed && session == "" && ctx.Err() == nil {
					session = a.Events.BeginYouTubeSource(t.ClientID, channel, video, oauthRead && !c.PublicAPIKey)
					if session == "" {
						observed = false
					}
				}
				if state != "CONNECTED" && session != "" {
					a.Events.EndYouTubeSource(session)
					session = ""
				}
			}
			report(state, detail)
		})
		a.Events.EndYouTubeSource(session)
		if errors.Is(err, chat.ErrEnded) {
			if t.AutoLive {
				report("RETRY_WAIT", "直播已结束，等待下一场")
				select {
				case <-ctx.Done():
					return
				case <-time.After(time.Minute):
				}
				continue
			}
			report("ENDED", safeDetail(err, "直播聊天已结束"))
			return
		}
		if errors.Is(err, chat.ErrAction) {
			report("ACTION_REQUIRED", safeDetail(err, "请检查授权与频道"))
			return
		}
		if ctx.Err() != nil {
			return
		}
		// One approval opens one viewer session. A transport error must
		// never reconnect an extension to a new broadcast on its own.
		if site, ok := rooms.Lookup(id); ok && site.WebApproval() && t.Mode == "web" {
			report("ACTION_REQUIRED", "请在房间旁点击「核对并连接」，确认本场已获平台书面许可")
			return
		}
		detail, delay := chatRetry(err, backoff)
		report("RETRY_WAIT", detail)
		select {
		case <-ctx.Done():
			return
		case <-time.After(delay):
		}
		backoff = min(backoff*2, 30*time.Second)
	}
}

func chatRetry(err error, backoff time.Duration) (string, time.Duration) {
	delay := min(backoff+time.Duration(rand.Int64N(int64(backoff/4))), 30*time.Second)
	if errors.Is(err, chat.ErrWaiting) {
		delay = 30 * time.Second
	}
	if detail, wait := chat.RetryInfo(err); detail != "" {
		return detail, max(delay, wait)
	}
	return safeDetail(err, "聊天连接中断，稍后自动重连"), delay
}

func safeDetail(err error, fallback string) string {
	if errors.Is(err, chat.ErrAction) || errors.Is(err, chat.ErrEnded) || errors.Is(err, chat.ErrWaiting) || errors.Is(err, chat.ErrLimited) || errors.Is(err, config.ErrVault) {
		return err.Error()
	}
	return fallback
}
func (a *App) Callback(id string, c chat.Callback) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	if id == kickID {
		return a.kickReply != nil && a.kickReply.Accept(c)
	}
	j := a.jobs[id]
	if (id != "twitch" && !creatorPlatform(id)) || j == nil || a.states[id].State != "AUTHORIZING" {
		return false
	}
	return j.callback.Accept(c)
}
func (a *App) Close() {
	a.cancel()
	a.inputWatch.Wait()
	a.op.Lock()
	a.disconnectStudio()
	a.stopExtra()
	a.Overlay.Close()
	a.engine.Stop()
	for _, id := range config.IDs {
		a.stopJob(id)
	}
	a.emoteCache.Load().Close()
	a.op.Unlock()
	a.studioWatch.Wait()
	a.biliWatch.Wait()
	a.kickWatch.Wait()
}

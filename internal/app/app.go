package app

import (
	"context"
	"errors"
	"fmt"
	"math/rand/v2"
	"slices"
	"sync"
	"time"

	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/chat"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/config"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/media"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/platform/bilibili"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/platform/twitch"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/platform/youtube"
)

type State struct {
	State  string `json:"state"`
	Detail string `json:"detail,omitempty"`
}
type job struct {
	cancel context.CancelFunc
	done   chan struct{}
	code   chan chat.Callback
}
type App struct {
	op          sync.Mutex // serialize operator commands; workers never acquire this lock
	mu          sync.Mutex // session generations and chat state
	root        context.Context
	cancel      context.CancelFunc
	store       *config.Store
	engine      *media.Engine
	Events      *chat.Buffer
	jobs        map[string]*job
	states      map[string]State
	setupErrors map[string]string
	launch      func(string) error
}

func New(store *config.Store, launch func(string) error) *App {
	ctx, cancel := context.WithCancel(context.Background())
	a := &App{root: ctx, cancel: cancel, store: store, engine: media.New(), Events: chat.NewBuffer(), jobs: map[string]*job{}, states: map[string]State{}, setupErrors: map[string]string{}, launch: launch}
	for _, id := range config.IDs {
		a.states[id] = State{"DISCONNECTED", ""}
	}
	return a
}
func (a *App) Status() map[string]any {
	m := a.engine.Status()
	a.mu.Lock()
	states := make(map[string]State, len(a.states))
	for k, v := range a.states {
		states[k] = v
	}
	for id, detail := range a.setupErrors {
		m.Targets[id] = media.TargetStatus{State: "ACTION_REQUIRED", Error: detail}
	}
	a.mu.Unlock()
	return map[string]any{"armed": m.Input != "IDLE", "obsURL": fmt.Sprintf("rtmp://127.0.0.1:%d/live", a.store.Settings().Port),
		"input": map[string]any{"state": m.Input, "error": m.Error, "bitrate": m.InputBitrate, "codec": m.Codec, "uptime": m.Uptime}, "outputs": m.Targets, "chats": states}
}

type TargetForm struct {
	config.Target
	Has     map[string]bool   `json:"has,omitempty"`
	Secrets map[string]string `json:"secrets,omitempty"`
}
type Form struct {
	Version     int          `json:"version"`
	Port        int          `json:"port"`
	Targets     []TargetForm `json:"targets"`
	SessionOnly bool         `json:"sessionOnly,omitempty"`
}

func (a *App) Form() Form {
	s := a.store.Settings()
	f := Form{Version: s.Version, Port: s.Port}
	for _, t := range s.Targets {
		has := map[string]bool{}
		for _, k := range config.SecretNames(t.ID) {
			has[k] = a.store.Has(t.ID + "/" + k)
		}
		f.Targets = append(f.Targets, TargetForm{Target: t, Has: has})
	}
	return f
}

type endpoint struct{ url, key string }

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
	a.op.Lock()
	defer a.op.Unlock()
	old := a.store.Settings()
	if f.Port != old.Port && a.engine.Status().Input != "IDLE" {
		return errors.New("请先停止转推，再更改本机端口")
	}
	next := config.Settings{Version: f.Version, Port: f.Port}
	edits := map[string]string{}
	chatChanged := map[string]bool{}
	mediaChanged := map[string]bool{}
	endpoints := map[string]endpoint{}
	for _, t := range f.Targets {
		prev := old.Get(t.ID)
		next.Targets = append(next.Targets, t.Target)
		chatChanged[t.ID] = t.Room != prev.Room || t.AppID != prev.AppID || t.Approved != prev.Approved || t.ClientID != prev.ClientID
		if prev.ClientID != t.ClientID && t.ID != "bilibili" {
			edits[t.ID+"/token"] = ""
		}
		mediaChanged[t.ID] = t.Enabled != prev.Enabled
		for name, v := range t.Secrets {
			if !slices.Contains(config.SecretNames(t.ID), name) || name == "token" {
				return errors.New("未知的凭据字段")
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
		if t.Enabled || ep.url != "" {
			if err = media.ValidateTarget(t.ID, ep.url, ep.key); err != nil {
				return err
			}
		}
		endpoints[t.ID] = ep
	}
	for _, id := range config.IDs {
		if chatChanged[id] {
			a.stopJob(id)
		}
	}
	if err := a.store.Update(&next, edits, f.SessionOnly); err != nil {
		return err
	}
	for _, t := range next.Targets {
		if ep, ok := endpoints[t.ID]; ok {
			if err := a.applyTarget(t.ID, ep, t.Enabled); err != nil {
				return err
			}
		}
	}
	return nil
}
func (a *App) Rotate(temporary bool) (string, error) {
	a.op.Lock()
	defer a.op.Unlock()
	if a.engine.Status().Input != "IDLE" {
		return "", errors.New("请先停止转推，再生成新的 OBS 密钥")
	}
	key := config.Random()
	return key, a.store.Update(nil, map[string]string{"obs/key": key}, temporary)
}
func (a *App) Session(start bool) error {
	a.op.Lock()
	defer a.op.Unlock()
	if !start {
		a.engine.Stop()
		return nil
	}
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
	return a.engine.Start(cfg.Port, key)
}
func (a *App) Target(id string, start bool) error {
	a.op.Lock()
	defer a.op.Unlock()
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
func (a *App) ClearSecrets(id string) error {
	a.op.Lock()
	defer a.op.Unlock()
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
	a.states[id] = State{"DISCONNECTED", ""}
	a.mu.Unlock()
}
func (a *App) Chat(id, action string, temporary bool) error {
	a.op.Lock()
	defer a.op.Unlock()
	if action == "clear" {
		a.Events.Clear(id)
		return nil
	}
	if action == "disconnect" {
		a.stopJob(id)
		return nil
	}
	t := a.store.Settings().Get(id)
	if id == "bilibili" {
		if action != "connect" {
			return errors.New("哔哩哔哩通过身份码授权")
		}
		if !t.Approved {
			return errors.New("请先确认自己的获批开放平台应用允许本机直连")
		}
	}
	if action != "connect" && action != "begin" && action != "revoke" && !(action == "device" && id == "twitch") {
		return errors.New("未知操作")
	}
	a.stopJob(id)
	ctx, cancel := context.WithCancel(a.root)
	j := &job{cancel: cancel, done: make(chan struct{}), code: make(chan chat.Callback, 1)}
	a.mu.Lock()
	a.jobs[id] = j
	a.mu.Unlock()
	report := func(state, detail string) {
		a.mu.Lock()
		defer a.mu.Unlock()
		if a.jobs[id] == j && ctx.Err() == nil {
			a.states[id] = State{state, detail}
		}
	}
	if action == "connect" {
		temporary = temporary || a.store.Temporary(id+"/token")
	}
	c := chat.Config{ClientID: t.ClientID, AppID: t.AppID, Room: t.Room,
		Secret: func(n string) string { v, _ := a.store.Get(id + "/" + n); return v },
		Save: func(n, v string) error {
			if err := ctx.Err(); err != nil {
				return err
			}
			if n != "token" {
				return errors.New("无效的凭据字段")
			}
			return a.store.Update(nil, map[string]string{id + "/" + n: v}, temporary)
		}}
	if action == "connect" {
		report("CONNECTING", "")
	} else {
		report("AUTHORIZING", "")
	}
	go func() {
		defer func() { cancel(); a.mu.Lock(); delete(a.jobs, id); a.mu.Unlock(); close(j.done) }()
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
				redirect := fmt.Sprintf("http://127.0.0.1:%d/oauth/%s", config.UIPort, id)
				err = auth(authCtx, c, redirect, a.launch, j.code)
			} else {
				revoke := youtube.Revoke
				if id == "twitch" {
					revoke = twitch.Revoke
				}
				err = revoke(authCtx, c)
			}
			if err != nil {
				report("ACTION_REQUIRED", safeDetail(err, "授权操作失败，请检查应用设置并重试"))
			} else if action != "revoke" {
				report("DISCONNECTED", "授权完成，可以连接聊天")
			} else {
				report("DISCONNECTED", "授权已撤销")
			}
			return
		}
		run := youtube.Run
		if id == "twitch" {
			run = twitch.Run
		}
		if id == "bilibili" {
			run = bilibili.Run
		}
		backoff := time.Second
		for ctx.Err() == nil {
			report("CONNECTING", "")
			err := run(ctx, c, func(e chat.Event) {
				if ctx.Err() == nil {
					e.Platform = id
					a.Events.Publish(e)
				}
			}, report)
			if errors.Is(err, chat.ErrEnded) {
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
			report("RETRY_WAIT", safeDetail(err, "聊天连接中断，稍后自动重连"))
			delay := backoff + time.Duration(rand.Int64N(int64(backoff/4)))
			select {
			case <-ctx.Done():
				return
			case <-time.After(min(delay, 30*time.Second)):
			}
			backoff = min(backoff*2, 30*time.Second)
		}
	}()
	return nil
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
	j := a.jobs[id]
	if j == nil || a.states[id].State != "AUTHORIZING" {
		return false
	}
	select {
	case j.code <- c:
		return true
	default:
		return false
	}
}
func (a *App) Close() {
	a.cancel()
	a.op.Lock()
	defer a.op.Unlock()
	a.engine.Stop()
	for _, id := range config.IDs {
		a.stopJob(id)
	}
}

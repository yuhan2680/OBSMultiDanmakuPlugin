package app

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"time"

	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/chat"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/config"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/media"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/platform/extra"
)

const twitID = "twitcasting"

var errTwitStop = errors.New("请先停用 TwitCasting 转推，再更换频道、协议或推流信息。")
var errTwitChanged = errors.New("TwitCasting 频道或授权已更改，请刷新后重试。")

// This API has no refresh grant. Neither the authorization nor the signed
// ingest URL is written to disk, copied to the browser or exported.
type twitIdentity interface {
	ExpiresAt() time.Time
	Ingest(context.Context) (string, string, error)
	Read(context.Context, chat.Config, func(chat.Event), func(string, string)) error
}
type twitSession struct {
	grant  twitIdentity
	target endpoint
	status TwitStatus
	expiry *time.Timer
}
type TwitStatus struct {
	Revision string `json:"revision,omitempty"`
	Expires  int64  `json:"expires,omitempty"`
	Ready    bool   `json:"ready"`
	Plain    bool   `json:"plain"`
	Enabled  bool   `json:"enabled"`
}

type TwitCommand struct {
	Action     string `json:"action"`
	Room       string `json:"room"`
	Revision   string `json:"revision"`
	AllowPlain bool   `json:"allowPlain"`
}

// Caller holds op. Status is copied for the SSE goroutine.
func (a *App) publishTwit() {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.twitStatus = TwitStatus{}
	if a.twit != nil {
		a.twit.status.Revision = config.Random()
		a.twitStatus = a.twit.status
	}
}
func (a *App) forgetTwit() {
	if a.twit == nil {
		return
	}
	a.twit.expiry.Stop()
	a.engine.RemoveTarget(twitID)
	a.twit = nil
	a.publishTwit()
}

func (a *App) checkTwit(profile string, in TwitCommand) error {
	if err := a.checkProfile(profile); err != nil {
		return err
	}
	s := a.store.Settings()
	if in.Room == "" || in.Room != s.Extra[twitID] || s.ExtraMode(twitID) != "official" {
		return errTwitChanged
	}
	if a.twit == nil {
		if in.Action == "authorize" && in.Revision == "" {
			return nil
		}
		return errTwitChanged
	}
	if in.Action != "stop" && (in.Revision == "" || a.twit.status.Revision != in.Revision) {
		return errTwitChanged
	}
	if in.Action != "stop" && in.Action != "forget" && !time.Now().Before(a.twit.grant.ExpiresAt()) {
		return errTwitChanged
	}
	return nil
}

func (a *App) TwitAction(ctx context.Context, profile, settingsRevision string, in TwitCommand) error {
	if in.Action == "fetch" {
		return a.twitIngest(ctx, profile, in)
	}
	a.op.Lock()
	defer a.op.Unlock()
	if err := a.checkTwit(profile, in); err != nil {
		return err
	}
	switch in.Action {
	case "authorize":
		if a.twit != nil {
			return errTwitChanged
		}
		if err := a.checkRevision(settingsRevision); err != nil {
			return err
		}
		id, err := a.store.Get(twitID + "/account")
		if err != nil {
			return err
		}
		secret, err := a.store.Get(twitID + "/credential")
		if err != nil {
			return err
		}
		if a.launch == nil {
			return errors.New("无法在系统浏览器中打开授权页")
		}
		redirect := fmt.Sprintf("http://127.0.0.1:%d/oauth/twitcasting", a.uiPort)
		return a.authorizeTwit(profile, in.Room, id, func(ctx context.Context, j *job) (twitIdentity, error) {
			return extra.AuthorizeTwitCasting(ctx, id, secret, in.Room, redirect, j.callback.Browser(a.launch), j.callback.Replies())
		})
	case "start", "stop":
		session := a.twit
		start := in.Action == "start"
		if start && (!session.status.Ready || session.status.Plain && !in.AllowPlain) {
			return errors.New("请先读取 TwitCasting 推流信息并确认传输方式。")
		}
		if err := a.applyTarget(twitID, session.target, start); err != nil {
			return err
		}
		session.status.Enabled = start
		a.publishTwit()
	case "forget":
		a.closeExtra(twitID)
	default:
		return errors.New("未知操作")
	}
	return nil
}

func (a *App) authorizeTwit(profile, room, client string, authorize func(context.Context, *job) (twitIdentity, error)) error {
	a.stopJob(twitID)
	a.Events.ForgetSource(twitID)
	ctx, j, report := a.newJob(twitID, true)
	report("AUTHORIZING", "请在系统浏览器中完成平台授权。")
	go func() {
		defer a.finishJob(twitID, j)
		phase, cancel := context.WithTimeout(ctx, 5*time.Minute)
		grant, err := authorize(phase, j)
		if err == nil {
			err = phase.Err()
		}
		cancel()
		if err != nil {
			report("ACTION_REQUIRED", safeDetail(err, "授权失败，请检查应用设置并重新授权"))
			return
		}
		if !a.op.lockContext(ctx) {
			return
		}
		err = a.checkTwit(profile, TwitCommand{Room: room, Action: "authorize"})
		if err != nil || ctx.Err() != nil || grant == nil || !grant.ExpiresAt().After(time.Now()) {
			a.op.Unlock()
			report("ACTION_REQUIRED", errTwitChanged.Error())
			return
		}
		s := &twitSession{grant: grant, status: TwitStatus{Expires: grant.ExpiresAt().Unix()}}
		s.expiry = time.AfterFunc(time.Until(grant.ExpiresAt()), func() {
			if !a.op.lockContext(a.root) {
				return
			}
			defer a.op.Unlock()
			if a.twit != s {
				return
			}
			a.closeExtra(twitID)
			a.mu.Lock()
			a.states[twitID] = State{"ACTION_REQUIRED", "TwitCasting 主播授权已到期，请重新授权"}
			a.mu.Unlock()
		})
		a.twit = s
		a.publishTwit()
		a.op.Unlock()
		a.runChat(ctx, config.Target{ID: twitID, Room: room, Mode: "official"}, chat.Config{Room: room, Mode: "official", ClientID: client}, source{run: grant.Read}, report)
	}()
	return nil
}

// Do not block the operator's stop or exit commands on an HTTP request.
// A stale response is discarded even when the same room was paired again.
func (a *App) twitIngest(ctx context.Context, profile string, in TwitCommand) error {
	a.op.Lock()
	if err := a.checkTwit(profile, in); err != nil {
		a.op.Unlock()
		return err
	}
	s := a.twit
	if s.status.Enabled {
		a.op.Unlock()
		return errTwitStop
	}
	a.op.Unlock()
	base, key, err := s.grant.Ingest(ctx)
	if err != nil {
		return err
	}
	if key == "" {
		return errors.New("平台没有返回可用推流密钥")
	}
	if err := media.ValidateTarget(twitID, base, key); err != nil {
		return err
	}
	if !a.op.lockContext(ctx) {
		return ctx.Err()
	}
	defer a.op.Unlock()
	if err := ctx.Err(); err != nil {
		return err
	}
	if s != a.twit || s.status.Enabled || a.checkTwit(profile, in) != nil {
		return errTwitChanged
	}
	u, _ := url.Parse(base)
	s.target = endpoint{base, key}
	s.status.Ready = true
	s.status.Plain = u.Scheme == "rtmp"
	a.publishTwit()
	return nil
}

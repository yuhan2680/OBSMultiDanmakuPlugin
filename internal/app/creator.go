package app

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"sync/atomic"
	"time"

	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/chat"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/config"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/media"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/platform/extra"
)

const twitID = "twitcasting"
const czID = "chzzk"
const ciID = "cime"
const vkID = "vklive"

func creatorPlatform(id string) bool { return id == twitID || id == czID || id == ciID || id == vkID }

var errCreatorStop = errors.New("请先停用该路转推，再更换频道、协议或推流信息。")
var errCreatorChanged = errors.New("主播频道或授权已更改，请刷新后重试。")

// Session-only grants. Neither the authorization nor the signed
// ingest URL is written to disk, copied to the browser or exported.
type creatorIdentity interface {
	chat.CreatorReader
	ExpiresAt() time.Time
	Ingest(context.Context) (string, string, error)
}
type creatorSession struct {
	grant    creatorIdentity
	target   endpoint
	status   CreatorStatus
	expiry   *time.Timer
	invalid  atomic.Bool
	revoking bool
}

// Do not synchronously stop the current reader. The expiry handler owns
// cleanup and matches the exact session before touching an output.
func (s *creatorSession) checkFailure(err error) {
	if errors.Is(err, chat.ErrCreatorInvalid) && !s.invalid.Swap(true) {
		s.expiry.Reset(0)
	}
}

func (s *creatorSession) Read(ctx context.Context, c chat.Config, emit func(chat.Event), report func(string, string)) error {
	err := s.grant.Read(ctx, c, emit, report)
	s.checkFailure(err)
	return err
}

type CreatorStatus struct {
	CanReadKey   bool   `json:"canReadKey,omitempty"`
	Room         string `json:"room,omitempty"`
	Revision     string `json:"revision,omitempty"`
	Expires      int64  `json:"expires,omitempty"`
	Ready        bool   `json:"ready"`
	Plain        bool   `json:"plain"`
	PublicServer string `json:"publicServer,omitempty"`
	Enabled      bool   `json:"enabled"`
}

type CreatorCommand struct {
	WithIngest bool   `json:"withIngest,omitempty"`
	Action     string `json:"action"`
	Room       string `json:"room"`
	Revision   string `json:"revision"`
	AllowPlain bool   `json:"allowPlain"`
	Server     string `json:"server,omitempty"`
}

// Caller holds op. Status is copied for the SSE goroutine.
func (a *App) publishCreator(platform string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.creatorStatus[platform] = CreatorStatus{}
	if a.creators[platform] != nil {
		a.creators[platform].status.Revision = config.Random()
		a.creatorStatus[platform] = a.creators[platform].status
	}
}
func (a *App) forgetCreator(platform string) {
	if a.creators[platform] == nil {
		return
	}
	a.creators[platform].expiry.Stop()
	a.engine.RemoveTarget(platform)
	delete(a.creators, platform)
	a.publishCreator(platform)
}

func (a *App) checkCreator(platform, profile string, in CreatorCommand) error {
	if err := a.checkProfile(profile); err != nil {
		return err
	}
	s := a.store.Settings()
	if in.Room == "" || in.Room != s.Extra[platform] || s.ExtraMode(platform) != "official" {
		return errCreatorChanged
	}
	if a.creators[platform] == nil {
		if in.Action == "authorize" && in.Revision == "" {
			return nil
		}
		return errCreatorChanged
	}
	if a.creators[platform].revoking && in.Action != "stop" {
		return errCreatorChanged
	}
	if a.creators[platform].status.Room != in.Room ||
		in.Action != "stop" && (in.Revision == "" || a.creators[platform].status.Revision != in.Revision) {
		return errCreatorChanged
	}
	if in.Action != "stop" && in.Action != "forget" && (a.creators[platform].invalid.Load() || !time.Now().Before(a.creators[platform].grant.ExpiresAt())) {
		return errCreatorChanged
	}
	return nil
}

func (a *App) CreatorAction(ctx context.Context, platform, profile, settingsRevision string, in CreatorCommand) error {
	if !creatorPlatform(platform) || (in.WithIngest && (platform != vkID || in.Action != "authorize")) {
		return errCreatorChanged
	}
	if in.Action == "revoke" && platform == ciID {
		return a.revokeCiMe(ctx, profile, in)
	}
	if in.Action == "fetch" {
		return a.creatorIngest(ctx, platform, profile, in)
	}
	a.op.Lock()
	defer a.op.Unlock()
	if err := a.checkCreator(platform, profile, in); err != nil {
		return err
	}
	switch in.Action {
	case "authorize":
		if a.creators[platform] != nil {
			return errCreatorChanged
		}
		if err := a.checkRevision(settingsRevision); err != nil {
			return err
		}
		id, err := a.store.Get(platform + "/account")
		if err != nil {
			return err
		}
		if platform == vkID {
			return a.openVK(profile, in.Room, id, in.WithIngest)
		}
		secret, err := a.store.Get(platform + "/credential")
		if err != nil {
			return err
		}
		return a.openCreator(platform, profile, in.Room, id, secret)
	case "start", "stop":
		session := a.creators[platform]
		start := in.Action == "start"
		if start && (!session.status.Ready || session.status.Plain && !in.AllowPlain) {
			return errors.New("请先读取主播推流信息并确认传输方式。")
		}
		if err := a.applyTarget(platform, session.target, start); err != nil {
			return err
		}
		session.status.Enabled = start
		a.publishCreator(platform)
	case "forget":
		a.closeExtra(platform)
	default:
		return errors.New("未知操作")
	}
	return nil
}

func (a *App) openVK(profile, room, id string, ingest bool) error {
	if a.launch == nil || !extra.VKClientID(id) {
		return errors.New("请配置本平台的官方接口凭据")
	}
	return a.authorizeCreator(vkID, profile, room, id, func(ctx context.Context, j *job) (creatorIdentity, error) {
		redirect := fmt.Sprintf("http://127.0.0.1:%d/oauth/vklive", a.uiPort)
		return extra.AuthorizeVK(ctx, id, room, redirect, ingest, j.callback.Browser(a.launch), j.callback.Replies())
	})
}

func (a *App) openCreator(platform, profile, room, id, secret string) error {
	if a.launch == nil {
		return errors.New("无法在系统浏览器中打开授权页")
	}
	return a.authorizeCreator(platform, profile, room, id, func(ctx context.Context, j *job) (creatorIdentity, error) {
		open, replies := j.callback.Browser(a.launch), j.callback.Replies()
		if platform == ciID {
			redirect := fmt.Sprintf("http://127.0.0.1:%d/oauth/cime", a.uiPort)
			return extra.AuthorizeCiMe(ctx, id, secret, room, redirect, open, replies)
		}
		if platform == czID {
			redirect := fmt.Sprintf("http://localhost:%d/oauth/chzzk", a.uiPort)
			return extra.AuthorizeChzzk(ctx, id, secret, room, redirect, open, replies)
		}
		redirect := fmt.Sprintf("http://127.0.0.1:%d/oauth/twitcasting", a.uiPort)
		return extra.AuthorizeTwitCasting(ctx, id, secret, room, redirect, open, replies)
	})
}

func (a *App) authorizeCreator(platform, profile, room, client string, authorize func(context.Context, *job) (creatorIdentity, error)) error {
	a.stopJob(platform)
	a.Events.ForgetSource(platform)
	ctx, j, report := a.newJob(platform, true)
	report("AUTHORIZING", "请在系统浏览器中完成平台授权。")
	go func() {
		defer a.finishJob(platform, j)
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
		err = a.checkCreator(platform, profile, CreatorCommand{Room: room, Action: "authorize"})
		if err != nil || ctx.Err() != nil || grant == nil || !grant.ExpiresAt().After(time.Now()) {
			a.op.Unlock()
			report("ACTION_REQUIRED", errCreatorChanged.Error())
			return
		}
		s := &creatorSession{grant: grant, status: CreatorStatus{Room: room, Expires: grant.ExpiresAt().Unix()}}
		if g, ok := grant.(interface{ CanReadKey() bool }); ok && platform == vkID {
			s.status.CanReadKey = g.CanReadKey()
		}
		s.expiry = time.AfterFunc(time.Until(grant.ExpiresAt()), func() {
			if !a.op.lockContext(a.root) {
				return
			}
			defer a.op.Unlock()
			if a.creators[platform] != s {
				return
			}
			a.closeExtra(platform)
			detail := "主播授权已到期，请重新授权"
			if s.invalid.Load() {
				detail = "主播授权已失效，请重新授权"
			}
			a.mu.Lock()
			a.states[platform] = State{"ACTION_REQUIRED", detail}
			a.mu.Unlock()
		})
		a.creators[platform] = s
		a.publishCreator(platform)
		a.op.Unlock()
		target := config.Target{ID: platform, Room: room, Mode: "official"}
		adapter, _ := sourceFor(target)
		a.runChat(ctx, target, chat.Config{Room: room, Mode: "official", ClientID: client, Creator: s}, adapter, report)
	}()
	return nil
}

// Do not block the operator's stop or exit commands on an HTTP request.
// A stale response is discarded even when the same room was paired again.
func (a *App) creatorIngest(ctx context.Context, platform, profile string, in CreatorCommand) error {
	a.op.Lock()
	if err := a.checkCreator(platform, profile, in); err != nil {
		a.op.Unlock()
		return err
	}
	s := a.creators[platform]
	if platform == vkID && !s.status.CanReadKey {
		a.op.Unlock()
		return errors.New("请重新授权 VK Video Live 并勾选读取推流码")
	}
	if s.status.Enabled {
		a.op.Unlock()
		return errCreatorStop
	}
	a.op.Unlock()
	if platform == ciID {
		// Reject a pasted combined URL or third-party host before we even
		// ask the provider for the key.
		if err := media.ValidateTarget(ciID, in.Server, "validation"); err != nil {
			return err
		}
	}
	base, key, err := s.grant.Ingest(ctx)
	if err != nil {
		s.checkFailure(err)
		return err
	}
	if platform == ciID {
		base = in.Server
	}
	if key == "" {
		return errors.New("平台没有返回可用推流密钥")
	}
	if err := media.ValidateTarget(platform, base, key); err != nil {
		return err
	}
	if !a.op.lockContext(ctx) {
		return ctx.Err()
	}
	defer a.op.Unlock()
	if err := ctx.Err(); err != nil {
		return err
	}
	if s != a.creators[platform] || s.status.Enabled || a.checkCreator(platform, profile, in) != nil {
		return errCreatorChanged
	}
	u, _ := url.Parse(base)
	s.target = endpoint{base, key}
	s.status.Ready = true
	s.status.Plain = u.Scheme == "rtmp"
	if platform == czID {
		// Only the public constant can be displayed. Other providers may
		// sign server URLs with a secret query or a private path.
		s.status.PublicServer = media.ChzzkServer
	} else if platform == ciID || platform == vkID {
		s.status.PublicServer = u.Scheme + "://" + u.Host
	}
	a.publishCreator(platform)
	return nil
}

func (a *App) revokeCiMe(ctx context.Context, profile string, in CreatorCommand) error {
	a.op.Lock()
	if err := a.checkCreator(ciID, profile, in); err != nil {
		a.op.Unlock()
		return err
	}
	s := a.creators[ciID]
	if s.status.Enabled {
		a.op.Unlock()
		return errCreatorStop
	}
	g, ok := s.grant.(interface {
		Revoke(context.Context, string) error
	})
	if !ok {
		a.op.Unlock()
		return errCreatorChanged
	}
	secret, err := a.store.Get(ciID + "/credential")
	if err != nil {
		a.op.Unlock()
		return err
	}
	s.revoking = true
	a.op.Unlock()
	err = g.Revoke(ctx, secret)
	a.op.Lock()
	defer a.op.Unlock()
	if a.creators[ciID] == s {
		s.revoking = false
		if err == nil {
			a.closeExtra(ciID)
		}
	}
	return err
}

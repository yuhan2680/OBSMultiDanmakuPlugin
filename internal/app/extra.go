package app

import (
	"errors"
	"strings"
	"time"

	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/chat"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/config"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/overlay"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/platform/extra"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/rooms"
)

func (a *App) BrowserChat(profile, id, room, session string, entries []BrowserEntry) (string, error) {
	a.op.Lock()
	defer a.op.Unlock()
	if err := a.checkProfile(profile); err != nil {
		return "", err
	}
	_, ok := rooms.Lookup(id)
	settings := a.store.Settings()
	configured := settings.Extra[id]
	if id == "soop" && configured != room {
		// The player may append the live broadcast ID after opening a channel.
		// Bind this browser session to that exact tab's broadcast below.
		channel, _, _ := strings.Cut(room, "/")
		_, err := rooms.Extra(id, room)
		ok = ok && err == nil && configured == channel
	} else {
		ok = ok && configured == room
	}
	if !ok || settings.ExtraMode(id) != "browser" || room == "" || len(entries) > 24 {
		return "", errors.New("请先选择对应的浏览器聊天室")
	}
	if session == "" && entries == nil {
		a.stopJob(id)
		ctx, j, report := a.newJob(id, true)
		key := config.Random()
		pulse := make(chan struct{}, 1)
		a.mu.Lock()
		j.browserSession = key
		j.browserRoom = room
		j.browserPulse = pulse
		a.mu.Unlock()
		report("CONNECTING", "等待扩展发送公开评论")
		go func() {
			defer a.finishJob(id, j)
			ttl := time.NewTimer(90 * time.Second)
			defer ttl.Stop()
			for {
				select {
				case <-ctx.Done():
					return
				case <-pulse:
					ttl.Reset(90 * time.Second)
				case <-ttl.C:
					report("DISCONNECTED", "控制台连接已结束")
					return
				}
			}
		}()
		return key, nil
	}
	a.mu.Lock()
	j := a.jobs[id]
	if j == nil || session == "" || j.browserSession != session ||
		j.browserRoom != room && !(id == "soop" && j.browserRoom == configured) {
		a.mu.Unlock()
		return "", errors.New("浏览器接收已结束，请重新开启")
	}
	j.browserRoom = room
	select {
	case j.browserPulse <- struct{}{}:
	default:
	}
	a.mu.Unlock()
	batch := make([]chat.Event, 0, len(entries))
	for _, entry := range entries {
		event, err := entry.event(id, configured, session)
		if err != nil {
			return "", err
		}
		if event.Kind != "" {
			batch = append(batch, event)
		}
	}
	if len(batch) > 0 {
		a.mu.Lock()
		if a.jobs[id] != j {
			a.mu.Unlock()
			return "", errors.New("浏览器接收已结束，请重新开启")
		}
		a.states[id] = State{"CONNECTED", "已收到浏览器评论"}
		a.mu.Unlock()
		for _, event := range batch {
			a.Events.Publish(event)
		}
	}
	return session, nil
}

// All protocols share cancellation and event buffering. Only an explicitly
// selected official source can read its own credentials. Caller holds op.
func (a *App) connectExtra(r rooms.Room, choice *ProtocolChoice, desktopConfirmed bool) (RoomConnection, error) {
	id := r.Platform
	site, ok := rooms.Lookup(id)
	if !ok {
		return RoomConnection{}, errors.New("未找到可用的聊天源")
	}
	settings := a.store.Settings()
	mode := settings.ExtraMode(id)
	if choice != nil {
		if choice.Platform != id || choice.Room != r.Room || choice.Expected != mode || !site.Supports(choice.Mode) {
			return RoomConnection{}, errors.New("直播间或协议已更改，请重新打开设置")
		}
		mode = choice.Mode
	}
	if r.AcFunWidget() {
		// An OBS display URL may select only fan club messages. The
		// normal /live/ link remains available for full-room protocols.
		if choice != nil && choice.Mode != "browser" {
			return RoomConnection{}, errors.New("该平台不支持所选聊天协议")
		}
		mode = "browser"
	}
	target := config.Target{ID: id, Room: r.Room, Mode: mode}
	adapter, ok := sourceFor(target)
	if !ok && mode != "browser" {
		return RoomConnection{}, errors.New("未找到可用的聊天源")
	}
	if settings.Extra[id] != r.Room || mode != settings.ExtraMode(id) {
		if creatorPlatform(id) && a.creators[id] != nil && a.creators[id].status.Enabled {
			return RoomConnection{}, errCreatorStop
		}
		changedRoom := settings.Extra[id] != r.Room
		if changedRoom && id == kickID && a.kick != nil && a.kick.status.Enabled {
			return RoomConnection{}, errKickStop
		}
		replacing := settings.Extra[id] != ""
		if mode != settings.ExtraMode(id) {
			if settings.ExtraModes == nil {
				settings.ExtraModes = map[string]string{}
			}
			settings.ExtraModes[id] = mode
		}
		if settings.Extra == nil {
			settings.Extra = make(map[string]string)
		}
		var discard map[string]string
		if site.AccountKind() == "token" && changedRoom {
			old, _, _ := strings.Cut(settings.Extra[id], "/")
			next, _, _ := strings.Cut(r.Room, "/")
			if old != next {
				discard = map[string]string{id + "/account": "", id + "/credential": ""}
			}
		}
		settings.Extra[id] = r.Room
		if err := a.store.Update(&settings, discard, false); err != nil {
			return RoomConnection{}, err
		}
		if changedRoom && id == kickID {
			a.forgetKick()
		}
		a.closeExtra(id)
		if replacing {
			a.resetEmotes()
		}
	} else {
		a.stopJob(id)
	}
	if mode == "browser" {
		a.mu.Lock()
		a.states[id] = State{"DISCONNECTED", "请在浏览器中打开平台并选择获准读取的评论区"}
		a.mu.Unlock()
		return RoomConnection{Room: r, Next: "browser"}, nil
	}
	requiresGrant := site.WebApproval() && mode == "web"
	if requiresGrant || mode == "obs17" || mode == "tikfinity" && !desktopConfirmed {
		detail := "请在 TikFinity 核对频道，再点击房间旁的「核对并连接」"
		if requiresGrant {
			detail = "请在房间旁点击「核对并连接」，确认本场已获平台书面许可"
			if id == "owncast" {
				detail = "请核对 Owncast 域名，确认允许创建匿名访客并显示进出房提示"
			}
		}
		if mode == "obs17" {
			detail = "请在房间内粘贴本场 17LIVE 插件的 Chat URL，核对后连接"
		}
		a.mu.Lock()
		a.states[id] = State{"ACTION_REQUIRED", detail}
		a.mu.Unlock()
		return RoomConnection{Room: r, Next: "desktop", Detail: detail}, nil
	}
	c := chat.Config{Room: r.Room, Mode: mode}
	if mode == "official" && site.AccountKind() != "" {
		account, errA := a.store.Get(id + "/account")
		cred, errC := a.store.Get(id + "/credential")
		if channel, _, _ := strings.Cut(r.Room, "/"); site.AccountKind() == "token" && channel != account {
			account = ""
		}
		if errA != nil || (id != vkID && errC != nil) || account == "" || (id != vkID && cred == "") {
			detail := "请配置本平台的官方接口凭据"
			if errors.Is(errA, config.ErrVault) || errors.Is(errC, config.ErrVault) {
				detail = config.ErrVault.Error()
			}
			a.mu.Lock()
			a.states[id] = State{"ACTION_REQUIRED", detail}
			a.mu.Unlock()
			return RoomConnection{Room: r, Next: "credentials", Detail: detail}, nil
		}
		c.ClientID = account
		if creatorPlatform(id) && a.creators[id] != nil {
			c.Creator = a.creators[id]
		} else if id == vkID {
			if err := a.openVK(a.store.Profiles().Active, r.Room, account, false); err != nil {
				return RoomConnection{}, err
			}
			return RoomConnection{Room: r, Next: "connecting"}, nil
		} else if id == czID || id == ciID {
			if err := a.openCreator(id, a.store.Profiles().Active, r.Room, account, cred); err != nil {
				return RoomConnection{}, err
			}
			return RoomConnection{Room: r, Next: "connecting"}, nil
		}
		if c.Creator == nil {
			c.Secret = func(name string) string {
				if name == "credential" {
					return cred
				}
				return ""
			}
		}
	}
	a.startExtra(target, c, adapter)
	return RoomConnection{Room: r, Next: "connecting"}, nil
}

// ConfirmOBS17 only accepts the confirmed ports of a local ChatDock.
// Nothing is persisted or retried. Caller must have selected this room
// and mode in the current profile before starting the local connection.
func (a *App) ConfirmOBS17(profile, revision, room string, ports chat.DockPorts) error {
	return a.confirmExtra(profile, revision, "live17", chat.Config{Room: room, Mode: "obs17", Dock: ports})
}

// ConfirmWeb grants one read-only session, never a saved profile preference.
func (a *App) ConfirmWeb(profile, revision, id, room string, permitted bool) error {
	site, ok := rooms.Lookup(id)
	if !ok || !site.WebApproval() || !permitted {
		return errors.New("只读直连须先确认本场已获平台书面许可")
	}
	return a.confirmExtra(profile, revision, id, chat.Config{Room: room, Mode: "web", DirectReadApproved: true})
}

func (a *App) confirmExtra(profile, revision, id string, session chat.Config) error {
	a.op.Lock()
	defer a.op.Unlock()
	if err := a.checkProfile(profile); err != nil {
		return err
	}
	if err := a.checkRevision(revision); err != nil {
		return err
	}
	cfg := a.store.Settings()
	t := config.Target{ID: id, Room: session.Room, Mode: session.Mode}
	adapter, ok := sourceFor(t)
	if !ok || profile == "" || revision == "" || t.Room == "" || cfg.Extra[t.ID] != t.Room || cfg.ExtraMode(t.ID) != t.Mode {
		return errors.New("直播间或协议已更改，请重新打开设置")
	}
	if ports := session.Dock; session.Mode == "obs17" && (id != "live17" || !extra.ValidOBS17Ports(ports) || int(ports.HTTP) == a.uiPort || int(ports.Socket) == a.uiPort) {
		return errors.New("请检查 17LIVE 官方插件的本机 Chat URL")
	}
	a.stopJob(t.ID)
	a.Events.ForgetSource(t.ID)
	a.startExtra(t, session, adapter)
	return nil
}

func (a *App) startExtra(target config.Target, c chat.Config, adapter source) {
	id, mode := target.ID, target.Mode
	ctx, j, report := a.newJob(id, true)
	if localReceiver(id, mode) {
		c.LocalSetup = func(url, body string) {
			a.mu.Lock()
			defer a.mu.Unlock()
			if a.jobs[id] == j && ctx.Err() == nil {
				j.local = LocalPair{URL: url, Body: body}
			}
		}
	}
	report("CONNECTING", "")
	go func() {
		defer a.finishJob(id, j)
		a.runChat(ctx, target, c, adapter, report)
	}()
}

func (a *App) closeExtra(id string) {
	a.stopJob(id)
	if creatorPlatform(id) {
		a.forgetCreator(id)
	}
	a.Events.ForgetSource(id)
	if a.Overlay.Status().Windows[id].Open {
		_ = a.Overlay.Set(id, overlay.Options{})
	}
	a.mu.Lock()
	delete(a.states, id)
	a.mu.Unlock()
}

func (a *App) stopExtra() {
	a.forgetKick()
	for id := range a.store.Settings().Extra {
		a.closeExtra(id)
	}
}

func (a *App) ExtraAction(profile, id, room, action string) error {
	a.op.Lock()
	defer a.op.Unlock()
	if err := a.checkProfile(profile); err != nil {
		return err
	}
	s := a.store.Settings()
	r, err := rooms.Extra(id, room)
	if err != nil || s.Extra[id] != room {
		return errors.New("直播间已更改，请重新选择")
	}
	switch action {
	case "connect", "confirm-tikfinity":
		explicit := action == "confirm-tikfinity"
		if explicit && (id != "tiktok" || s.ExtraMode(id) != "tikfinity") {
			return errors.New("直播间或协议已更改，请重新打开设置")
		}
		_, err = a.connectExtra(r, nil, explicit)
		return err
	case "disconnect":
		a.stopJob(id)
	case "clear":
		a.Events.Clear(id)
	case "remove":
		if creatorPlatform(id) && a.creators[id] != nil && a.creators[id].status.Enabled {
			return errCreatorStop
		}
		if id == kickID && a.kick != nil && a.kick.status.Enabled {
			return errKickStop
		}
		delete(s.Extra, id)
		delete(s.ExtraModes, id)
		changes := map[string]string{}
		for _, name := range config.SecretNames(id) {
			changes[id+"/"+name] = ""
		}
		if err := a.store.Update(&s, changes, false); err != nil {
			return err
		}
		if id == kickID {
			a.forgetKick()
		}
		a.closeExtra(id)
		a.resetEmotes()
	default:
		return errors.New("未知的聊天室操作")
	}
	return nil
}

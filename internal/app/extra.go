package app

import (
	"errors"
	"strings"
	"time"

	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/chat"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/config"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/overlay"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/platform/extra"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/platform/niconico"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/rooms"
)

var extraAdapters = map[string]sourceRun{
	"acfun":    extra.AcFun,
	"niconico": niconico.Run,
	"showroom": extra.Showroom,
	"kick":     extra.Kick,
	"douyu":    extra.Douyu,
}

// BrowserEntry is intentionally plain text. Extension messages must come via
// the authenticated console, scoped to this profile, room and short-lived job.
type BrowserEntry struct {
	Author string `json:"author"`
	Text   string `json:"text"`
}

func (a *App) BrowserChat(profile, id, room, session string, entries []BrowserEntry) (string, error) {
	a.op.Lock()
	defer a.op.Unlock()
	if err := a.checkProfile(profile); err != nil {
		return "", err
	}
	site, ok := rooms.Lookup(id)
	if !ok || !site.Browser || room == "" || a.store.Settings().Extra[id] != room || len(entries) > 100 {
		return "", errors.New("请先选择对应的浏览器聊天室")
	}
	if session == "" && entries == nil {
		a.stopJob(id)
		ctx, j, report := a.newJob(id, true)
		key := config.Random()
		pulse := make(chan struct{}, 1)
		a.mu.Lock()
		j.browserSession = key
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
	if j == nil || session == "" || j.browserSession != session {
		a.mu.Unlock()
		return "", errors.New("浏览器接收已结束，请重新开启")
	}
	select {
	case j.browserPulse <- struct{}{}:
	default:
	}
	for _, e := range entries {
		if text := strings.TrimSpace(e.Text); text != "" {
			a.states[id] = State{"CONNECTED", "已收到浏览器评论"}
			a.Events.Publish(chat.Event{Platform: id, RoomID: room, Kind: "text", Text: text, AuthorName: strings.TrimSpace(e.Author)})
		}
	}
	a.mu.Unlock()
	return session, nil
}

// Extra sources share chat buffering and cancellation, but never receive the
// account credentials or alter the relay. Caller holds op.
func (a *App) connectExtra(r rooms.Room) (RoomConnection, error) {
	id := r.Platform
	run := extraAdapters[id]
	site, ok := rooms.Lookup(id)
	if !ok || run == nil && !site.Browser {
		return RoomConnection{}, errors.New("未找到可用的聊天源")
	}
	settings := a.store.Settings()
	if settings.Extra[id] != r.Room {
		if settings.Extra == nil {
			settings.Extra = make(map[string]string)
		}
		settings.Extra[id] = r.Room
		if err := a.store.Update(&settings, nil, false); err != nil {
			return RoomConnection{}, err
		}
		a.closeExtra(id)
	} else {
		a.stopJob(id)
	}
	if site.Browser {
		a.mu.Lock()
		a.states[id] = State{"DISCONNECTED", "请在浏览器中打开平台并选择获准读取的评论区"}
		a.mu.Unlock()
		return RoomConnection{Room: r, Next: "browser"}, nil
	}
	ctx, j, report := a.newJob(id, true)
	report("CONNECTING", "")
	go func() {
		defer a.finishJob(id, j)
		a.runChat(ctx, config.Target{ID: id, Room: r.Room}, chat.Config{Room: r.Room}, source{run: run}, report)
	}()
	return RoomConnection{Room: r, Next: "connecting"}, nil
}

func (a *App) closeExtra(id string) {
	a.stopJob(id)
	a.Events.ForgetSource(id)
	if a.Overlay.Status().Windows[id].Open {
		_ = a.Overlay.Set(id, overlay.Options{})
	}
	a.mu.Lock()
	delete(a.states, id)
	a.mu.Unlock()
}

func (a *App) stopExtra() {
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
	case "connect":
		_, err = a.connectExtra(r)
		return err
	case "disconnect":
		a.stopJob(id)
	case "clear":
		a.Events.Clear(id)
	case "remove":
		delete(s.Extra, id)
		if err := a.store.Update(&s, nil, false); err != nil {
			return err
		}
		a.closeExtra(id)
	default:
		return errors.New("未知的聊天室操作")
	}
	return nil
}

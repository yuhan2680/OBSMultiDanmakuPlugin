package app

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/chat"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/config"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/platform/bilibili"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/platform/twitch"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/platform/youtube"
)

type sourceRun func(context.Context, chat.Config, func(chat.Event), func(string, string)) error
type source struct {
	label string
	run   sourceRun
	live  func(context.Context, chat.Config) (bool, error)
}

// Registration is by platform and protocol. Alternate transports are never
// implicitly selected on authorization errors, service refusal or rate limits.
var sources = map[string]map[string]source{
	"youtube":  {"official": {label: "官方 YouTube Data API", run: youtube.Run}},
	"twitch":   {"official": {"官方 EventSub", twitch.Run, twitch.IsLive}, "irc": {"IRC 只读直连", twitch.RunIRC, twitch.IsLive}},
	"bilibili": {"official": {label: "官方开放平台", run: bilibili.Run}, "web": {"获准的直播间 Web 直连", bilibili.RunPublic, bilibili.IsLive}},
}

type Protocol struct {
	ID    string `json:"id"`
	Label string `json:"label"`
}

// Form exposes the actual registered protocols in the same order on each
// request. A console never offers a transport that the binary cannot run.
func protocolsFor(platform string) []Protocol {
	var protocols []Protocol
	for id, adapter := range sources[platform] {
		protocols = append(protocols, Protocol{id, adapter.label})
	}
	slices.SortFunc(protocols, func(a, b Protocol) int {
		if a.ID == b.ID {
			return 0
		}
		if a.ID == "official" {
			return -1
		}
		if b.ID == "official" {
			return 1
		}
		return strings.Compare(a.ID, b.ID)
	})
	return protocols
}

func sourceFor(t config.Target) (source, bool) {
	mode := t.Mode
	if mode == "" {
		mode = "official"
	}
	s, ok := sources[t.ID][mode]
	return s, ok
}

func (a *App) FetchIngest(ctx context.Context, id, video string, temporary bool) error {
	a.op.Lock()
	defer a.op.Unlock()
	t := a.store.Settings().Get(id)
	c := a.credentials(ctx, t, a.store.Temporary(id+"/token"))
	var base, key string
	var err error
	switch id {
	case "youtube":
		base, key, err = youtube.Ingest(ctx, c, video)
	case "twitch":
		if !t.IngestAccess {
			return errors.New("请先勾选读取 Twitch 推流密钥并重新授权")
		}
		base, key, err = twitch.Ingest(ctx, c)
	default:
		return errors.New("此平台暂不提供已授权的推流信息接口")
	}
	if err != nil {
		return err
	}
	return a.adoptIngest(t, base, key, temporary)
}

func (a *App) SendChat(ctx context.Context, profileID, id, text, replyID string, onlyConnected bool) error {
	if strings.TrimSpace(text) == "" || len([]rune(text)) > 500 || len(replyID) > 512 {
		return errors.New("请输入 1 至 500 个字符")
	}
	a.op.Lock()
	defer a.op.Unlock()
	if profileID != a.store.Profiles().Active {
		return errors.New("当前直播方案已更改，请重新打开设置")
	}
	if id == "bilibili" {
		return errors.New("该平台当前授权的接收接口未提供发送能力")
	}
	if onlyConnected {
		a.mu.Lock()
		connected := a.states[id].State == "CONNECTED"
		a.mu.Unlock()
		if !connected {
			return errors.New("聊天已断开，消息未发送")
		}
	}
	t := a.store.Settings().Get(id)
	if !t.SendEnabled {
		return errors.New("请在此平台设置中启用发送权限并完成授权")
	}
	c := a.credentials(ctx, t, a.store.Temporary(id+"/token"))
	switch id {
	case "youtube":
		return youtube.Send(ctx, c, text)
	case "twitch":
		return twitch.Send(ctx, c, text, replyID)
	}
	return errors.New("该平台当前授权的接收接口未提供发送能力")
}

// Check live state on opted-in operator channels. This scope is independent
// of the encoder listener. Offline transitions close the adapter/project.
func (s source) runWhileLive(ctx context.Context, c chat.Config, emit func(chat.Event), state func(string, string)) error {
	if s.live == nil {
		return s.run(ctx, c, emit, state)
	}
	on, err := s.live(ctx, c)
	if err != nil {
		return err
	}
	if !on {
		return chat.ErrWaiting
	}
	child, cancel := context.WithCancel(ctx)
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- s.run(child, c, emit, state) }()
	tick := time.NewTicker(time.Minute)
	defer tick.Stop()
	for {
		select {
		case e := <-done:
			return e
		case <-ctx.Done():
			cancel()
			<-done
			return ctx.Err()
		case <-tick.C:
			on, err = s.live(child, c)
			if err == nil && !on || errors.Is(err, chat.ErrAction) {
				cancel()
				<-done
				if err != nil {
					return err
				}
				return chat.ErrWaiting
			}
		}
	}
}

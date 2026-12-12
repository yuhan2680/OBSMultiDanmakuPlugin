package app

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/chat"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/config"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/partner"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/platform/bilibili"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/platform/extra"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/platform/extra/huya"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/platform/niconico"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/platform/twitch"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/platform/youtube"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/rooms"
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
	"tiktok":      {"tikfinity": {label: "TikFinity · 第三方桌面工具", run: extra.TikFinity}},
	"live17":      {"obs17": {label: "17LIVE · 官方 OBS 插件联动", run: extra.OBS17}, "web": {label: "17LIVE · 获准的只读直连", run: extra.Live17Web}},
	"acfun":       {"web": {label: "只读直连", run: extra.AcFun}},
	"niconico":    {"web": {label: "只读直连", run: niconico.Run}, "nair": {label: "N Air · 官方工具 HTTP 联动", run: localSource("niconico")}},
	"showroom":    {"web": {label: "实时评论与礼物", run: extra.ShowroomLive}, "poll": {label: "评论轮询", run: extra.Showroom}},
	"kick":        {"web": {label: "只读直连", run: extra.Kick}, "official": {label: "Kick 官方事件", run: partnerSource("kick")}},
	"soop":        {"web": {label: "只读直连", run: extra.SoopWeb}, "official": {label: "SOOP 官方聊天室", run: extra.SoopOfficial}},
	"picarto":     {"official": {label: "Picarto · 官方机器人", run: extra.Picarto}, "web": {label: "Picarto · 获准的只读直连", run: extra.PicartoWeb}},
	"rumble":      {"official": {label: "Rumble · 官方直播 API", run: extra.Rumble}, "web": {label: "Rumble · 获准的只读直连", run: extra.RumbleWeb}},
	"altstream":   {"official": {label: "Altstream · 官方实时事件", run: extra.Altstream}, "poll": {label: "Altstream · 官方轮询", run: extra.AltstreamPoll}},
	"owncast":     {"official": {label: "Owncast · 官方签名回调", run: localSource("owncast")}, "web": {label: "Owncast · 匿名访客直连", run: extra.OwncastWeb}},
	"cime":        {"web": {label: "只读直连", run: extra.CiMeWeb}, "official": {label: "CiMe 官方事件", run: creatorSource(nil)}},
	"vklive":      {"web": {label: "VK Video Live · 获准的只读直连", run: extra.VKWeb}, "official": {label: "VK Video Live · 官方聊天", run: creatorSource(nil)}},
	"chzzk":       {"web": {label: "只读直连", run: extra.ChzzkWeb}, "official": {label: "CHZZK 官方事件", run: creatorSource(nil)}},
	"douyu":       {"web": {label: "只读直连", run: extra.Douyu}},
	"huya":        {"official": {label: "虎牙 · 主播小程序", run: partnerSource("huya")}, "web": {label: "虎牙 · 获准的只读直连", run: huya.Run}},
	"douyin":      {"official": {label: "抖音 · 获批玩法互动", run: partnerSource("douyin")}},
	"kuaishou":    {"official": {label: "快手 · 获批玩法互动", run: partnerSource("kuaishou")}, "web": {label: "快手 · 获准的只读直连", run: extra.KuaishouWeb}},
	"twitcasting": {"official": {label: "官方 API v2", run: creatorSource(extra.TwitCasting)}, "web": {label: "TwitCasting · 获准的只读直连", run: extra.TwitCastingWeb}},
	"youtube":     {"official": {label: "官方 YouTube Data API", run: youtube.Run}, "web": {label: "网页只读 · YouTube", run: youtube.RunWeb}},
	"twitch":      {"official": {"官方 EventSub", twitch.Run, twitch.IsLive}, "irc": {"IRC 只读直连", twitch.RunIRC, twitch.IsLive}},
	"bilibili":    {"official": {label: "官方开放平台", run: bilibili.Run}, "web": {"获准的直播间 Web 直连", bilibili.RunPublic, bilibili.IsLive}},
}

func creatorSource(public sourceRun) sourceRun {
	return func(ctx context.Context, c chat.Config, emit func(chat.Event), report func(string, string)) error {
		if c.Creator != nil {
			return c.Creator.Read(ctx, c, emit, report)
		}
		if public != nil {
			return public(ctx, c, emit, report)
		}
		return chat.ErrAction
	}
}

func partnerSource(id string) sourceRun {
	return func(ctx context.Context, c chat.Config, emit func(chat.Event), report func(string, string)) error {
		return partner.Receive(ctx, id, c, emit, report)
	}
}

func init() {
	for _, site := range rooms.Sites {
		if sources[site.ID] == nil {
			sources[site.ID] = make(map[string]source)
		}
		sources[site.ID]["local"] = source{label: "本机接收 · 自有授权应用", run: localSource(site.ID)}
	}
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
	if _, ok := rooms.Lookup(platform); ok {
		protocols = append(protocols, Protocol{"browser", "浏览器扩展"})
	}
	return protocols
}

func sourceFor(t config.Target) (source, bool) {
	mode := t.Mode
	if mode == "" {
		mode = "official"
		if site, ok := rooms.Lookup(t.ID); ok {
			mode = site.DefaultMode()
		}
	}
	s, ok := sources[t.ID][mode]
	return s, ok
}

func (a *App) FetchIngest(ctx context.Context, profileID, id, video string, temporary bool) error {
	return a.FetchIngestAt(ctx, profileID, "", id, video, temporary)
}
func (a *App) FetchIngestAt(ctx context.Context, profileID, revision, id, video string, temporary bool) error {
	a.op.Lock()
	defer a.op.Unlock()
	if err := a.checkRevision(revision); err != nil {
		return err
	}
	if err := a.checkProfile(profileID); err != nil {
		return err
	}
	a.mu.Lock()
	authorizing := a.states[id].State == "AUTHORIZING"
	a.mu.Unlock()
	if authorizing {
		return errors.New("请等待当前授权操作结束后再获取推流信息")
	}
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

func (a *App) changeRecipient(id string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.recipients[id] = config.Random()
}

func (a *App) SendChat(ctx context.Context, profileID, id, recipient, text, replyID string, onlyConnected bool) error {
	if strings.TrimSpace(text) == "" || len([]rune(text)) > 500 || len(replyID) > 512 {
		return errors.New("请输入 1 至 500 个字符")
	}
	a.op.Lock()
	defer a.op.Unlock()
	if err := a.checkProfile(profileID); err != nil {
		return err
	}
	if id == "bilibili" {
		return errors.New("该平台当前授权的接收接口未提供发送能力")
	}
	a.mu.Lock()
	state := a.states[id].State
	currentRecipient := a.recipients[id]
	a.mu.Unlock()
	if state == "AUTHORIZING" {
		return errors.New("请等待授权操作完成后再发送消息")
	}
	if recipient == "" || recipient != currentRecipient {
		return errors.New("频道或授权已更改，请重新打开发送面板")
	}
	if onlyConnected && state != "CONNECTED" {
		return errors.New("聊天已断开，消息未发送")
	}
	t := a.store.Settings().Get(id)
	if !t.SendEnabled || t.ID == "youtube" && t.Mode == "web" {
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

func (a *App) ChatExport(profileID, revision, platform string) ([]chat.Event, error) {
	a.op.Lock()
	defer a.op.Unlock()
	if err := a.checkProfile(profileID); err != nil {
		return nil, err
	}
	if revision == "" || revision != a.store.Revision() {
		return nil, errors.New("设置已变化，请重新核对聊天来源和保存权限")
	}
	if platform == "picarto" {
		return nil, errors.New("Picarto 仅供实时显示，无法导出聊天记录")
	}
	return a.Events.Snapshot(platform), nil
}

func (a *App) ConfirmPrivateMix(ctx context.Context, profileID string, expected chat.MixCandidate, ownerAgreement, privateUse bool) error {
	return a.confirmPrivateMix(ctx, profileID, expected, ownerAgreement, privateUse, youtube.VerifyPrivateSource)
}
func (a *App) EndPrivateMix(profileID, session string) error {
	a.op.Lock()
	defer a.op.Unlock()
	if err := a.checkProfile(profileID); err != nil {
		return err
	}
	a.Events.EndYouTubeMix(session)
	return nil
}
func (a *App) confirmPrivateMix(ctx context.Context, profileID string, expected chat.MixCandidate, ownerAgreement, privateUse bool, verify func(context.Context, chat.Config, chat.MixCandidate) error) error {
	a.op.Lock()
	defer a.op.Unlock()
	if err := a.checkProfile(profileID); err != nil {
		return err
	}
	if !ownerAgreement || !privateUse {
		return errors.New("请确认内容所有者协议涵盖此频道的私有合组，并确认仅限本人查看")
	}
	if expected.Connection == "" || a.Events.MixCandidate() != expected {
		return chat.ErrMixSource
	}
	t := a.store.Settings().Get("youtube")
	if t.PublicAPIKey || t.ClientID != expected.Client {
		return chat.ErrMixSource
	}
	if err := verify(ctx, a.credentials(ctx, t, a.store.Temporary("youtube/token")), expected); err != nil {
		return err
	}
	_, err := a.Events.GrantYouTubeMix(expected, time.Now().Add(time.Hour))
	return err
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

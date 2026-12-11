package app

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/config"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/media"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/partner"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/partner/bililive"
)

var errLiveBusy = errors.New("请先结束或取消当前哔哩哔哩合作开播")
var errLiveChanged = errors.New("本场直播状态已更改，请查看最新状态后重试")

type BiliCommand struct {
	Action   string `json:"action"`
	Revision string `json:"revision,omitempty"`
	Origin   string `json:"origin,omitempty"`
	PairKey  string `json:"pairKey,omitempty"`
	Confirm  bool   `json:"confirm,omitempty"`
}

type BiliStatus struct {
	Revision string `json:"revision"`
	Stage    string `json:"stage"`
	Account  string `json:"account,omitempty"`
	Area     int    `json:"area,omitempty"`
	Enabled  bool   `json:"enabled"`
	Detail   string `json:"detail,omitempty"`
}

type biliSession struct {
	view        BiliStatus
	client      *bililive.Client
	queue       chan string
	grant       string
	target      endpoint
	consent     bool
	lastContact time.Time
}

// BiliLive never uses the persisted manual destination. Only a second
// explicit operator action may forward OBS video to the current grant.
func (a *App) BiliLive(profile string, in BiliCommand) error {
	return a.biliCommand(profile, in, nil, 2*time.Second)
}

func (a *App) biliCommand(profile string, in BiliCommand, rt http.RoundTripper, poll time.Duration) error {
	a.op.Lock()
	defer a.op.Unlock()
	if err := a.checkProfile(profile); err != nil {
		return err
	}
	if a.root.Err() != nil {
		return errLiveChanged
	}
	b := a.bili
	if in.Action == "begin" {
		if b != nil {
			return errLiveBusy
		}
		if a.store.Settings().Get("bilibili").Enabled {
			return errors.New("请先停用哔哩哔哩的手动推流目标")
		}
		if !in.Confirm || !partner.ValidKey(in.PairKey) || a.launch == nil {
			return errors.New("请确认应用已获批，并填写服务器配对密钥")
		}
		client, err := bililive.NewClient(in.Origin, rt)
		if err != nil {
			return err
		}
		b = &biliSession{client: client, queue: make(chan string, 1), view: BiliStatus{Revision: config.Random(), Stage: "connecting"}, lastContact: time.Now()}
		a.bili = b
		a.publishBili()
		a.biliWatch.Go(func() { a.watchBili(b, in.PairKey, poll) })
		return nil
	}
	if b == nil || in.Revision != b.view.Revision {
		return errLiveChanged
	}
	switch in.Action {
	case "start":
		if b.view.Stage != bililive.Ready || !in.Confirm || b.consent || b.view.Detail != "" {
			return errLiveChanged
		}
		b.view.Stage = bililive.Starting
		b.consent = true
		b.queue <- "start"
	case "enable", "pause":
		if in.Action == "enable" && (b.view.Stage != bililive.Live || !b.consent || b.view.Detail != "" || b.target.key == "") {
			return errLiveChanged
		}
		on := in.Action == "enable"
		if err := a.applyTarget("bilibili", b.target, on); err != nil {
			return err
		}
		b.view.Enabled = on
	case "end":
		if b.view.Stage == bililive.Starting || b.view.Stage == bililive.Stopping || b.consent && !in.Confirm {
			return errLiveChanged
		}
		a.disableBili(b)
		b.view.Detail = ""
		b.view.Stage = bililive.Stopping
		b.queue <- "end"
	case "forget":
		if !in.Confirm || b.view.Stage != "unreachable" && b.view.Stage != bililive.Unknown {
			return errLiveChanged
		}
		a.disableBili(b)
		a.bili = nil
		b.queue <- "forget"
	default:
		return errLiveChanged
	}
	a.publishBili()
	return nil
}

func (a *App) publishBili() {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.biliStatus = BiliStatus{}
	if a.bili != nil {
		a.biliStatus = a.bili.view
	}
}

func (a *App) disableBili(b *biliSession) {
	_ = a.applyTarget("bilibili", endpoint{}, false)
	b.target = endpoint{}
	b.grant = ""
	b.view.Enabled = false
}

func (a *App) BiliGrant(revision string) string {
	a.op.Lock()
	defer a.op.Unlock()
	if b := a.bili; b != nil && b.view.Revision == revision && b.view.Stage == bililive.Scanning {
		return b.grant
	}
	return ""
}

// Network I/O is serialized on this worker, never under the application lock.
// Status can recover a lost start response but is never allowed to start a show.
func (a *App) watchBili(b *biliSession, key string, poll time.Duration) {
	ctx := a.root
	defer func() {
		if ctx.Err() != nil {
			// Run concurrently with chat shutdown inside the process exit budget.
			cleanup, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			_ = b.client.End(cleanup)
		}
	}()
	op := "begin"
	for ctx.Err() == nil {
		var v bililive.Result
		var err error
		switch op {
		case "begin":
			v, err = b.client.Begin(ctx, key, a.launch)
			key = ""
		case "start":
			v, err = b.client.Start(ctx)
		case "end":
			err = b.client.End(ctx)
		case "forget":
			cleanup, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			b.client.Forget(cleanup)
			cancel()
			return
		default:
			v, err = b.client.Status(ctx)
		}
		if !a.op.lockContext(ctx) {
			return
		}
		if a.bili != b {
			a.op.Unlock()
			if len(b.queue) > 0 && <-b.queue == "forget" {
				b.client.Forget(ctx)
			}
			return
		}
		// The operator may have queued an action while a status request was
		// outstanding. Never let that stale result roll the action back.
		if len(b.queue) == 0 {
			if op == "end" && (err == nil || errors.Is(err, partner.ErrExpired) && !b.consent) {
				a.bili = nil
				a.publishBili()
				a.op.Unlock()
				return
			}
			a.updateBili(b, op, v, err)
			a.publishBili()
		}
		stage := b.view.Stage
		a.op.Unlock()
		var wake <-chan time.Time
		switch stage {
		case "unreachable", bililive.Failed, bililive.Unknown:
			// Await an explicit retry or local dismissal.
		case bililive.Live:
			wake = time.After(max(poll, 10*time.Second))
		default:
			wake = time.After(poll)
		}
		select {
		case <-ctx.Done():
			return
		case op = <-b.queue:
		case <-wake:
			op = "status"
		}
	}
}

func (a *App) updateBili(b *biliSession, op string, v bililive.Result, err error) {
	if err != nil {
		b.view.Detail = err.Error()
		switch {
		case op == "end":
			b.view.Stage = "unreachable"
			b.view.Detail = "无法确认下播，请重试或在直播中心确认已下播再移除本场"
		case op == "begin" || errors.Is(err, partner.ErrExpired) || errors.Is(err, partner.ErrRejected) || time.Since(b.lastContact) > 90*time.Second:
			a.disableBili(b)
			b.view.Stage = bililive.Failed
			if b.consent {
				b.view.Stage = "unreachable"
				b.view.Detail = "开播状态未知，已停用本机输出。请在直播中心核对状态"
			}
		}
		return
	}
	b.lastContact = time.Now()
	if b.view.Area != 0 && b.view.Area != v.Area || b.view.Account != "" && b.view.Account != v.Account ||
		v.Stage == bililive.Live && !b.consent || b.consent && (v.Stage == bililive.Ready || v.Stage == bililive.Scanning || v.Stage == bililive.Authorizing) ||
		b.view.Stage == bililive.Live && v.Stage != bililive.Live {
		a.disableBili(b)
		b.view.Stage = "unreachable"
		b.view.Detail = "合作服务返回的场次不匹配，请核对直播中心"
		return
	}
	b.view.Stage, b.view.Area, b.view.Account, b.view.Detail = v.Stage, v.Area, v.Account, ""
	b.grant = ""
	switch v.Stage {
	case bililive.Scanning:
		b.grant = v.GrantURL
	case bililive.Failed:
		b.view.Detail = "未能授权或开播，请核对账号、合作权限与身份验证"
	case bililive.Unknown:
		b.view.Detail = "开播结果未知，请在直播中心核对，勿重复开播"
	case bililive.Live:
		if v.PushURL == "" && b.target.key != "" {
			return
		}
		base, key, err := media.SplitIngest("bilibili", v.PushURL, true)
		ep := endpoint{base, key}
		if err != nil || key == "" || b.target.key != "" && ep != b.target {
			a.disableBili(b)
			b.view.Stage = "unreachable"
			b.view.Detail = "已开播，但推流地址无效或已更改，请结束本场"
			return
		}
		b.target = ep
	}
}

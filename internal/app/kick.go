package app

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode"

	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/config"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/media"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/platform/kickauth"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/platform/oauth"
)

const kickID = "kick"

var errKickStop = errors.New("请先停用 Kick 转推，再更换频道或移除直播间。")
var errKickChanged = errors.New("Kick 频道或推流信息已更改，请刷新后重试。")

// This output does not depend on which chat transport is selected. A
// browser grant, a webhook subscription and spectator chat are independent.
type kickTransfer struct {
	status   KickStatus
	target   endpoint
	callback *oauth.CallbackReceiver
	cancel   context.CancelFunc
}

type KickStatus struct {
	Room        string `json:"room,omitempty"`
	Revision    string `json:"revision,omitempty"`
	Authorizing bool   `json:"authorizing"`
	Ready       bool   `json:"ready"`
	Enabled     bool   `json:"enabled"`
	Error       string `json:"error,omitempty"`
}

type KickCommand struct {
	Action   string `json:"action"`
	Room     string `json:"room"`
	Revision string `json:"revision"`
	Client   string `json:"client"`
	Secret   string `json:"secret"`
}

// Caller holds op. Only non-sensitive fields reach status or the SSE feed.
func (a *App) publishKick() {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.kickStatus = KickStatus{}
	a.kickReply = nil
	if k := a.kick; k != nil {
		k.status.Revision = config.Random()
		a.kickStatus = k.status
		a.kickReply = k.callback
	}
}

func (a *App) forgetKick() {
	if a.kick == nil {
		return
	}
	if a.kick.cancel != nil {
		a.kick.cancel()
	}
	a.engine.RemoveTarget(kickID)
	a.kick = nil
	a.publishKick()
}

func (a *App) KickAction(profile, settingsRevision string, in KickCommand) error {
	a.op.Lock()
	defer a.op.Unlock()
	if err := a.checkProfile(profile); err != nil {
		return err
	}
	if in.Room == "" || in.Room != a.store.Settings().Extra[kickID] || a.root.Err() != nil {
		return errKickChanged
	}
	k := a.kick
	if k == nil {
		if in.Revision != "" || in.Action != "authorize" {
			return errKickChanged
		}
	} else if k.status.Room != in.Room || (in.Action != "stop" && in.Revision != k.status.Revision) {
		return errKickChanged
	}
	switch in.Action {
	case "authorize":
		if err := a.checkRevision(settingsRevision); err != nil {
			return err
		}
		if k != nil && (k.status.Ready || k.status.Authorizing) {
			return errKickChanged
		}
		if in.Client == "" || len(in.Client) > 300 || in.Secret == "" || len(in.Secret) > 2048 ||
			strings.IndexFunc(in.Client+in.Secret, func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) }) >= 0 {
			return errors.New("请先填写有效的 Kick Client ID 和 Client Secret。")
		}
		if a.launch == nil {
			return errors.New("无法在系统浏览器中打开授权页")
		}
		callback := fmt.Sprintf("http://localhost:%d/oauth/kick", a.uiPort)
		a.beginKick(profile, in.Room, func(ctx context.Context, receiver *oauth.CallbackReceiver) (string, string, error) {
			return kickauth.ReadIngest(ctx, in.Room, in.Client, in.Secret, callback, receiver.Browser(a.launch), receiver.Replies())
		})
	case "start", "stop":
		if !k.status.Ready {
			return errKickChanged
		}
		start := in.Action == "start"
		if err := a.applyTarget(kickID, k.target, start); err != nil {
			return err
		}
		k.status.Enabled = start
		a.publishKick()
	case "forget":
		a.forgetKick()
	default:
		return errors.New("未知操作")
	}
	return nil
}

// Caller holds op. Network requests never delay a stop, chat operation or
// profile change. A late reply cannot repopulate a discarded target.
func (a *App) beginKick(profile, room string, read func(context.Context, *oauth.CallbackReceiver) (string, string, error)) {
	ctx, cancel := context.WithTimeout(a.root, 5*time.Minute)
	k := &kickTransfer{status: KickStatus{Room: room, Authorizing: true}, callback: oauth.NewCallbackReceiver(), cancel: cancel}
	a.kick = k
	a.publishKick()
	a.kickWatch.Add(1)
	go func() {
		defer a.kickWatch.Done()
		defer cancel()
		server, key, err := read(ctx, k.callback)
		if !a.op.lockContext(a.root) {
			return
		}
		defer a.op.Unlock()
		if a.kick != k || a.checkProfile(profile) != nil || a.store.Settings().Extra[kickID] != room {
			return
		}
		k.callback = nil
		k.cancel = nil
		k.status.Authorizing = false
		switch {
		case ctx.Err() != nil:
			k.status.Error = "Kick 授权已取消或超时，请重新授权。"
		case err != nil:
			k.status.Error = safeDetail(err, "Kick 取码失败，请核对应用与主播授权。")
		case key == "" || media.ValidateTarget(kickID, server, key) != nil:
			k.status.Error = "Kick 未返回可用的安全推流地址与密钥，请检查权限或手动设置"
		default:
			k.target = endpoint{url: server, key: key}
			k.status.Ready = true
		}
		a.publishKick()
	}()
}

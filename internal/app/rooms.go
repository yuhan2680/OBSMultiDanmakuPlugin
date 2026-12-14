package app

import (
	"context"
	"errors"

	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/config"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/rooms"
)

type RoomConnection struct {
	rooms.Room
	Next   string `json:"next"`
	Detail string `json:"detail,omitempty"`
}

type ProtocolChoice struct {
	Platform    string `json:"platform"`
	Room        string `json:"room"`
	Expected    string `json:"expected"`
	Mode        string `json:"mode"`
	Revision    string `json:"revision,omitempty"`
	Reauthorize bool   `json:"reauthorize,omitempty"`
	FromPaste   bool   `json:"fromPaste,omitempty"`
}

// ConnectRoom preserves unrelated platform, output and account settings. A
// missing account returns a continuation for the console instead of starting
// a connection that cannot succeed. The request does not enable any output.
func (a *App) ConnectRoom(ctx context.Context, profileID, link string, temporary bool, chooseWeb ...bool) (RoomConnection, error) {
	return a.ConnectSelectedRoom(ctx, profileID, link, temporary, len(chooseWeb) > 0 && chooseWeb[0], nil)
}

// ConnectSelectedRoom binds a choice to the exact room shown in the preview.
// No connection is opened to the default source while selecting an alternative.
func (a *App) ConnectSelectedRoom(ctx context.Context, profileID, link string, temporary, web bool, choice *ProtocolChoice) (RoomConnection, error) {
	// Pin the form generation before link resolution. Even a quick submit
	// without a preview may need a slow network redirect.
	revision := a.store.Revision()
	if choice != nil {
		revision = choice.Revision
	}
	r, err := rooms.Resolve(ctx, link)
	if err != nil {
		return RoomConnection{}, err
	}
	a.op.Lock()
	defer a.op.Unlock()
	if err := a.checkProfile(profileID); err != nil {
		return RoomConnection{}, err
	}
	if err := ctx.Err(); err != nil {
		return RoomConnection{}, err
	}
	if err := a.checkRoomRevision(revision); err != nil {
		return RoomConnection{}, err
	}
	if web && (choice != nil || r.Platform != "youtube") {
		return RoomConnection{}, errors.New("该平台不支持所选聊天协议")
	}
	if choice != nil && choice.FromPaste {
		// Recheck under the same lock as the write. A stale preview must not
		// replace a room, change protocols, clear a grant or start OAuth.
		site, ok := rooms.Lookup(r.Platform)
		if !ok || !guestOnPaste(site) || r.AcFunWidget() || choice.Reauthorize ||
			choice.Expected != site.DefaultMode() || choice.Mode != choice.Expected ||
			a.store.Settings().Extra[r.Platform] != "" || a.store.Has(r.Platform+"/account") ||
			a.store.Has(r.Platform+"/credential") {
			return RoomConnection{}, errors.New("请核对房间和接入协议后手动连接")
		}
	}
	if _, ok := rooms.Lookup(r.Platform); ok {
		return a.connectExtra(r, choice, false)
	}
	next := a.store.Settings()
	previous := next.Get(r.Platform)
	target := previous
	target.Room = r.Room
	var edits map[string]string
	if choice != nil {
		expected := previous.Mode
		if expected == "" {
			expected = "official"
		}
		if choice.Platform != r.Platform || choice.Room != r.Room || choice.Expected != expected {
			return RoomConnection{}, errors.New("直播间或协议已更改，请重新打开设置")
		}
		if _, ok := sources[r.Platform][choice.Mode]; !ok {
			return RoomConnection{}, errors.New("该平台不支持所选聊天协议")
		}
		// Twitch grants require different scopes for IRC and EventSub.
		// Like a settings edit, leave ingest fields and output unchanged.
		if target.ID == "twitch" && expected != choice.Mode && a.store.Has("twitch/token") {
			if !choice.Reauthorize {
				return RoomConnection{}, errors.New("切换 Twitch 聊天协议需要重新授权，请确认后重试。")
			}
			edits = map[string]string{"twitch/token": ""}
		}
		target.Mode = choice.Mode
	} else if web {
		target.Mode = "web"
	} else if target.ID == "bilibili" && target.Mode == "" && !target.Approved {
		// A first paste before preview keeps the existing setup shortcut.
		// An explicitly selected official mode must never change implicitly.
		target.Mode = "web"
	}
	if target.ID == "youtube" && target.Mode == "web" || target.ID == "twitch" && target.Mode == "irc" && target.ClientID == "" {
		target.AutoLive = false
	}
	if target.ID == "youtube" && rooms.YouTubeChannel(r.Room) && target.Mode != "web" {
		return RoomConnection{Room: r, Next: "choose-web", Detail: "频道主页需使用网页只读模式，也可以粘贴本场视频链接。"}, nil
	}
	if previous.Room != target.Room {
		target.DirectReadApproved = false
	}
	for i := range next.Targets {
		if next.Targets[i].ID == target.ID {
			next.Targets[i] = target
		}
	}
	if err := next.Validate(); err != nil {
		return RoomConnection{}, err
	}
	if previous != target {
		a.stopJob(target.ID)
		if target.ID == "bilibili" && previous.Room != target.Room {
			// A manually supplied chat server/token belongs to the old room.
			// The new room must discover its own connection credentials.
			edits = map[string]string{"bilibili/webEndpoint": "", "bilibili/webToken": ""}
		}
		if err := a.store.Update(&next, edits, temporary); err != nil {
			return RoomConnection{}, err
		}
		a.Events.ForgetSource(target.ID)
		a.resetEmotes()
		a.changeRecipient(target.ID)
	}
	result := RoomConnection{Room: r}
	result.Next, result.Detail = a.roomContinuation(target)
	if result.Next != "connecting" {
		// Do not let auto-discovery race the operator's setup or consent.
		a.manualStop[target.ID] = true
		return result, nil
	}
	delete(a.autoJobs, target.ID)
	delete(a.manualStop, target.ID)
	if err := a.chatAction(target.ID, "connect", temporary); err != nil {
		return RoomConnection{}, err
	}
	return result, nil
}

func (a *App) roomContinuation(t config.Target) (string, string) {
	has := func(key string) bool { return a.store.Has(t.ID + "/" + key) }
	switch t.ID {
	case "youtube":
		if t.Mode == "web" {
			return "connecting", ""
		}
		if t.PublicAPIKey && !has("apiKey") {
			return "configure", "当前选择了 YouTube 公开 API Key 模式，请补充 API Key 或改用 OAuth 读取"
		}
		if t.ClientID == "" {
			return "configure", "已识别 YouTube 直播；请保存桌面 OAuth 应用信息，随后将在浏览器授权并连接聊天"
		}
		if !has("token") {
			return "authorize", "请在浏览器授权 YouTube 账号，完成后自动连接聊天"
		}
	case "twitch":
		if t.Mode == "irc" && t.ClientID == "" && !has("token") {
			if t.DirectReadApproved {
				return "connecting", ""
			}
			return "configure", "请填写 Twitch 应用 Client ID 并授权。仅获得书面许可的客户端可使用访客 IRC。"
		}
		if t.ClientID == "" {
			return "configure", "已识别 Twitch 频道；请保存 Public OAuth 应用 Client ID，随后将在浏览器授权并连接聊天"
		}
		if !has("token") {
			return "authorize", "请在浏览器授权 Twitch 账号，完成后自动连接聊天"
		}
	case "bilibili":
		if t.Mode == "web" {
			if !t.DirectReadApproved {
				return "configure", "已识别哔哩哔哩直播间；请完成房间 Web 接入设置后继续连接"
			}
		} else if !t.Approved || t.AppID == "" || !has("accessKey") || !has("accessSecret") || !has("identityCode") {
			return "configure", "已识别哔哩哔哩直播间；请完成开放平台应用和主播身份码设置后继续连接"
		}
	}
	return "connecting", ""
}

package app

import (
	"errors"
	"strings"
	"unicode"

	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/config"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/partner"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/platform/extra"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/rooms"
)

type ExtraSite struct {
	rooms.Site
	Protocols           []Protocol `json:"protocols"`
	Default             string     `json:"defaultMode"`
	AccountKind         string     `json:"accountKind,omitempty"`
	RequiresWebApproval bool       `json:"webApproval,omitempty"`
	CanFetchIngest      bool       `json:"canFetchIngest,omitempty"`
	PasteConnect        bool       `json:"pasteConnect,omitempty"`
}

// Only reviewed read-only guest sources may be added by the paste shortcut.
// New adapters, authenticated modes and one-broadcast approvals stay manual.
func guestOnPaste(site rooms.Site) bool {
	switch site.ID {
	case "acfun", "niconico", "showroom", "kick", "soop", "chzzk", "cime", "douyu":
		return site.DefaultMode() == "web" && !site.WebApproval()
	case "altstream":
		return site.DefaultMode() == "official" && site.AccountKind() == ""
	}
	return false
}

func ExtraSites() []ExtraSite {
	available := make([]ExtraSite, 0, len(rooms.Sites))
	for _, site := range rooms.Sites {
		available = append(available, ExtraSite{
			Site: site, Protocols: protocolsFor(site.ID), Default: site.DefaultMode(),
			AccountKind: site.AccountKind(), CanFetchIngest: site.ID == kickID || creatorPlatform(site.ID),
			RequiresWebApproval: site.WebApproval(), PasteConnect: guestOnPaste(site),
		})
	}
	return available
}

type ProtocolEdit struct {
	Revision    string `json:"revision"`
	Platform    string `json:"platform"`
	Room        string `json:"room"`
	Expected    string `json:"expected"`
	Mode        string `json:"mode"`
	Account     string `json:"account,omitempty"`
	Credential  string `json:"credential,omitempty"`
	SessionOnly bool   `json:"sessionOnly,omitempty"`
	Clear       bool   `json:"clear,omitempty"`
}

func (a *App) extraReady(cfg config.Settings) map[string]bool {
	result := map[string]bool{}
	for id := range cfg.Extra {
		if a.store.Has(id+"/account") && (id == vkID || a.store.Has(id+"/credential")) {
			result[id] = true
		}
	}
	return result
}

func (a *App) checkRoomRevision(revision string) error {
	if revision == "" || revision != a.store.Revision() {
		return errors.New("设置已更新，请重新粘贴直播链接或重新打开接入协议。")
	}
	return nil
}

// SetProtocol commits the protocol and any new credential pair as one edit.
// A change invalidates the previous source, including buffered browser batches.
func (a *App) SetProtocol(profile string, in ProtocolEdit) error {
	a.op.Lock()
	defer a.op.Unlock()
	if err := a.checkProfile(profile); err != nil {
		return err
	}
	if err := a.checkRoomRevision(in.Revision); err != nil {
		return err
	}
	cfg := a.store.Settings()
	id := in.Platform
	site, ok := rooms.Lookup(id)
	if !ok || in.Room == "" || cfg.Extra[id] != in.Room || cfg.ExtraMode(id) != in.Expected {
		return errors.New("直播间或协议已更改，请重新打开设置")
	}
	if !site.Supports(in.Mode) {
		return errors.New("该平台不支持所选聊天协议")
	}
	account, credential := strings.TrimSpace(in.Account), strings.TrimSpace(in.Credential)
	if site.AccountKind() == "token" {
		// An owner token is bound to the pasted channel and stays in memory.
		if account != "" {
			return errors.New("平台接口凭据格式无效")
		}
		if credential != "" {
			account, _, _ = strings.Cut(in.Room, "/")
		}
		in.SessionOnly = true
	}
	changes := map[string]string{}
	supplied := account != "" || credential != ""
	if supplied || in.Clear {
		if site.AccountKind() == "" || in.Clear && supplied {
			return errors.New("平台接口凭据格式无效")
		}
		if !in.Clear {
			if in.Mode != "official" || account == "" || id != vkID && credential == "" {
				return errors.New("请同时填写本平台的两项凭据，或同时留空保留原值")
			}
			if err := validateAccount(id, account, credential); err != nil {
				return err
			}
		}
		changes[id+"/account"], changes[id+"/credential"] = account, credential
	}
	if in.Mode == in.Expected && len(changes) == 0 {
		return nil
	}
	if creatorPlatform(id) && a.creators[id] != nil && a.creators[id].status.Enabled {
		return errCreatorStop
	}
	if cfg.ExtraModes == nil {
		cfg.ExtraModes = make(map[string]string)
	}
	cfg.ExtraModes[id] = in.Mode
	if err := a.store.Update(&cfg, changes, in.SessionOnly); err != nil {
		return err
	}
	a.stopJob(id)
	if creatorPlatform(id) {
		a.forgetCreator(id)
	}
	a.Events.ForgetSource(id)
	a.resetEmotes()
	return nil
}

func validateAccount(id, account, credential string) error {
	if id == vkID && (!extra.VKClientID(account) || credential != "") {
		return errors.New("VK Video Live 只需要应用的 Client ID，请勿提供应用密钥或用户令牌")
	}
	if id == "rumble" && !extra.ValidRumbleGrant(credential) {
		return errors.New("请从 Rumble 账户设置复制完整的直播 API 网址")
	}
	if id == "picarto" && !extra.ValidPicartoToken(credential) {
		return errors.New("平台接口凭据格式无效")
	}
	if len(account) > 300 || len(credential) > 2048 || strings.IndexFunc(account+credential, unicode.IsControl) >= 0 {
		return errors.New("平台接口凭据格式无效")
	}
	site, _ := rooms.Lookup(id)
	switch site.AccountKind() {
	case "partner":
		if _, err := partner.Origin(account); err != nil {
			return err
		}
		if partner.ValidKey(credential) {
			return nil
		}
		return errors.New("请填写合作服务器生成的配对密钥")
	case "app", "token":
		if !strings.Contains(account, ":") && strings.IndexFunc(account+credential, unicode.IsSpace) < 0 {
			return nil
		}
	}
	return errors.New("平台接口凭据格式无效")
}

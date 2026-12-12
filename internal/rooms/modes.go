package rooms

// The default preserves existing profiles. Only the operator can change
// transport. A service refusal never falls back to a different protocol.
func (s Site) DefaultMode() string {
	if s.ID == "owncast" || s.ID == "rumble" || s.ID == "picarto" || s.ID == "altstream" || s.ID == "vklive" {
		return "official"
	}
	if s.Browser {
		return "browser"
	}
	return "web"
}

// A saved protocol choice is never a grant to open a gated viewer socket.
func (s Site) WebApproval() bool {
	return s.ID == "huya" || s.ID == "kuaishou" || s.ID == "twitcasting" || s.ID == "rumble" || s.ID == "live17" || s.ID == "picarto" || s.ID == "owncast" || s.ID == "vklive"
}

func (s Site) Supports(mode string) bool {
	switch mode {
	case "browser", "local":
		return true
	case "nair":
		return s.ID == "niconico"
	case "tikfinity":
		return s.ID == "tiktok"
	case "obs17":
		return s.ID == "live17"
	case "web":
		return s.DefaultMode() == "web" || s.WebApproval()
	case "poll":
		return s.ID == "showroom" || s.ID == "altstream"
	case "official":
		return s.ID == "owncast" || s.ID == "altstream" || s.AccountKind() != ""
	}
	return false
}

func (s Site) AccountKind() string {
	switch s.ID {
	case "kick", "douyin", "kuaishou", "huya":
		return "partner"
	case "twitcasting", "chzzk", "cime", "vklive":
		return "app"
	case "soop", "picarto", "rumble":
		return "token"
	default:
		return ""
	}
}

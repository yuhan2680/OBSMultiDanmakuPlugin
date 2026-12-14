// Package gifticon identifies small, public gift pictures. Adapters keep
// only a validated relative filename. Never fetch a URL from a chat packet.
package gifticon

import (
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

const (
	acfun = "https://static.yximgs.com/bs2/giftCenter/"
	douyu = "https://gfs-op.douyucdn.cn/dygift"
)

var (
	acFile = regexp.MustCompile(`^giftCenter-[0-9]{14}[a-zA-Z0-9]{8}\.(?:png|gif)$`)
	dyFile = regexp.MustCompile(`^/[0-9]{4}/(?:0[1-9]|1[0-2])/(?:0[1-9]|[12][0-9]|3[01])/[a-f0-9]{32}\.(?:png|gif)$`)
	// Older entries in the public prop catalog use YYMM/hash instead
	// of the current YYYY/MM/DD layout.
	dyLegacy = regexp.MustCompile(`^/1[678](?:0[1-9]|1[0-2])/[a-f0-9]{32}\.(?:png|gif)$`)
)

func AcFun(small string) string {
	if file, ok := strings.CutPrefix(small, acfun); ok && acFile.MatchString(file) {
		return file
	}
	return ""
}

func Douyu(prefix, chatPic string) string {
	if prefix == douyu && dyFile.MatchString(chatPic) {
		return chatPic
	}
	return ""
}

func DouyuProp(chatPic string) string {
	file, ok := strings.CutPrefix(chatPic, douyu)
	if ok && URL("douyu", file) != "" {
		return file
	}
	return ""
}

func URL(platform, file string) string {
	switch {
	case platform == "acfun" && acFile.MatchString(file):
		return acfun + file
	case platform == "douyu" && (dyFile.MatchString(file) || dyLegacy.MatchString(file)):
		return douyu + file
	}
	return ""
}

// Match the entire caption, including the verb, never a word in chat.
func ValidCaption(label string) bool {
	name, ok := strings.CutPrefix(label, "送出 ")
	return ok && name != "" && len(label) <= 96 && utf8.ValidString(name) &&
		strings.TrimSpace(name) == name && !strings.Contains(name, "://") &&
		strings.IndexFunc(name, func(r rune) bool { return unicode.IsControl(r) || unicode.IsSpace(r) && r != ' ' }) < 0
}

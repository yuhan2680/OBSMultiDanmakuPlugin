// Package czicon restricts CHZZK artwork to static icons and the current
// channel's own subscription directory. No event URL is retained or fetched.
package czicon

import (
	"regexp"
	"strings"
)

const (
	standard     = "https://ssl.pstatic.net/static/nng/glive/icon/"
	subscription = "https://nng-phinf.pstatic.net/glive/subscription/emoji/"
)

var (
	channel    = regexp.MustCompile(`^[a-f0-9]{32}$`)
	globalFile = regexp.MustCompile(`^(?:[a-z]{1,6}_[0-9]{1,3}|cheese[0-9]{1,2})\.(?:png|gif|webp)$`)
	memberFile = regexp.MustCompile(`^[1-9][0-9]?/([a-zA-Z0-9_]{1,64})\.(?:png|gif|webp)$`)
	token      = regexp.MustCompile(`^\{:[a-zA-Z0-9_가-힣]{1,64}:\}$`)
)

// File accepts only the two observed presentations of a member icon.
// Its opaque local key omits the origin, channel ID and display options.
func File(room, code, raw string) string {
	if len(raw) > 320 {
		return ""
	}
	filename, ok := strings.CutPrefix(raw, standard)
	if !ok {
		filename, ok = strings.CutPrefix(raw, subscription+room+"/")
		if !ok {
			return ""
		}
		raw = strings.TrimSuffix(raw, "?type=f60_60")
		filename = strings.TrimSuffix(filename, "?type=f60_60")
	}
	if url := URL(room, code, filename); url == "" || url != raw {
		return ""
	}
	return filename
}

// URL rechecks the room, displayed token and path at the download boundary.
func URL(room, code, file string) string {
	if !channel.MatchString(room) || len(code) > 84 || !token.MatchString(code) {
		return ""
	}
	if globalFile.MatchString(file) {
		return standard + file
	}
	if m := memberFile.FindStringSubmatch(file); m != nil && code == "{:"+m[1]+":}" {
		return subscription + room + "/" + file
	}
	return ""
}

// Package yticon validates YouTube custom emoji thumbnails embedded in
// authorized public chat. It never makes a network request.
package yticon

import (
	"regexp"
	"strings"
)

const origin = "https://yt3.ggpht.com/"

var (
	video = regexp.MustCompile(`^[A-Za-z0-9_-]{11}$`)
	label = regexp.MustCompile(`^:[\p{L}\p{M}\p{N}_+-]{1,64}:$`)
	// A single opaque image token followed by a small square thumbnail.
	// Exclude channel avatars, redirects, query strings and path segments.
	file = regexp.MustCompile(`^[A-Za-z0-9_-]{32,192}=(?:s(?:16|24|32|36|48|64|72|96)|w16-h16|w24-h24|w32-h32|w36-h36|w48-h48|w64-h64|w72-h72|w96-h96)-c(?:-k-nd)?$`)
)

func ValidVideo(id string) bool { return video.MatchString(id) }

// File is called only for an explicitly marked custom emoji run. Keep the
// original shortcut for display even when its image format is unsupported.
func File(code, address string) string {
	name, ok := strings.CutPrefix(address, origin)
	if !ok || !Valid(code, name) {
		return ""
	}
	return name
}

func Valid(code, name string) bool {
	return len(code) <= 96 && len(name) <= 216 && label.MatchString(code) && file.MatchString(name)
}

func URL(code, name string) string {
	if !Valid(code, name) {
		return ""
	}
	return origin + name
}

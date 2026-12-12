// Package sricon maps a SHOWROOM gift catalogue entry to a fixed public
// artwork directory. Gift messages cannot choose an arbitrary URL.
package sricon

import (
	"regexp"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

const Origin = "https://static.showroom-live.com/image/gift/"

var filePattern = regexp.MustCompile(`^([1-9][0-9]{0,11})_[sm]\.png$`)
var version = regexp.MustCompile(`^v=[0-9]{1,6}$`)

func Valid(file string) bool { return filePattern.MatchString(file) }

func File(giftID int64, image string) string {
	if len(image) > 128 || giftID <= 0 {
		return ""
	}
	file, ok := strings.CutPrefix(image, Origin)
	if !ok {
		return ""
	}
	file, q, has := strings.Cut(file, "?")
	if has && !version.MatchString(q) {
		return ""
	}
	parts := filePattern.FindStringSubmatch(file)
	if parts == nil || parts[1] != strconv.FormatInt(giftID, 10) {
		return ""
	}
	return file
}

// Names can contain spaces. They are matched against the entire gift
// label and never scanned as inline shortcodes.
func ValidLabel(name string) bool {
	return name != "" && len(name) <= 96 && utf8.ValidString(name) && strings.TrimSpace(name) == name && strings.IndexFunc(name, func(r rune) bool {
		return unicode.IsControl(r) || unicode.IsSpace(r) && r != ' '
	}) < 0
}

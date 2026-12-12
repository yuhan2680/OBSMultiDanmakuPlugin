// Package acicon identifies AcFun rich-text images. It accepts only static
// files in the public emotion directory. Neither the worker nor the cache
// delegates an HTTP destination to the message.
package acicon

import (
	"regexp"
	"strings"
)

const Origin = "https://ty2.a.kwimgs.com/bs2/emotion/"

var filePattern = regexp.MustCompile(`^[0-9]{13}third_party_[sb][0-9]{1,12}\.(png|gif)$`)

func Valid(name string) bool { return filePattern.MatchString(name) }

func FromURLs(urls []string) string {
	for _, raw := range urls[:min(16, len(urls))] {
		for _, origin := range []string{Origin, "https://hw2.a.kwimgs.com/bs2/emotion/", "https://ali2.a.yximgs.com/bs2/emotion/", "https://tx2.a.yximgs.com/bs2/emotion/"} {
			if name, ok := strings.CutPrefix(raw, origin); ok && Valid(name) {
				return name
			}
		}
	}
	return ""
}

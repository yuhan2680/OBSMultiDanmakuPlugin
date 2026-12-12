package oauth

import (
	"strings"
	"testing"
)

func TestParseCallbackResult(t *testing.T) {
	for _, raw := range []string{
		"", "code=ok", "state=first", "state=&code=ok", "state=a&code=", "state=a&error=",
		"state=a&state=b&code=ok", "state=a&code=one&code=two", "state=a&error=no&error=other",
		"state=a&error=no&code=one", "state=a&code=one&code=%zz", "state=a&code=one&err%zzor=x",
		"state=" + strings.Repeat("a", 1025) + "&code=one", "state=a&code=" + strings.Repeat("x", 4097),
		"state=a&error=" + strings.Repeat("x", 4097),
	} {
		if cb, valid := ParseCallback(raw); valid || cb.State != "" || cb.Code != "" {
			t.Error("ambiguous result accepted", len(raw))
		}
	}
	consent, valid := ParseCallback("state=a&code=hello%2Bworld%2F12&scope=read&authuser=0")
	if !valid || consent.State != "a" || consent.Code != "hello+world/12" {
		t.Error("code not decoded once")
	}
	denial, valid := ParseCallback("state=a&error=access_denied&error_description=private")
	if !valid || denial.State != "a" || denial.Code != "" {
		t.Error("denial not delivered")
	}
}

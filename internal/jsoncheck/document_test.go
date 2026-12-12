package jsoncheck

import (
	"strings"
	"testing"
)

func TestDocumentShape(t *testing.T) {
	for _, s := range []string{`{"enabled":true,"children":[{"enabled":false}]}`, `[{"id":10000000000000001},{"id":2}]`} {
		if !Valid([]byte(s)) {
			t.Fatal("valid document rejected")
		}
	}
	for _, s := range []string{`{"private":true,"Private":false}`, `[{"id":1,"\u0069d":2}]`, `null {}`, `[`, "\xff", strings.Repeat("[", 25) + "0" + strings.Repeat("]", 25)} {
		if Valid([]byte(s)) {
			t.Fatal("ambiguous or malformed document")
		}
	}
}

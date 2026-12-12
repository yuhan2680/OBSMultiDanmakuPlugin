// Package jsoncheck rejects ambiguous, oversized or deeply nested viewer data.
package jsoncheck

import (
	"bytes"
	"encoding/json"
	"io"
	"strings"
	"unicode/utf8"
)

// Valid reports whether raw contains one unambiguous JSON value.
// encoding/json accepts repeated keys and merges nested objects by
// default. A later field must not override a room or privacy decision.
func Valid(raw []byte) bool {
	if !utf8.Valid(raw) {
		return false
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	d.UseNumber()
	if !viewerValue(d, 0) {
		return false
	}
	_, err := d.Token()
	return err == io.EOF
}

func viewerValue(d *json.Decoder, depth int) bool {
	token, err := d.Token()
	if err != nil || depth > 24 {
		return false
	}
	delim, ok := token.(json.Delim)
	if !ok {
		return true
	}
	if delim != '{' && delim != '[' {
		return false
	}
	seen := map[string]bool{}
	for d.More() {
		if delim == '{' {
			key, err := d.Token()
			name, ok := key.(string)
			if err != nil || !ok || len(name) > 512 || len(seen) >= 512 {
				return false
			}
			name = strings.ToUpper(strings.ToLower(name))
			if seen[name] {
				return false
			}
			seen[name] = true
		}
		if !viewerValue(d, depth+1) {
			return false
		}
	}
	_, err = d.Token()
	return err == nil
}

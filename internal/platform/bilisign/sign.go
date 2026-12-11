// Package bilisign implements the shared request signature used by the
// interactive games API (v1) and Bilibili Open Platform (v2).
package bilisign

import (
	"crypto/hmac"
	"crypto/md5"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"strconv"
	"strings"
	"time"
)

func Sign(req *http.Request, body []byte, id, secret, version string, now time.Time, nonce string) {
	hash := md5.Sum(body) // Required content checksum. Authentication uses HMAC-SHA256.
	fields := [][2]string{
		{"x-bili-accesskeyid", id},
		{"x-bili-content-md5", hex.EncodeToString(hash[:])},
		{"x-bili-signature-method", "HMAC-SHA256"},
		{"x-bili-signature-nonce", nonce},
		{"x-bili-signature-version", version},
		{"x-bili-timestamp", strconv.FormatInt(now.Unix(), 10)},
	}
	lines := make([]string, 0, len(fields))
	for _, f := range fields {
		req.Header.Set(f[0], f[1])
		lines = append(lines, f[0]+":"+f[1])
	}
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(strings.Join(lines, "\n")))
	req.Header.Set("Authorization", hex.EncodeToString(mac.Sum(nil)))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
}

// Verify requires a unique, complete v2 signature, including the digest of
// the exact received body. The caller must also bind the grant to its session.
func Verify(h http.Header, body []byte, id, secret string, now time.Time) bool {
	ts, err := strconv.ParseInt(h.Get("X-Bili-Timestamp"), 10, 64)
	nonce := h.Get("X-Bili-Signature-Nonce")
	if err != nil || ts < now.Unix()-600 || ts > now.Unix()+600 || len(nonce) == 0 || len(nonce) > 256 || id == "" || secret == "" {
		return false
	}
	want := &http.Request{Header: make(http.Header)}
	Sign(want, body, id, secret, "2.0", time.Unix(ts, 0), nonce)
	for name, value := range want.Header {
		if name == "Content-Type" || name == "Accept" {
			continue
		}
		if len(h.Values(name)) != 1 || !hmac.Equal([]byte(value[0]), []byte(h.Get(name))) {
			return false
		}
	}
	for name := range h {
		if strings.HasPrefix(strings.ToLower(name), "x-bili-") && want.Header.Get(name) == "" {
			return false
		}
	}
	return true
}

package app

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"strconv"
	"strings"
	"sync"

	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/chat"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/platform/extra"
)

// Owncast v0.3.0 signs the exact request body and the timestamp. Consume
// at most one delivery even if concurrent workers send the same event.
// https://owncast.online/docs/api/webhooks/
type owncastDelivery struct {
	mu        sync.Mutex
	replay    map[[sha256.Size]byte]int64
	nextSweep int64
}

func (d *owncastDelivery) deliver(key localBatch, headers []string, body []byte, queue chan<- []chat.Event, now int64) int {
	if len(headers) != 1 || key.Session == "" || !strings.HasPrefix(headers[0], "t=") {
		return http.StatusForbidden
	}
	ts, sig, found := strings.Cut(headers[0][2:], ".s=")
	if !found || len(sig) != sha256.Size*2 || len(ts) != 10 || ts[0] == '0' {
		return http.StatusForbidden
	}
	signedAt, err := strconv.ParseInt(ts, 10, 64)
	if err != nil || signedAt < now-300 || signedAt > now+300 {
		return http.StatusForbidden
	}
	digest, err := hex.DecodeString(sig)
	if err != nil {
		return http.StatusForbidden
	}
	mac := hmac.New(sha256.New, []byte(key.Session))
	mac.Write([]byte(ts + "."))
	mac.Write(body)
	if !hmac.Equal(digest, mac.Sum(nil)) {
		return http.StatusForbidden
	}
	events, ok := extra.OwncastWebhook(body, key.Room)
	if !ok {
		return http.StatusBadRequest
	}
	if len(events) == 0 {
		return http.StatusNoContent
	}
	fingerprint := sha256.Sum256(body)
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.replay == nil {
		d.replay = make(map[[sha256.Size]byte]int64)
	}
	if now >= d.nextSweep {
		for id, expires := range d.replay {
			if expires < now {
				delete(d.replay, id)
			}
		}
		d.nextSweep = now + 10
	}
	if expires, ok := d.replay[fingerprint]; ok && expires >= now {
		d.replay[fingerprint] = max(expires, signedAt+300)
		return http.StatusNoContent
	}
	if len(d.replay) >= 32768 {
		return http.StatusTooManyRequests
	}
	select {
	case queue <- events:
		d.replay[fingerprint] = signedAt + 300
		return http.StatusNoContent
	default:
		return http.StatusTooManyRequests
	}
}

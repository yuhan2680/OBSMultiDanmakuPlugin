package extra

import (
	"context"
	"errors"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/chat"
	"os"
	"testing"
	"time"
)

// Count only public events. No user names, tokens, room details, or payloads.
func TestCiMeLiveRead(t *testing.T) {
	room := os.Getenv("MULTISTREAM_TEST_CIME_HANDLE")
	if room == "" {
		t.Skip("set MULTISTREAM_TEST_CIME_HANDLE for an active public channel")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 80*time.Second)
	defer cancel()
	start := time.Now()
	var joined time.Time
	counts := map[string]int{}
	err := CiMeWeb(ctx, chat.Config{Room: room}, func(e chat.Event) {
		counts[e.Kind]++
		if e.AuthorName != "" {
			counts["names"]++
		}
		if e.PublishedAt.IsZero() {
			counts["missingTime"]++
		}
		if e.Badges != "" {
			counts["badges"]++
		}
	}, func(state, _ string) {
		if state == "CONNECTED" {
			joined = time.Now()
		}
	})
	if joined.IsZero() {
		t.Fatalf("public join failed: %v", err)
	}
	t.Logf("joined %.2fs, connected %.2fs, totals %v", joined.Sub(start).Seconds(), time.Since(joined).Seconds(), counts)
	if !errors.Is(err, context.DeadlineExceeded) && !errors.Is(err, chat.ErrEnded) {
		t.Fatal(err)
	}
}

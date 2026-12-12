package niconico

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/chat"
)

// Opt in only with a public, live program. Do not persist watch URLs,
// identifiers or message contents in test logs.
func TestNicoPublicProgram(t *testing.T) {
	room := os.Getenv("MULTISTREAM_TEST_NICONICO_PROGRAM")
	if room == "" {
		t.Skip("set MULTISTREAM_TEST_NICONICO_PROGRAM for a public live program")
	}
	ctx, stop := context.WithTimeout(t.Context(), 86*time.Second)
	defer stop()
	start := time.Now()
	var joined time.Time
	counts := map[string]int{}
	err := Run(ctx, chat.Config{Room: room}, func(e chat.Event) {
		if e.Clear != 0 {
			counts["clear"]++
			return
		}
		counts[e.Kind]++
		if e.Badges != "" {
			counts["badges"]++
		}
		if !e.PublishedAt.IsZero() {
			counts["stamped"]++
		}
	}, func(state, _ string) {
		if state == "CONNECTED" {
			joined = time.Now()
		}
	})
	if joined.IsZero() {
		t.Fatalf("join failed: %v", err)
	}
	t.Logf("join %.2fs connected %.2fs totals %v", joined.Sub(start).Seconds(), time.Since(joined).Seconds(), counts)
	if ctx.Err() == nil && !errors.Is(err, chat.ErrEnded) {
		t.Fatal(err)
	}
}

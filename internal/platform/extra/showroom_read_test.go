package extra

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/chat"
)

// Test both guest methods without logging the room, names, chat or gift data.
func TestShowroomLiveRead(t *testing.T) {
	room := os.Getenv("MULTISTREAM_TEST_SHOWROOM_ROOM")
	if room == "" {
		t.Skip("set MULTISTREAM_TEST_SHOWROOM_ROOM for an active public room")
	}
	for _, tc := range []struct {
		name     string
		run      func(context.Context, chat.Config, Emit, Report) error
		duration time.Duration
	}{{"live", ShowroomLive, 78 * time.Second}, {"poll", Showroom, 17 * time.Second}} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, stop := context.WithTimeout(t.Context(), tc.duration)
			defer stop()
			start := time.Now()
			var joined time.Time
			counts := map[string]int{}
			err := tc.run(ctx, chat.Config{Room: room}, func(e chat.Event) {
				counts[e.Kind]++
				if e.Icons != nil {
					counts["withArt"]++
				}
				if e.Badges != "" {
					counts["badges"]++
				}
				if e.SourceUnits != "" {
					counts["units"]++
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
		})
	}
}

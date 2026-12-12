package extra

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/chat"
)

// Opt in with a public, live channel whose chat you may read. Never record
// the room, event IDs, author names, message text or the server response.
func TestAltstreamLiveRead(t *testing.T) {
	room := os.Getenv("MULTISTREAM_TEST_ALTSTREAM_CHANNEL")
	if room == "" {
		t.Skip("set MULTISTREAM_TEST_ALTSTREAM_CHANNEL")
	}
	for _, mode := range []string{"official", "poll"} {
		t.Run(mode, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), 75*time.Second)
			defer cancel()
			run := Altstream
			if mode == "poll" {
				run = AltstreamPoll
			}
			start := time.Now()
			ready := time.Duration(0)
			events := make(map[string]int)
			err := run(ctx, chat.Config{Mode: mode, Room: room}, func(e chat.Event) {
				if e.RoomID != room || ready == 0 {
					t.Error("unexpected delivery")
				}
				if e.Clear != 0 {
					events["moderation"]++
				} else {
					events[e.Kind]++
				}
			}, func(state, detail string) {
				if state == "CONNECTED" {
					ready = time.Since(start)
				}
			})
			t.Logf("ready=%s elapsed=%s counts=%v", ready.Round(time.Millisecond), time.Since(start).Round(time.Millisecond), events)
			if ready == 0 || !errors.Is(ctx.Err(), context.DeadlineExceeded) || !errors.Is(err, context.DeadlineExceeded) {
				t.Fatal("public connection ended early or never opened", err)
			}
		})
	}
}

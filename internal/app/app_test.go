package app

import (
	"context"
	"fmt"
	"net"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/chat"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/config"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/media"
)

func TestRoomPageRetryHidesTransportDetails(t *testing.T) {
	err := fmt.Errorf("private request URL: %w", chat.ErrRoomPage)
	if got, _ := chatRetry(err, time.Second); got != chat.ErrRoomPage.Error() {
		t.Errorf("unexpected retry detail %q", got)
	}
}

func TestChatRetryDoesNotCapProviderInstruction(t *testing.T) {
	wait := chat.ResponseWait(429, "90")
	msg, delay := chatRetry(fmt.Errorf("private URL: %w", wait), 30*time.Second)
	if delay < 85*time.Second || delay > 90*time.Second || strings.Contains(msg, "private") || !strings.Contains(msg, "限流") {
		t.Fatal(delay, msg)
	}
	for _, err := range []error{chat.ErrWaiting, chat.ErrDataTransfer, chat.ResponseWait(503, "0")} {
		if _, delay := chatRetry(err, 30*time.Second); delay != 30*time.Second {
			t.Fatal(err, delay)
		}
	}
}

func TestChatProviderWaitAndCancellation(t *testing.T) {
	for _, tc := range []struct {
		id       string
		cancelAt time.Duration
		requests int
		elapsed  time.Duration
	}{
		{"douyu", 0, 2, 120 * time.Second},
		{"showroom", 3 * time.Second, 1, 3 * time.Second},
		{"huya", 0, 1, 0}, // one broadcast approval, no unattended reconnect
	} {
		t.Run(tc.id, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				a := &App{Events: chat.NewBuffer()}
				ctx, cancel := context.WithCancel(t.Context())
				defer cancel()
				var requests int
				adapter := source{run: func(context.Context, chat.Config, func(chat.Event), func(string, string)) error {
					requests++
					if requests > 1 {
						return chat.ErrEnded
					}
					return fmt.Errorf("private provider URL: %w", chat.ResponseWait(429, "120"))
				}}
				start := time.Now()
				a.runChat(ctx, config.Target{ID: tc.id, Mode: "web"}, chat.Config{}, adapter, func(state, detail string) {
					if strings.Contains(detail, "private") {
						t.Fatal("provider URL was displayed")
					}
					if state == "RETRY_WAIT" && tc.cancelAt > 0 {
						time.AfterFunc(tc.cancelAt, cancel)
					}
				})
				if elapsed := time.Since(start); requests != tc.requests || elapsed != tc.elapsed {
					t.Fatal(requests, elapsed)
				}
			})
		})
	}
}

func TestMissingDestinationPreservesOtherTargets(t *testing.T) {
	dir := t.TempDir()
	s, err := config.Open(dir, false)
	if err != nil {
		t.Fatal(err)
	}
	probe, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	cfg := s.Settings()
	cfg.Port = probe.Addr().(*net.TCPAddr).Port
	probe.Close()
	cfg.Targets[0].Enabled = true
	cfg.Targets[2].Enabled = true
	if err = s.Update(&cfg, map[string]string{
		"obs/key": config.Random(), "twitch/ingestURL": "rtmps://example.live-video.net/app", "twitch/streamKey": "fixture-key",
	}, true); err != nil {
		t.Fatal(err)
	}
	a := New(s, nil)
	defer a.Close()
	if err = a.Session(true); err != nil {
		t.Fatal(err)
	}
	outputs := a.Status()["outputs"].(map[string]media.TargetStatus)
	if outputs["youtube"].State != "ACTION_REQUIRED" || outputs["twitch"].State != "WAITING_FOR_INPUT" {
		t.Fatal("isolated startup failed")
	}
	if err = a.Target("youtube", false); err != nil {
		t.Fatal(err)
	}
	if a.Status()["outputs"].(map[string]media.TargetStatus)["youtube"].State != "DISABLED" {
		t.Fatal("stale target error")
	}
}

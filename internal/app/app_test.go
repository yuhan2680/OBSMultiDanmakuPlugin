package app

import (
	"fmt"
	"net"
	"testing"

	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/chat"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/config"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/media"
)

func TestRoomPageRetryHidesTransportDetails(t *testing.T) {
	err := fmt.Errorf("private request URL: %w", chat.ErrRoomPage)
	if got := safeDetail(err, "fallback"); got != chat.ErrRoomPage.Error() {
		t.Errorf("unexpected retry detail %q", got)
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

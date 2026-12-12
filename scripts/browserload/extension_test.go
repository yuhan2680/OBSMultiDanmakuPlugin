package browserload_test

import (
	"context"
	"net"
	"net/http/httptest"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/app"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/config"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/localui"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/rooms"
)

// Use the production localhost server and an actual unpacked MV3 profile.
// The synthetic provider page is fulfilled inside an isolated browser.
// No control-plane test handlers, account credentials or upstream network.
func TestInstalledBrowserExtension(t *testing.T) {
	if os.Getenv("CHAT_TEST_CFT") == "" {
		t.Skip("set CHAT_TEST_CFT to Chrome for Testing")
	}
	for _, id := range []string{"showlive", "acfun", "picarto", "altstream", "rumble", "owncast", "vklive"} {
		t.Run(id, func(t *testing.T) { exerciseInstalled(t, id) })
	}
}

func exerciseInstalled(t *testing.T, platform string) {
	store, err := config.Open(t.TempDir(), false)
	if err != nil {
		t.Fatal(err)
	}
	s := store.Settings()
	room := "264381"
	if platform == "owncast" {
		room = "stream.example.org"
	}
	s.Extra = map[string]string{"showlive": "264381"}
	if platform == "owncast" || platform == "picarto" || platform == "altstream" || platform == "rumble" || platform == "vklive" {
		s.Extra = map[string]string{platform: room}
		s.ExtraModes = map[string]string{platform: "browser"}
	}
	if err := store.Update(&s, nil, true); err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewUnstartedServer(nil)
	controller := app.NewAtPort(store, func(string) error { t.Error("external launch"); return nil }, srv.Listener.Addr().(*net.TCPAddr).Port)
	defer controller.Close()
	ui := localui.New(controller, srv.Listener.Addr().String(), func() {})
	srv.Config.Handler = ui
	srv.Start()
	defer srv.Close()
	ctx, cancel := context.WithTimeout(t.Context(), 110*time.Second)
	defer cancel()
	var ids []string
	for _, site := range rooms.Sites {
		ids = append(ids, site.ID)
	}
	cmd := exec.CommandContext(ctx, "node", "extension.mjs", platform, strings.Join(ids, ","))
	cmd.Stdin = strings.NewReader(ui.BrowserURL())
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("extension test: %v, events in history %d\n%s", err, len(controller.Events.Snapshot(platform)), out)
	}
	t.Log(strings.TrimSpace(string(out)))
	got := controller.Events.Snapshot(platform)
	if len(got) != 2 || got[1].Kind != "deletion" || got[1].RelatedID == "" || got[0].RoomID != room || got[0].Protocol != "browser" || got[0].Kind != "gift" || got[0].Amount == nil || got[0].Amount.Decimal != "12.50" || got[0].Amount.Currency != "TWD" || got[0].Text != "fixture-gift" {
		t.Fatal("unexpected final history after deletion and stop")
	}
}

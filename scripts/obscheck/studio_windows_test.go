//go:build windows && obscheck

package obscheck

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"image/png"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/app"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/config"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/localui"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/obs"
	"golang.org/x/sys/windows"
)

type dockResponse struct {
	http.ResponseWriter
	statuses chan<- dockStatus
}
type dockStatus struct {
	Armed  bool
	Studio app.StudioStatus
	Input  struct {
		State, Codec string
		Bitrate      uint64
	}
}

func (w dockResponse) Unwrap() http.ResponseWriter { return w.ResponseWriter }
func (w dockResponse) Write(data []byte) (int, error) {
	n, err := w.ResponseWriter.Write(data)
	const prefix = "event: status\ndata: "
	if err == nil && strings.HasPrefix(w.Header().Get("Content-Type"), "text/event-stream") && bytes.HasPrefix(data, []byte(prefix)) {
		var state dockStatus
		if json.Unmarshal(data[len(prefix):], &state) == nil {
			select {
			case w.statuses <- state:
			default:
			}
		}
	}
	return n, err
}

func freePort(t *testing.T) int {
	t.Helper()
	l, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	p := l.Addr().(*net.TCPAddr).Port
	l.Close()
	return p
}
func seed(t *testing.T, root, ticket, fixture, password string, wsPort int) {
	t.Helper()
	cfg := filepath.Join(root, "config", "obs-studio")
	files := map[string]any{}
	files["global.ini"] = "[General]\nFirstRun=true\nLastVersion=553648896\nCheckForUpdates=false\n"
	docks, _ := json.Marshal([]map[string]string{{"title": "Local fixture console", "url": ticket, "uuid": "46717d65e1af46adb45734a20ec6203e"}})
	files["user.ini"] = "[General]\nFirstRun=true\nConfirmOnExit=false\n[Basic]\nProfile=Synthetic\nProfileDir=Synthetic\nSceneCollection=Synthetic\nSceneCollectionFile=Synthetic\n[BasicWindow]\nExtraBrowserDocks=" + string(docks) + "\n"
	files["plugin_config/obs-websocket/config.json"] = map[string]any{"first_load": false, "server_enabled": true, "server_port": wsPort, "alerts_enabled": false, "auth_required": true, "server_password": password}
	files["basic/profiles/Synthetic/basic.ini"] = "[General]\nName=Synthetic\n[Output]\nMode=Simple\n[SimpleOutput]\nStreamEncoder=x264\nStreamAudioEncoder=aac\nVBitrate=500\nABitrate=96\n[Video]\nBaseCX=320\nBaseCY=180\nOutputCX=320\nOutputCY=180\nFPSType=0\nFPSCommon=30\n[Audio]\nSampleRate=44100\nChannelSetup=Stereo\n"
	files["basic/profiles/Synthetic/service.json"] = map[string]any{"type": "rtmp_custom", "settings": map[string]any{"server": "rtmp://127.0.0.1:1/live", "key": "unconfigured"}}
	const mediaID = "7a954d85-5da7-477f-9c99-f4db3dc5fbbd"
	clip := map[string]any{"name": "Fixture", "id": "ffmpeg_source", "versioned_id": "ffmpeg_source", "uuid": mediaID, "enabled": true, "mixers": 255, "volume": 0.2, "settings": map[string]any{"is_local_file": true, "local_file": fixture, "looping": true, "restart_on_activate": true}}
	scene := map[string]any{"name": "Synthetic", "id": "scene", "versioned_id": "scene", "uuid": "f5c14f34-7a76-4d9a-ad91-8e9cc1e563a4", "settings": map[string]any{"id_counter": 1, "items": []any{map[string]any{"name": "Fixture", "source_uuid": mediaID, "id": 1, "visible": true, "align": 5, "scale": map[string]int{"x": 1, "y": 1}}}}}
	files["basic/scenes/Synthetic.json"] = map[string]any{"name": "Synthetic", "current_scene": "Synthetic", "current_program_scene": "Synthetic", "sources": []any{clip, scene}, "scene_order": []any{map[string]string{"name": "Synthetic"}}}
	for rel, v := range files {
		dst := filepath.Join(cfg, rel)
		if err := os.MkdirAll(filepath.Dir(dst), 0700); err != nil {
			t.Fatal(err)
		}
		var b []byte
		if text, ok := v.(string); ok {
			b = []byte(text)
		} else {
			var err error
			b, err = json.Marshal(v)
			if err != nil {
				t.Fatal(err)
			}
		}
		if err := os.WriteFile(dst, b, 0600); err != nil {
			t.Fatal(err)
		}
	}
}

func TestInstalledStudio(t *testing.T) {
	exe := os.Getenv("MULTISTREAM_TEST_OBS")
	if exe == "" {
		t.Skip("set MULTISTREAM_TEST_OBS to the obs64.exe of an OBS 33 x64 installation")
	}
	dir := t.TempDir()
	root := filepath.Join(dir, "portable")
	source := filepath.Clean(filepath.Join(filepath.Dir(exe), "..", ".."))
	if !strings.EqualFold(filepath.Base(exe), "obs64.exe") {
		t.Fatal("expected installed obs64.exe path")
	}
	copyRuntime(t, source, root)
	fixture, err := filepath.Abs("../../internal/media/testdata/avc-aac.flv")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = os.Stat(fixture); err != nil {
		t.Fatal(err)
	}
	settings, err := config.OpenLiveCheck(dir, 1935)
	if err != nil {
		t.Fatal(err)
	}
	l, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	var peers *platformPeers
	if os.Getenv("MULTISTREAM_OBS_CHAT_FIXTURE") == "1" {
		if os.Getenv("MULTISTREAM_OBS_FANOUT") == "" {
			t.Fatal("the combined offline test requires the A/V fixture")
		}
		peers = newPlatformPeers(t, true)
	}
	controller := app.NewAtPort(settings, peers.launch, l.Addr().(*net.TCPAddr).Port)
	closeController := sync.OnceFunc(controller.Close)
	defer closeController()
	outputs := prepareFanout(t, controller, settings, peers != nil)
	timeout := 75 * time.Second
	if outputs != nil {
		timeout += outputs.duration + 75*time.Second
		fixture = syncFixture(t, dir, outputs.ffmpeg)
	}
	ctx, cancel := context.WithTimeout(t.Context(), timeout)
	defer cancel()
	ui := localui.New(controller, l.Addr().String(), func() {})
	statuses := make(chan dockStatus, 16)
	server := http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/events" {
			w = dockResponse{w, statuses}
		}
		ui.ServeHTTP(w, r)
	})}
	go server.Serve(l)
	defer server.Close()
	wsPort := freePort(t)
	rtmpPort := freePort(t)
	password := rand.Text()
	seed(t, root, ui.BrowserURL(), fixture, password, wsPort)
	if peers != nil {
		peers.connect(t, controller, settings, l.Addr().String())
	}
	cfg := settings.Settings()
	if peers != nil {
		for i := range cfg.Targets {
			cfg.Targets[i].Enabled = true
		}
	}
	cfg.Port = rtmpPort
	if err = settings.Update(&cfg, nil, true); err != nil {
		t.Fatal(err)
	}
	if _, err = controller.Rotate(true); err != nil {
		t.Fatal(err)
	}
	child := launch(t, filepath.Join(root, "bin", "64bit"), "MultistreamFixture"+rand.Text())
	var client *obs.Client
	for client == nil {
		if rc, _ := windows.WaitForSingleObject(child, 0); rc == windows.WAIT_OBJECT_0 {
			t.Fatal("isolated OBS exited before identification")
		}
		client, err = obs.Dial(ctx, wsPort, password)
		if client != nil {
			break
		}
		select {
		case <-ctx.Done():
			t.Fatal("OBS v5 did not become available")
		case <-time.After(200 * time.Millisecond):
		}
	}
	defer client.Close()
	var info struct {
		Version string `json:"obsVersion"`
	}
	for {
		err = client.FixtureRequest(ctx, "GetVersion", nil, &info)
		if err == nil {
			break
		}
		if err != obs.ErrNotReady {
			t.Fatal(err)
		}
		select {
		case <-ctx.Done():
			t.Fatal("OBS frontend did not initialize")
		case <-time.After(200 * time.Millisecond):
		}
	}
	var profile struct {
		Current string `json:"currentProfileName"`
	}
	if err = client.FixtureRequest(ctx, "GetProfileList", nil, &profile); err != nil || profile.Current != "Synthetic" {
		t.Fatal("wrong isolated profile")
	}
	var program struct {
		Name string `json:"currentProgramSceneName"`
	}
	if err = client.FixtureRequest(ctx, "GetCurrentProgramScene", nil, &program); err != nil || program.Name != "Synthetic" {
		t.Fatal("wrong test scene")
	}
	var inputs struct {
		Inputs []struct {
			Kind string `json:"inputKind"`
			Name string `json:"inputName"`
		} `json:"inputs"`
	}
	if err = client.FixtureRequest(ctx, "GetInputList", nil, &inputs); err != nil || len(inputs.Inputs) != 1 || inputs.Inputs[0].Kind != "ffmpeg_source" || inputs.Inputs[0].Name != "Fixture" {
		t.Fatal("fixture must contain only synthetic media")
	}
	pair := func(link bool) {
		t.Helper()
		if err := controller.Pair(ctx, app.PairRequest{Port: wsPort, Password: password, Link: link}); err != nil {
			t.Fatal(err)
		}
	}
	pair(true)
	d, err := controller.InspectStudio(ctx)
	if err != nil || d.Streaming || d.Mode != "Simple" || d.VideoEncoder != "x264" || d.AudioEncoder != "aac" {
		t.Fatalf("unexpected OBS encoder diagnostics: %+v, %v", d, err)
	}
	if err = controller.ConfigureStudio(ctx); err != nil {
		t.Fatal(err)
	}
	awaitState := func(want obs.StreamState) {
		t.Helper()
		for {
			select {
			case got, ok := <-client.Events():
				if !ok {
					t.Fatal("connection lost")
				}
				if got == want {
					return
				}
			case <-ctx.Done():
				t.Fatalf("missing %s", want)
			}
		}
	}
	awaitDock := func(matches func(dockStatus) bool) dockStatus {
		t.Helper()
		deadline := time.After(12 * time.Second)
		for {
			select {
			case st := <-statuses:
				if matches(st) {
					return st
				}
			case <-deadline:
				t.Fatal("Dock did not report the expected authenticated status")
			}
		}
	}
	startStream := func() dockStatus {
		t.Helper()
		if err := client.FixtureRequest(ctx, "StartStream", nil, nil); err != nil {
			t.Fatal(err)
		}
		awaitState(obs.Started)
		return awaitDock(func(st dockStatus) bool {
			return st.Armed && st.Studio.Linked && st.Input.State == "RECEIVING" && st.Input.Codec == "H.264 / AAC-LC" && st.Input.Bitrate > 0
		})
	}
	stopStream := func() {
		t.Helper()
		if err := client.FixtureRequest(ctx, "StopStream", nil, nil); err != nil {
			t.Fatal(err)
		}
		awaitState(obs.Stopped)
		awaitDock(func(st dockStatus) bool { return st.Armed && st.Studio.Linked && st.Input.State == "WAITING_FOR_INPUT" })
	}
	first := startStream()
	var image struct {
		Data string `json:"imageData"`
	}
	if err = client.FixtureRequest(ctx, "GetSourceScreenshot", map[string]any{"sourceName": "Synthetic", "imageFormat": "png", "imageWidth": 160, "imageHeight": 90}, &image); err != nil {
		t.Fatal(err)
	}
	data, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(image.Data, "data:image/png;base64,"))
	if err != nil {
		t.Fatal("invalid preview encoding")
	}
	preview, err := png.Decode(bytes.NewReader(data))
	if err != nil || preview.Bounds().Dx() != 160 || preview.Bounds().Dy() != 90 {
		t.Fatal("missing synthetic preview")
	}
	r, g, b, _ := preview.At(12, 12).RGBA()
	if b < 60*257 || r > 45*257 || g > 45*257 {
		t.Fatal("OBS preview did not contain the navy fixture")
	}
	outputs.monitor(t, ctx, controller)
	stopStream()
	recordings := outputs.verify(t)
	second := startStream()
	outputs.checkManualRecovery(t, ctx, controller)
	stopStream()
	// The binding owns this idle listener. Rebinding transfers ownership,
	// unpairing releases it; an independently armed listener survives unpair.
	pair(true)
	controller.Unpair()
	awaitDock(func(st dockStatus) bool { return !st.Studio.Connected && !st.Armed })
	if err = controller.Session(true); err != nil {
		t.Fatal(err)
	}
	pair(true)
	controller.Unpair()
	awaitDock(func(st dockStatus) bool { return !st.Studio.Connected && st.Armed })
	pair(true)
	if err = controller.Session(false); err != nil {
		t.Fatal(err)
	}
	awaitDock(func(st dockStatus) bool { return st.Studio.Connected && !st.Studio.Linked && !st.Armed })
	pair(true)
	stopTime := time.Now()
	closed := make(chan struct{})
	go func() { server.Close(); closeController(); close(closed) }()
	select {
	case <-closed:
	case <-time.After(10 * time.Second):
		t.Fatal("app shutdown exceeded ten seconds")
	}
	shutdown := time.Since(stopTime)
	if outputs != nil && useCard() {
		checkThreeRecordings(t, recordings, controller.Check.Snapshot())
	}
	if peers != nil {
		peers.verifyClosed(t, controller.Check.Snapshot(), true)
		if outputs.duration >= 4*time.Hour && (peers.ytRenewals.Load() < 4 || peers.twRenewals.Load() < 4 || peers.streams.Load() < 720) {
			t.Fatal("long session did not sustain token refresh and gRPC continuation")
		}
	}
	t.Logf("OBS %s: two H.264/AAC-LC streams at %d and %d bps, 160x90 preview, authenticated Dock SSE, standby ownership, shutdown %s", info.Version, first.Input.Bitrate, second.Input.Bitrate, shutdown.Round(time.Millisecond))
}

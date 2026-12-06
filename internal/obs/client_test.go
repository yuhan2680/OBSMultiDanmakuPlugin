package obs

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/coder/websocket"
)

func TestLocalV5Lifecycle(t *testing.T) {
	var active atomic.Bool
	var writes atomic.Int32
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ws, err := websocket.Accept(w, r, &websocket.AcceptOptions{Subprotocols: []string{"obswebsocket.json"}})
		if err != nil {
			return
		}
		defer ws.CloseNow()
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		send(ctx, ws, 0, map[string]any{"rpcVersion": 1, "authentication": map[string]string{"challenge": "c-test", "salt": "s-test"}})
		f, err := receive(ctx, ws)
		if err != nil {
			return
		}
		var id struct {
			RPC    int    `json:"rpcVersion"`
			Auth   string `json:"authentication"`
			Events int    `json:"eventSubscriptions"`
		}
		if f.Op != 1 || json.Unmarshal(f.Data, &id) != nil || id.RPC != 1 || id.Events != 64 || id.Auth != "ZMZaHNLM0k9uh2Yiu9v1Y6Fe35D0rFG6hze4M57ZXXg=" {
			t.Error("identify payload")
			return
		}
		send(ctx, ws, 2, map[string]int{"negotiatedRpcVersion": 1})
		send(ctx, ws, 5, map[string]any{"eventType": "StreamStateChanged", "eventData": map[string]any{"outputState": Starting}})
		for {
			f, err := receive(ctx, ws)
			if err != nil {
				return
			}
			var req struct {
				Type string          `json:"requestType"`
				ID   string          `json:"requestId"`
				Data json.RawMessage `json:"requestData"`
			}
			if f.Op != 6 || json.Unmarshal(f.Data, &req) != nil {
				t.Error("bad request")
				return
			}
			var data any
			switch req.Type {
			case "GetStreamStatus":
				data = map[string]bool{"outputActive": active.Load()}
			case "GetProfileParameter":
				var p map[string]string
				json.Unmarshal(req.Data, &p)
				value := map[string]string{"Output/Mode": "Simple", "SimpleOutput/StreamEncoder": "nvenc_av1", "SimpleOutput/StreamAudioEncoder": "opus"}[p["parameterCategory"]+"/"+p["parameterName"]]
				data = map[string]string{"parameterValue": value}
			case "SetStreamServiceSettings":
				var p struct {
					Type     string `json:"streamServiceType"`
					Settings struct {
						Server, Key string
						UseAuth     bool `json:"use_auth"`
					} `json:"streamServiceSettings"`
				}
				if json.Unmarshal(req.Data, &p) != nil || p.Type != "rtmp_custom" || p.Settings.Key != "generated" || p.Settings.Server != "rtmp://127.0.0.1:1937/live" || p.Settings.UseAuth {
					t.Error("incorrect stream write")
				}
				writes.Add(1)
			default:
				t.Error("unexpected request")
				return
			}
			send(ctx, ws, 7, map[string]any{"requestId": req.ID, "requestType": req.Type, "requestStatus": map[string]any{"result": true, "code": 100}, "responseData": data})
		}
	}))
	defer s.Close()
	c, err := Dial(t.Context(), s.Listener.Addr().(*net.TCPAddr).Port, "p-test")
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	select {
	case v := <-c.Events():
		if v != Starting {
			t.Fatal(v)
		}
	case <-time.After(time.Second):
		t.Fatal("missing event")
	}
	d, err := c.Inspect(t.Context())
	if err != nil || d.VideoEncoder != "nvenc_av1" || d.AudioEncoder != "opus" || len(d.Warnings) != 3 || d.KeyframeSeconds != nil {
		t.Fatal(d, err)
	}
	if writes.Load() != 0 {
		t.Fatal("read-only operation changed OBS")
	}
	if err = c.Configure(t.Context(), 1937, "generated"); err != nil {
		t.Fatal(err)
	}
	active.Store(true)
	if err = c.Configure(t.Context(), 1937, "generated"); err == nil || writes.Load() != 1 {
		t.Fatal("active output was changed")
	}
	c.Close()
	if _, ok := <-c.Events(); ok {
		t.Fatal("events left open")
	}
}
func TestRedactedAuthenticationFailure(t *testing.T) {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ws, err := websocket.Accept(w, r, nil)
		if err != nil {
			return
		}
		defer ws.CloseNow()
		send(r.Context(), ws, 0, map[string]any{"rpcVersion": 1, "authentication": map[string]string{"salt": "abc", "challenge": "xyz"}})
		if _, err = receive(r.Context(), ws); err == nil {
			ws.Close(4009, "internal-sensitive-text")
		}
	}))
	defer s.Close()
	_, err := Dial(t.Context(), s.Listener.Addr().(*net.TCPAddr).Port, "dummy-password")
	if err == nil || !strings.Contains(err.Error(), "认证失败") || strings.Contains(err.Error(), "sensitive") || strings.Contains(err.Error(), "dummy-password") {
		t.Fatal(err)
	}
}
func TestPairing(t *testing.T) {
	for _, raw := range []string{"obsws://127.0.0.1:4455/a%2Fb%3F%E7%95%8C", "obsws://[::1]:4455/a%2Fb%3F%E7%95%8C"} {
		port, password, err := ParsePairing(raw)
		if err != nil || port != 4455 || password != "a/b?界" {
			t.Fatal(port, err)
		}
	}
	for _, s := range []string{"obsws://example.org:4455/test", "obsws://127.0.0.1:0", "https://localhost:4455/test", "obsws://user:pwd@localhost:4455", "obsws://localhost:4455/key?bad=1"} {
		if _, _, err := ParsePairing(s); err == nil {
			t.Fatal("invalid QR accepted")
		}
	}
}

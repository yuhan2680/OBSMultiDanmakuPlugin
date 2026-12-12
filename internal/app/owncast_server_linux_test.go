//go:build owncastfixture

package app

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/chat"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/emotes"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/platform/extra"
)

// The isolated test namespace has only a loopback interface. Nothing in
// this test can choose a remote address, even through redirects or a proxy.
const owncastTestServer = "127.0.0.1:19867"

type owncastLoop struct{ tr *http.Transport }

func (l owncastLoop) RoundTrip(req *http.Request) (*http.Response, error) {
	if req.URL.Host != "stream.example.org" || req.URL.Scheme != "https" || req.Header.Get("Authorization") != "" || req.Header.Get("Cookie") != "" {
		return nil, errors.New("unexpected viewer request")
	}
	clone := req.Clone(req.Context())
	clone.Host = owncastTestServer
	clone.URL.Scheme, clone.URL.Host = "http", owncastTestServer
	return l.tr.RoundTrip(clone)
}

func TestOwncastServer(t *testing.T) {
	interfaces, err := net.Interfaces()
	password := os.Getenv("MULTISTREAM_OWNCAST_FIXTURE")
	if err != nil || len(interfaces) != 1 || interfaces[0].Flags&net.FlagLoopback == 0 || len(password) < 32 {
		t.Fatal("requires an isolated Owncast fixture")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 35*time.Second)
	defer cancel()
	tr := &http.Transport{}
	defer tr.CloseIdleConnections()
	client := http.Client{Transport: tr, Timeout: 4 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	post := func(path string, data any, result any) {
		t.Helper()
		body, err := json.Marshal(data)
		if err != nil {
			t.Fatal("fixture encoding")
		}
		req, err := http.NewRequestWithContext(ctx, "POST", "http://"+owncastTestServer+"/api/"+path, bytes.NewReader(body))
		if err != nil {
			t.Fatal("fixture request")
		}
		req.Header.Set("Content-Type", "application/json")
		if strings.HasPrefix(path, "admin/") {
			req.SetBasicAuth("admin", password)
		}
		res, err := client.Do(req)
		if err != nil {
			t.Fatal("isolated server unavailable", path)
		}
		defer res.Body.Close()
		if res.StatusCode != 200 {
			t.Fatal("server refused fixture", path, res.StatusCode)
		}
		if result == nil {
			var status struct{ Success *bool }
			if json.NewDecoder(res.Body).Decode(&status) != nil || status.Success != nil && !*status.Success {
				t.Fatal("fixture configuration failed", path)
			}
		} else if json.NewDecoder(res.Body).Decode(result) != nil {
			t.Fatal("invalid fixture response", path)
		}
	}
	const room = "stream.example.org"
	a := newLocalFixture(t)
	pair := openLocalPair(t, a, "owncast", room, "official")
	post("admin/config/serverurl", map[string]string{"value": "https://" + room}, nil)
	if err := emotes.OwncastFixture(ctx, owncastLoop{tr}); err != nil {
		t.Fatal("emoji fixture", err)
	}
	var hook struct{ ID int }
	post("admin/webhooks/create", map[string]any{"url": pair.URL, "secret": pair.Body, "events": []string{"CHAT", "VISIBILITY-UPDATE"}}, &hook)
	if hook.ID < 1 {
		t.Fatal("failed to register signed webhook")
	}
	ready, events, stopped := make(chan struct{}, 1), make(chan chat.Event, 8), make(chan error, 1)
	go func() {
		stopped <- extra.OwncastFixture(ctx, owncastLoop{tr}, func(e chat.Event) {
			select {
			case events <- e:
			case <-ctx.Done():
			}
		}, func(state, detail string) {
			if state == "CONNECTED" {
				ready <- struct{}{}
			}
		})
	}()
	select {
	case <-ready:
	case err := <-stopped:
		t.Fatal("guest rejected", err)
	case <-ctx.Done():
		t.Fatal("guest timed out")
	}
	// This second guest belongs only to the isolated fixture. The actual
	// viewer adapter never sends chat.
	var sender struct{ AccessToken string }
	post("chat/register", map[string]string{"displayName": "OwncastFixture"}, &sender)
	if sender.AccessToken == "" {
		t.Fatal("missing local test user")
	}
	socket, _, err := websocket.Dial(ctx, "ws://"+owncastTestServer+"/ws?accessToken="+url.QueryEscape(sender.AccessToken), &websocket.DialOptions{HTTPClient: &client})
	if err != nil {
		t.Fatal("could not open local sender")
	}
	defer socket.CloseNow()
	for {
		_, raw, err := socket.Read(ctx)
		if err != nil {
			t.Fatal("unable to join local sender")
		}
		if bytes.Contains(raw, []byte("CONNECTED_USER_INFO")) {
			break
		}
	}
	if socket.Write(ctx, websocket.MessageText, []byte(`{"type":"CHAT","body":"MultiDanmaku **sample** & hello :mdfixture:"}`)) != nil {
		t.Fatal("fixture send failed")
	}
	next := func() chat.Event {
		t.Helper()
		select {
		case event := <-events:
			return event
		case err := <-stopped:
			t.Fatal("unexpected disconnect", err)
		case <-ctx.Done():
			t.Fatal("missing viewer event")
		}
		return chat.Event{}
	}
	v := next()
	official := localHistory(t, a, "owncast", 1)
	if len(official) != 1 || official[0].Protocol != "official" || official[0].Text != v.Text || v.Text != "MultiDanmaku sample & hello :mdfixture:" || v.Emotes != ":mdfixture:" || official[0].Emotes != v.Emotes || v.EventID == "" || v.EventID != official[0].EventID || v.AuthorName != "OwncastFixture" || v.AuthorName != official[0].AuthorName {
		t.Fatal("public text or attribution mismatch")
	}
	post("admin/chat/messagevisibility", map[string]any{"idArray": []string{v.EventID}, "visible": false}, nil)
	deletion := next()
	if deletion.Clear != chat.ClearItem || deletion.RelatedID != v.EventID {
		t.Fatal("missing viewer withdrawal")
	}
	for len(a.Events.Snapshot("owncast")) > 0 {
		select {
		case <-time.After(10 * time.Millisecond):
		case <-ctx.Done():
			t.Fatal("webhook did not retract the message")
		}
	}
	post("admin/webhooks/delete", map[string]int{"id": hook.ID}, nil)
	if a.ExtraAction("default", "owncast", room, "disconnect") != nil {
		t.Fatal("webhook disconnect")
	}
	closedLocalPort(t, pair.URL)
	cancel()
	select {
	case <-stopped:
	case <-time.After(3 * time.Second):
		t.Fatal("guest failed to stop")
	}
	t.Log("Owncast 0.3.0 verified signed webhook and anonymous viewer, matching emoji, message and withdrawal, clean disconnect")
}

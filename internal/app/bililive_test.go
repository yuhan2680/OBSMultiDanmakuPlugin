package app

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/config"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/media"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/partner"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/partner/bililive"
)

func biliWait(t *testing.T, a *App, stage string) BiliStatus {
	t.Helper()
	until := time.Now().Add(4 * time.Second)
	for time.Now().Before(until) {
		v := a.Status()["biliLive"].(BiliStatus)
		if v.Stage == stage {
			return v
		}
		time.Sleep(2 * time.Millisecond)
	}
	t.Fatal("expected state", stage, a.Status()["biliLive"])
	return BiliStatus{}
}

func TestBiliTemporaryIngestAndRecovery(t *testing.T) {
	key, capability, state := partner.Key(), partner.Key(), partner.Key()
	store, err := config.Open(t.TempDir(), false)
	if err != nil {
		t.Fatal(err)
	}
	if err = store.Update(nil, map[string]string{"bilibili/ingestURL": "rtmps://manual.bilivideo.com/live", "bilibili/streamKey": "manual-key"}, true); err != nil {
		t.Fatal(err)
	}
	const origin = "https://operator.example.org"
	a := New(store, func(raw string) error {
		u, _ := url.Parse(raw)
		if u.Host != "account.bilibili.com" || u.Query().Get("state") != state || u.Query().Get("gourl") != origin+"/bili/oauth" {
			t.Error("browser destination")
		}
		return nil
	})
	defer a.Close()
	profile := store.Profiles().Active
	const push = "rtmps://test.bilivideo.com/live/temp-key?auth=unique%2Fsign"
	const grant = "https://live.bilibili.com/fixture?qr=unique"
	var ready, started, ended atomic.Bool
	transport := setupTransport(func(r *http.Request) (*http.Response, error) {
		if r.URL.Host != "operator.example.org" {
			t.Error("operator host")
		}
		stage := "scanning"
		obj := map[string]any{"area": 7, "account": "Fixture"}
		if r.URL.Path != "/bili/begin" && !partner.Authorized(r, capability) {
			t.Error("wrong session key")
		}
		switch r.URL.Path {
		case "/bili/begin":
			if !partner.Authorized(r, key) {
				t.Error("wrong pairing key")
			}
			stage = bililive.Authorizing
			obj["clientID"] = "example"
			obj["state"] = state
			obj["session"] = capability
		case "/bili/status":
			if ready.Load() {
				stage = bililive.Ready
			} else {
				obj["grantURL"] = grant
			}
		case "/bili/start":
			if started.Swap(true) {
				t.Error("started twice")
			}
			return nil, errors.New("lost response")
		case "/bili/recover":
			if !started.Load() {
				t.Error("recovered without consent")
			}
			stage = bililive.Live
			obj["pushURL"] = push
		case "/bili/end":
			stage = bililive.Ended
			ended.Store(true)
		default:
			t.Error("unexpected request")
		}
		obj["stage"] = stage
		b, _ := json.Marshal(obj)
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(string(b)))}, nil
	})
	in := BiliCommand{Action: "begin", Origin: origin, PairKey: key, Confirm: true}
	if a.biliCommand("wrong", in, transport, time.Millisecond) == nil {
		t.Fatal("profile bypass")
	}
	if err = a.biliCommand(profile, in, transport, 5*time.Millisecond); err != nil {
		t.Fatal(err)
	}
	v := biliWait(t, a, "scanning")
	if a.BiliGrant("invalid") != "" || a.BiliGrant(v.Revision) != grant {
		t.Fatal("qr binding")
	}
	if a.Target("bilibili", true) == nil || a.ClearSecrets(profile, "bilibili") == nil || a.SelectProfile("other") == nil {
		t.Fatal("session overwritten")
	}
	cmd := BiliCommand{Action: "start", Revision: v.Revision, Confirm: true}
	if a.BiliLive(profile, cmd) == nil {
		t.Fatal("started before scan")
	}
	ready.Store(true)
	biliWait(t, a, "ready")
	if a.BiliGrant(v.Revision) != "" {
		t.Fatal("stale qr")
	}
	if a.BiliLive(profile, BiliCommand{Action: "start", Revision: v.Revision}) == nil {
		t.Fatal("no confirmation")
	}
	if a.BiliLive(profile, BiliCommand{Action: "start", Revision: "other", Confirm: true}) == nil {
		t.Fatal("stale revision")
	}
	if err = a.BiliLive(profile, cmd); err != nil {
		t.Fatal(err)
	}
	v = biliWait(t, a, "live")
	if v.Enabled || a.BiliLive(profile, cmd) == nil {
		t.Fatal("unexpected forwarding or re-start")
	}
	if err = a.BiliLive(profile, BiliCommand{Action: "enable", Revision: v.Revision}); err != nil {
		t.Fatal(err)
	}
	if a.Status()["outputs"].(map[string]media.TargetStatus)["bilibili"].State != "WAITING_FOR_INPUT" {
		t.Fatal("not armed")
	}
	if store.Settings().Get("bilibili").Enabled {
		t.Fatal("persisted temporary target")
	}
	for _, out := range []any{a.Status(), a.ExportSettings(), a.Form(), a.Diagnostics()} {
		b, _ := json.Marshal(out)
		for _, marker := range []string{key, capability, state, "manual-key", "temp-key", "unique%2Fsign", "qr=unique"} {
			if strings.Contains(string(b), marker) {
				t.Fatal("published private field")
			}
		}
	}
	if err = a.BiliLive(profile, BiliCommand{Action: "end", Revision: v.Revision, Confirm: true}); err != nil {
		t.Fatal(err)
	}
	biliWait(t, a, "")
	if !ended.Load() {
		t.Fatal("remote session retained")
	}
	if a.Status()["outputs"].(map[string]media.TargetStatus)["bilibili"].State != "DISABLED" {
		t.Fatal("temporary target retained")
	}
	if val, _ := store.Get("bilibili/streamKey"); val != "manual-key" {
		t.Fatal("manual destination overwritten")
	}
}

func TestBiliRejectUnconfirmedAndUntrustedDestination(t *testing.T) {
	a, _ := setupApp(t, "twitch", nil)
	b := &biliSession{lastContact: time.Now()}
	a.updateBili(b, "status", bililive.Result{Stage: bililive.Live, PushURL: "rtmps://ok.bilivideo.com/live/temp"}, nil)
	if b.target.key != "" || b.view.Stage != "unreachable" {
		t.Fatal("automatic start")
	}
	b.consent = true
	a.updateBili(b, "start", bililive.Result{Stage: bililive.Live, PushURL: "rtmps://wrong.example.org/live/secret"}, nil)
	if b.target.key != "" || b.view.Stage != "unreachable" {
		t.Fatal("untrusted destination")
	}
	b.lastContact = time.Now().Add(-2 * time.Minute)
	b.view.Enabled = true
	a.updateBili(b, "status", bililive.Result{}, context.DeadlineExceeded)
	if b.view.Enabled {
		t.Fatal("stale live output")
	}
}

package app

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/chat"
)

func TestUnconfirmedProjectBlocksAutomaticStartsAndStaleTabs(t *testing.T) {
	prev := sources["bilibili"]["official"]
	t.Cleanup(func() { sources["bilibili"]["official"] = prev })
	a := newLocalFixture(t)
	opened := make(chan struct{}, 3)
	sources["bilibili"]["official"] = source{run: func(ctx context.Context, c chat.Config, _ func(chat.Event), report func(string, string)) error {
		if c.Project == nil {
			return errors.New("missing observer")
		}
		c.Project(chat.ProjectStarted)
		report("CONNECTED", "")
		opened <- struct{}{}
		<-ctx.Done()
		c.Project(chat.ProjectUnconfirmed)
		return ctx.Err()
	}}
	current := a.Profiles().Active
	cfg := a.store.Settings()
	for i, target := range cfg.Targets {
		if target.ID == "bilibili" {
			cfg.Targets[i].Mode = "official"
			cfg.Targets[i].Approved = true
			cfg.Targets[i].Enabled = true
			cfg.Targets[i].Room = "5566"
			cfg.Targets[i].AppID = "12345"
		}
	}
	if err := a.store.Update(&cfg, nil, true); err != nil {
		t.Fatal(err)
	}
	check := func() string {
		t.Helper()
		snapshot := a.Status()
		ticket := snapshot["biliProjectCheck"].(string)
		status := snapshot["chats"].(map[string]State)["bilibili"]
		if ticket == "" || status.State != "ACTION_REQUIRED" || status.Detail != checkBiliProject {
			t.Fatal("missing cleanup warning")
		}
		return ticket
	}
	wait := func() {
		t.Helper()
		select {
		case <-opened:
		case <-time.After(3 * time.Second):
			t.Fatal("job not started")
		}
	}
	if err := a.Chat(current, "bilibili", "connect", true); err != nil {
		t.Fatal(err)
	}
	wait()
	// A second click cancels the previous project. Its unconfirmed
	// cleanup must stop this same command from starting another one.
	if err := a.Chat(current, "bilibili", "connect", true); err == nil {
		t.Fatal("started during failed cleanup")
	}
	ticket := check()
	if err := a.Chat(current, "bilibili", "disconnect", true); err != nil {
		t.Fatal(err)
	}
	a.op.Lock()
	delete(a.manualStop, "bilibili")
	a.connectEnabled()
	a.op.Unlock()
	if len(opened) != 0 || check() != ticket {
		t.Fatal("automatic start or lost warning")
	}
	other, err := a.CreateProfile("other", nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := a.SelectProfile(other.ID); err != nil {
		t.Fatal(err)
	}
	if a.Status()["biliProjectCheck"] != "" {
		t.Fatal("warning leaked across profiles")
	}
	if err := a.SelectProfile(current); err != nil {
		t.Fatal(err)
	}
	rev := a.store.Revision()
	for _, bad := range [][3]string{{other.ID, rev, ticket}, {current, "stale", ticket}, {current, "", ticket}, {current, rev, "stale"}, {current, rev, ""}} {
		if a.ResumeBiliProject(bad[0], bad[1], bad[2]) == nil || check() != ticket {
			t.Fatal("stale acknowledgement accepted")
		}
	}
	if err := a.ResumeBiliProject(current, rev, ticket); err != nil {
		t.Fatal(err)
	}
	wait()
	if a.Status()["biliProjectCheck"] != "" || a.ResumeBiliProject(current, rev, ticket) == nil {
		t.Fatal("replayed live acknowledgement")
	}
	if err := a.Chat(current, "bilibili", "disconnect", true); err != nil {
		t.Fatal(err)
	}
	if check() == ticket || a.ResumeBiliProject(current, rev, ticket) == nil {
		t.Fatal("old ticket accepted for new failure")
	}
}

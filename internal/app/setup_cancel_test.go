package app

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/chat"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/platform/oauth"
	"golang.org/x/oauth2"
)

func TestSwitchProfileRejectsLateOAuthGrant(t *testing.T) {
	a, original := setupApp(t, "twitch", func(string) error { return nil })
	next, err := a.CreateProfile("other", nil)
	if err != nil {
		t.Fatal(err)
	}
	authorizing := make(chan struct{})
	grantResult := make(chan error, 1)
	provider := setupProviders["twitch"]
	provider.authorize = func(ctx context.Context, c chat.Config, _ string, _ func(string) error, _ <-chan chat.Callback) error {
		close(authorizing)
		<-ctx.Done()
		// Model an in-flight exchange returning a token after cancellation.
		err := oauth.StoreGrant(c, &oauth2.Token{AccessToken: "late-fixture-token"})
		grantResult <- err
		return err
	}
	if err := a.beginSetup(original, "twitch", nil, true, false, true, provider); err != nil {
		t.Fatal(err)
	}
	select {
	case <-authorizing:
	case <-time.After(time.Second):
		t.Fatal("authorization did not start")
	}
	if err := a.SelectProfile(next.ID); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-grantResult:
		if !errors.Is(err, chat.ErrAction) {
			t.Fatalf("late credential write returned %v", err)
		}
	default:
		t.Fatal("profile switched before its worker finished")
	}
	if a.store.Has("twitch/token") {
		t.Fatal("grant persisted in the replacement profile")
	}
	if err := a.SelectProfile(original); err != nil {
		t.Fatal(err)
	}
	if a.store.Has("twitch/token") {
		t.Fatal("canceled grant persisted in the original profile")
	}
}

package app

import (
	"context"
	"errors"
	"strings"

	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/chat"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/config"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/livecheck"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/media"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/platform/youtube"
)

func (a *App) credentials(ctx context.Context, t config.Target, temporary bool) chat.Config {
	var callback func(int)
	if a.Check != nil && t.ID == "youtube" {
		callback = a.Check.ListenCallback
	}
	return chat.Config{Room: t.Room, ClientID: t.ClientID, AppID: t.AppID, RESTFallback: t.RESTFallback, Mode: t.Mode, SendEnabled: t.SendEnabled, PublicAPIKey: t.PublicAPIKey, IngestAccess: t.IngestAccess, DirectReadApproved: t.DirectReadApproved, TokenMutex: a.tokens[t.ID],
		OAuthRenewal:  a.observeRenewal(t.ID),
		OAuthLoopback: callback,
		Secret:        func(n string) string { v, _ := a.store.Get(t.ID + "/" + n); return v },
		OptionalSecret: func(name string) (string, error) {
			key := t.ID + "/" + name
			value, err := a.store.Get(key)
			if err == nil && value == "" {
				err = config.ErrMissing
			}
			// Session-only references can outlive the process holding their value.
			if errors.Is(err, config.ErrMissing) && !a.store.Has(key) && !a.store.Temporary(key) {
				return "", nil
			}
			return value, err
		},
		Save: func(n, v string) error {
			if err := ctx.Err(); err != nil {
				return err
			}
			if n != "token" {
				return errors.New("无效的凭据字段")
			}
			return a.store.Update(nil, map[string]string{t.ID + "/" + n: v}, temporary)
		}}
}
func (a *App) Broadcasts(ctx context.Context, profileID string) ([]youtube.Broadcast, error) {
	a.op.Lock()
	defer a.op.Unlock()
	if err := a.checkProfile(profileID); err != nil {
		return nil, err
	}
	return youtube.Broadcasts(ctx, a.credentials(ctx, a.store.Settings().Get("youtube"), a.store.Temporary("youtube/token")))
}

func (a *App) adoptIngest(t config.Target, base, key string, sessionOnly bool) error {
	if strings.TrimSpace(key) == "" {
		return errors.New("平台没有返回可用推流密钥")
	}
	if err := media.ValidateTarget(t.ID, base, key); err != nil {
		return err
	}
	// Match the setup wizard. Never redirect an active output to a new
	// broadcast while the operator is only fetching settings.
	if err := a.store.SaveOAuthIngest(nil, t.ID, base, key, sessionOnly); err != nil {
		return err
	}
	a.Check.Record(t.ID, livecheck.Ingest)
	return nil
}

// Discard only fetched fields. Explicit manual edits in this same transaction
// win. Older values without origin information are left alone.
func (a *App) discardFetchedFields(id string, changes map[string]string) bool {
	dropped := false
	for field := range a.store.OAuthIngestFields(id) {
		key := id + "/" + field
		if _, manual := changes[key]; !manual {
			changes[key] = ""
			dropped = true
		}
	}
	return dropped
}

// Called with op held on explicit revocation or a new OAuth grant, never a
// refresh. Commit the new account and removal of the old account's stream
// settings together. On revoke, retain the token for the provider request.
func (a *App) replaceOAuthAccess(id, grant string, temporary bool) error {
	s := a.store.Settings()
	changes := map[string]string{}
	dropped := a.discardFetchedFields(id, changes)
	if grant != "" {
		changes[id+"/token"] = grant
	} else if !dropped && !s.Get(id).IngestAccess {
		return nil
	}
	for i := range s.Targets {
		t := &s.Targets[i]
		if t.ID == id {
			if grant == "" {
				t.IngestAccess = false
			}
			if dropped {
				t.Enabled = false
			}
		}
	}
	if err := a.store.Update(&s, changes, temporary); err != nil {
		return err
	}
	if dropped {
		return a.applyTarget(id, endpoint{}, false)
	}
	return nil
}

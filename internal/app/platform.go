package app

import (
	"context"
	"errors"
	"strings"

	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/chat"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/config"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/media"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/platform/youtube"
)

func (a *App) credentials(ctx context.Context, t config.Target, temporary bool) chat.Config {
	return chat.Config{Room: t.Room, ClientID: t.ClientID, AppID: t.AppID, RESTFallback: t.RESTFallback, Mode: t.Mode, SendEnabled: t.SendEnabled, PublicAPIKey: t.PublicAPIKey, IngestAccess: t.IngestAccess, DirectReadApproved: t.DirectReadApproved, TokenMutex: a.tokens[t.ID],
		Secret: func(n string) string { v, _ := a.store.Get(t.ID + "/" + n); return v },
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
	if err := a.store.Update(nil, map[string]string{t.ID + "/ingestURL": base, t.ID + "/streamKey": key}, sessionOnly); err != nil {
		return err
	}
	return a.applyTarget(t.ID, endpoint{base, key}, t.Enabled)
}

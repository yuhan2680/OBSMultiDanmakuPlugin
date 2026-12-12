package app

import (
	"context"
	"errors"
	"slices"
	"strings"

	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/config"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/media"
)

type Destination struct {
	config.CustomTarget
	HasURL         bool   `json:"hasURL"`
	HasKey         bool   `json:"hasKey"`
	SecretRevision string `json:"secretRevision,omitempty"`
}
type DestinationEdit struct {
	config.CustomTarget
	URL         string `json:"url"`
	Key         string `json:"key"`
	SessionOnly bool   `json:"sessionOnly"`
}

func (a *App) Destinations() []Destination {
	a.op.Lock()
	defer a.op.Unlock()
	return a.destinations(a.store.Settings().Custom)
}

func (a *App) destinations(custom []config.CustomTarget) []Destination {
	list := []Destination{}
	for _, t := range custom {
		list = append(list, Destination{CustomTarget: t, HasURL: a.store.Has(t.ID + "/ingestURL"), HasKey: a.store.Has(t.ID + "/streamKey"), SecretRevision: a.store.SecretRevision(t.ID)})
	}
	return list
}
func customIndex(targets []config.CustomTarget, id string) int {
	return slices.IndexFunc(targets, func(t config.CustomTarget) bool { return t.ID == id })
}

// These helpers run under the same operator-command lock as built-in targets.
func (a *App) armCustom(list []config.CustomTarget) {
	for _, t := range list {
		var ep endpoint
		var err error
		if t.Enabled {
			ep, err = a.endpoint(t.ID, nil)
		}
		if err == nil {
			err = a.applyTarget(t.ID, ep, t.Enabled)
		}
		if err != nil {
			_ = a.engine.SetTarget(t.ID, "", "", false)
			a.mu.Lock()
			a.setupErrors[t.ID] = err.Error()
			a.mu.Unlock()
		}
	}
}
func (a *App) resetCustom() {
	for id := range a.engine.Status().Targets {
		if config.IsCustomID(id) {
			a.engine.RemoveTarget(id)
		}
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	for id := range a.setupErrors {
		if config.IsCustomID(id) {
			delete(a.setupErrors, id)
		}
	}
}
func (a *App) checkDestination(profile, revision string) error {
	if err := a.checkProfile(profile); err != nil {
		return err
	}
	if revision == "" {
		return errors.New("设置已更新，请载入最新设置后再操作。")
	}
	return a.checkRevision(revision)
}

func (a *App) SaveDestination(profile, revision string, edit DestinationEdit) (string, error) {
	a.op.Lock()
	defer a.op.Unlock()
	if err := a.checkDestination(profile, revision); err != nil {
		return "", err
	}
	s := a.store.Settings()
	t := edit.CustomTarget
	t.Label = strings.TrimSpace(t.Label)
	if t.ID == "" {
		if len(s.Custom) >= 8 {
			return "", errors.New("最多可配置八个自定义推流目标")
		}
		for {
			t.ID = "rtmp-" + config.Random()[:12]
			if customIndex(s.Custom, t.ID) < 0 {
				break
			}
		}
		s.Custom = append(s.Custom, t)
	} else {
		i := customIndex(s.Custom, t.ID)
		if i < 0 {
			return "", errors.New("自定义推流目标不存在，请刷新列表")
		}
		s.Custom[i] = t
	}
	if err := s.Validate(); err != nil {
		return "", err
	}
	edits := map[string]string{}
	raw, key := strings.TrimSpace(edit.URL), strings.TrimSpace(edit.Key)
	if raw != "" {
		base, extracted, err := media.SplitIngest(t.ID, raw, key == "")
		if err != nil {
			return "", err
		}
		edits[t.ID+"/ingestURL"] = base
		if extracted != "" {
			key = extracted
		}
	}
	if key != "" {
		edits[t.ID+"/streamKey"] = key
	}
	ep, err := a.endpoint(t.ID, edits)
	if err != nil {
		return "", err
	}
	if t.Enabled || (ep.url != "" && ep.key != "") {
		if err = media.ValidateTarget(t.ID, ep.url, ep.key); err != nil {
			return "", err
		}
	}
	if err = a.store.Update(&s, edits, edit.SessionOnly); err != nil {
		return "", err
	}
	if err = a.applyTarget(t.ID, ep, t.Enabled); err != nil {
		return "", err
	}
	return t.ID, nil
}
func (a *App) DeleteDestination(profile, revision, id string) error {
	a.op.Lock()
	defer a.op.Unlock()
	if err := a.checkDestination(profile, revision); err != nil {
		return err
	}
	s := a.store.Settings()
	i := customIndex(s.Custom, id)
	if i < 0 {
		return errors.New("自定义推流目标不存在")
	}
	s.Custom = slices.Delete(s.Custom, i, i+1)
	if err := a.store.Update(&s, map[string]string{id + "/ingestURL": "", id + "/streamKey": ""}, false); err != nil {
		return err
	}
	a.engine.RemoveTarget(id)
	a.mu.Lock()
	delete(a.setupErrors, id)
	a.mu.Unlock()
	return nil
}
func (a *App) probeURL(profile, revision, id string) (string, error) {
	a.op.Lock()
	defer a.op.Unlock()
	if err := a.checkDestination(profile, revision); err != nil {
		return "", err
	}
	if !slices.Contains(config.IDs, id) && customIndex(a.store.Settings().Custom, id) < 0 {
		return "", errors.New("推流目标不存在")
	}
	return a.store.Get(id + "/ingestURL")
}

func (a *App) ProbeDestination(ctx context.Context, profile, revision, id string) (media.ProbeResult, error) {
	// Never serialize a network handshake with a shutdown or stop command.
	url, err := a.probeURL(profile, revision, id)
	if err != nil {
		return media.ProbeResult{}, err
	}
	return a.engine.Probe(ctx, id, url)
}

package config

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestProfilesKeepSecretsSeparate(t *testing.T) {
	dir := t.TempDir()
	s, err := Open(dir, false)
	if err != nil {
		t.Fatal(err)
	}
	if err = s.Update(nil, map[string]string{"obs/key": "session-key-fixture"}, true); err != nil {
		t.Fatal(err)
	}
	exported := s.Settings()
	b, _ := json.Marshal(exported)
	if strings.Contains(string(b), "credential") || strings.Contains(string(b), "session-key-fixture") {
		t.Fatal("secret in portable settings")
	}
	p, err := s.CreateProfile("旅行", &exported)
	if err != nil {
		t.Fatal(err)
	}
	if err = s.Select("../escape"); err == nil {
		t.Fatal("invalid id allowed")
	}
	if err = s.Select(p.ID); err != nil || s.Has("obs/key") {
		t.Fatal("secret copied across profiles", err)
	}
	second, err := Open(dir, false)
	if err != nil || second.Profiles().Active != p.ID {
		t.Fatal("selection not durable")
	}
	if err = s.Select("default"); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.Get("obs/key"); got != "session-key-fixture" {
		t.Fatal("original profile lost")
	}
}

func TestProfileImportAndMissingFile(t *testing.T) {
	dir := t.TempDir()
	s, err := Open(dir, false)
	if err != nil {
		t.Fatal(err)
	}
	original := s.Settings()
	original.Automation.ArmOnLaunch = true
	for i := range original.Targets {
		original.Targets[i].Approved = true
		original.Targets[i].DirectReadApproved = true
		original.Targets[i].AutoLive = true
		original.Targets[i].SendEnabled = true
		original.Targets[i].IngestAccess = true
	}
	p, err := s.CreateProfile("导入", &original)
	if err != nil {
		t.Fatal(err)
	}
	if err = s.Select(p.ID); err != nil {
		t.Fatal(err)
	}
	current := s.Settings()
	if current.Automation.ArmOnLaunch {
		t.Fatal("import enabled unattended streaming")
	}
	for _, target := range current.Targets {
		if target.Approved || target.DirectReadApproved || target.AutoLive || target.IngestAccess || target.SendEnabled {
			t.Fatal("import reused platform authorization")
		}
	}
	if !original.Targets[0].Approved {
		t.Fatal("import mutated the caller's settings")
	}
	if err = os.Remove(profilePath(dir, p.ID)); err != nil {
		t.Fatal(err)
	}
	if _, err = Open(dir, false); err == nil {
		t.Fatal("silently replaced a missing profile")
	}
}

func TestExplicitRecoveryPreservesCorruptIndex(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "profiles.json")
	if err := os.WriteFile(path, []byte("{bad index"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := Open(dir, false); err == nil {
		t.Fatal("expected an index error")
	}
	s, err := Open(dir, true)
	if err != nil || s.Profiles().Active != "default" {
		t.Fatal("failed to recover index", err)
	}
	backups, err := filepath.Glob(path + ".*.bak")
	if err != nil || len(backups) != 1 {
		t.Fatal("missing index backup")
	}
	raw, err := os.ReadFile(backups[0])
	if err != nil || string(raw) != "{bad index" {
		t.Fatal("changed original index")
	}
}

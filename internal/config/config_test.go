package config

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

type mockVault map[string]string

func (v mockVault) Set(_, k, s string) error {
	if s == "reject" {
		return errors.New("size")
	}
	v[k] = s
	return nil
}
func (v mockVault) Get(_, k string) (string, error) { return v[k], nil }
func (v mockVault) Delete(_, k string) error        { delete(v, k); return nil }
func TestVaultAndAtomicUpdate(t *testing.T) {
	dir := t.TempDir()
	s, err := Open(dir, false)
	if err != nil {
		t.Fatal(err)
	}
	v := mockVault{}
	s.vault = v
	const k = "twitch/streamKey"
	if err = s.Update(nil, map[string]string{k: "sensitive-test-value"}, false); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(s.path)
	if bytes.Contains(b, []byte("sensitive-test-value")) {
		t.Fatal("credential in config")
	}
	cfg := s.Settings()
	cfg.Port++
	if !errors.Is(s.Update(&cfg, map[string]string{k: "reject"}, false), ErrVault) {
		t.Fatal("wanted vault error")
	}
	if s.Settings().Port == cfg.Port || len(v) != 1 {
		t.Fatal("partial update")
	}
	again, err := Open(dir, false)
	if err != nil {
		t.Fatal(err)
	}
	again.vault = v
	if got, _ := again.Get(k); got != "sensitive-test-value" {
		t.Fatal("persistent credential unavailable")
	}
	if err = s.Update(nil, map[string]string{k: "ephemeral"}, true); err != nil {
		t.Fatal(err)
	}
	again, err = Open(dir, false)
	if err != nil {
		t.Fatal(err)
	}
	if again.Has(k) || len(v) != 0 {
		t.Fatal("session-only value persisted")
	}
}
func TestCorruptPreservedUntilRecovery(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "settings.json")
	os.WriteFile(path, []byte("broken"), 0600)
	if _, err := Open(dir, false); err == nil {
		t.Fatal("corruption ignored")
	}
	if b, _ := os.ReadFile(path); string(b) != "broken" {
		t.Fatal("file overwritten")
	}
	if _, err := Open(dir, true); err != nil {
		t.Fatal(err)
	}
	backups, _ := filepath.Glob(path + ".*.bak")
	if len(backups) != 1 {
		t.Fatal("missing backup")
	}
}

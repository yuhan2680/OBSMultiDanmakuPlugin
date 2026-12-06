//go:build linux || darwin

package config

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/zalando/go-keyring"
)

// The external harness provisions and unlocks a disposable desktop vault.
// Ordinary developer tests leave the user's keychain untouched.
func TestIsolatedDesktopVault(t *testing.T) {
	if os.Getenv("MULTISTREAM_DISPOSABLE_VAULT") != "1" {
		t.Skip("run scripts/desktop_vault.py with an isolated keychain")
	}
	dir := t.TempDir()
	store, err := Open(dir, false)
	if err != nil {
		t.Fatal(err)
	}
	const name = "obs/key"
	previous := ""
	for range 2 {
		value := Random()
		if err := store.Update(nil, map[string]string{name: value}, false); err != nil {
			t.Fatal(err)
		}
		ref := store.data.Refs[name]
		if ref == previous {
			t.Fatal("credential rotation reused storage record")
		}
		t.Cleanup(func() { _ = store.vault.Delete(Service, ref) })
		settings, err := os.ReadFile(filepath.Join(dir, "settings.json"))
		if err != nil || bytes.Contains(settings, []byte(value)) {
			t.Fatal("settings must contain only a vault reference")
		}
		store, err = Open(dir, false)
		if err != nil {
			t.Fatal(err)
		}
		got, err := store.Get(name)
		if err != nil || got != value {
			t.Fatal("credential did not survive a settings reload")
		}
		if previous != "" {
			if _, err := store.vault.Get(Service, previous); !errors.Is(err, keyring.ErrNotFound) {
				t.Fatal("rotated credential was retained")
			}
		}
		previous = ref
	}
	if err := store.Update(nil, map[string]string{name: ""}, false); err != nil {
		t.Fatal(err)
	}
	if _, err := store.vault.Get(Service, previous); !errors.Is(err, keyring.ErrNotFound) {
		t.Fatal("removed credential was retained")
	}
}

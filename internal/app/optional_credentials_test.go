package app

import (
	"errors"
	"testing"

	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/config"
)

func TestOptionalCredentialDistinguishesExpiredSession(t *testing.T) {
	dir := t.TempDir()
	store, err := config.Open(dir, false)
	if err != nil {
		t.Fatal(err)
	}
	target := store.Settings().Get("bilibili")
	read := (&App{store: store}).credentials(t.Context(), target, true).OptionalSecret
	if value, err := read("sessdata"); err != nil || value != "" {
		t.Fatal("unset credential", err)
	}
	if err := store.Update(nil, map[string]string{"bilibili/sessdata": "fixture-session"}, true); err != nil {
		t.Fatal(err)
	}
	if value, err := read("sessdata"); err != nil || value != "fixture-session" {
		t.Fatal("session credential was unavailable", err)
	}

	reopened, err := config.Open(dir, false)
	if err != nil {
		t.Fatal(err)
	}
	read = (&App{store: reopened}).credentials(t.Context(), target, true).OptionalSecret
	if value, err := read("sessdata"); !errors.Is(err, config.ErrMissing) || value != "" {
		t.Fatal("expired session treated as guest configuration", err)
	}
	if err := reopened.Update(nil, map[string]string{"bilibili/sessdata": ""}, true); err != nil {
		t.Fatal(err)
	}
	if value, err := read("sessdata"); err != nil || value != "" {
		t.Fatal("explicitly cleared credential should allow guest mode", err)
	}
}

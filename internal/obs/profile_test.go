package obs

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestOfflineWriteAndBackup(t *testing.T) {
	dir := t.TempDir()
	base := filepath.Join(dir, "basic", "profiles", "Demo")
	if err := os.MkdirAll(base, 0700); err != nil {
		t.Fatal(err)
	}
	os.WriteFile(filepath.Join(dir, "user.ini"), []byte("[Basic]\nProfileDir=Demo\nProfile=Demo\n"), 0600)
	os.WriteFile(filepath.Join(base, "basic.ini"), []byte("[General]\nName=Demo\n"), 0600)
	old := `{"type":"rtmp_common","settings":{"key":"example-prior-key"},"hotkeys":{}}`
	os.WriteFile(filepath.Join(base, "service.json"), []byte(old), 0600)
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	p, err := inspectLocal(root)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = writeProfile(root, p.ID, 1935, "new-local-key", func() error { return errRunning }); !errors.Is(err, errRunning) {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(filepath.Join(base, "service.json"))
	if string(b) != old {
		t.Fatal("changed although OBS running")
	}
	backup, err := writeProfile(root, p.ID, 1935, "new-local-key", func() error { return nil })
	if err != nil {
		t.Fatal(err)
	}
	b, _ = os.ReadFile(filepath.Join(base, backup))
	if string(b) != old {
		t.Fatal("backup is not original bytes")
	}
	b, _ = os.ReadFile(filepath.Join(base, "service.json"))
	if strings.Contains(string(b), "example-prior-key") || !strings.Contains(string(b), "new-local-key") || !strings.Contains(string(b), "hotkeys") {
		t.Fatal("incorrect service replacement")
	}
	if _, err = writeProfile(root, p.ID, 1935, "changed", func() error { return nil }); !errors.Is(err, errChanged) {
		t.Fatal("stale preview accepted")
	}
	os.WriteFile(filepath.Join(dir, "user.ini"), []byte("[Basic]\nProfileDir=../../other\n"), 0600)
	if _, err = inspectLocal(root); err == nil {
		t.Fatal("invalid profile selected")
	}
}

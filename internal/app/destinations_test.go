package app

import (
	"encoding/json"
	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/config"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCustomDestinationCredentials(t *testing.T) {
	dir := t.TempDir()
	s, err := config.Open(dir, false)
	if err != nil {
		t.Fatal(err)
	}
	a := New(s, nil)
	defer a.Close()
	edit := DestinationEdit{CustomTarget: config.CustomTarget{Label: "Backup", Enabled: true}, URL: "rtmps://public.example/app/key-one?sig=a%2B1", SessionOnly: true}
	id, err := a.SaveDestination(edit)
	if err != nil {
		t.Fatal(err)
	}
	if !config.IsCustomID(id) {
		t.Fatal("generated id invalid")
	}
	raw, _ := json.Marshal(a.Destinations())
	if strings.Contains(string(raw), "public.example") || strings.Contains(string(raw), "key-one") {
		t.Fatal("exposed secret")
	}
	ed := s.Settings().Custom[0]
	edit.CustomTarget = ed
	edit.URL = "rtmps://public.example/app/replacement?sig=b%2Bc"
	if _, err = a.SaveDestination(edit); err != nil {
		t.Fatal(err)
	}
	if k, _ := s.Get(id + "/streamKey"); k != "replacement?sig=b%2Bc" {
		t.Fatal("old key retained or signed escapes changed")
	}
	stored, _ := os.ReadFile(filepath.Join(dir, "settings.json"))
	if strings.Contains(string(stored), "public.example") || strings.Contains(string(stored), "replacement") {
		t.Fatal("credential on disk")
	}
	if err = a.DeleteDestination(id); err != nil {
		t.Fatal(err)
	}
	if len(a.Destinations()) != 0 || s.Has(id+"/streamKey") {
		t.Fatal("destination not removed")
	}
}

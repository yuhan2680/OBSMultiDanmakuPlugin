package app

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/config"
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
	profile := s.Profiles().Active
	id, err := a.SaveDestination(profile, s.Revision(), edit)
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
	if _, err = a.SaveDestination(profile, s.Revision(), edit); err != nil {
		t.Fatal(err)
	}
	if k, _ := s.Get(id + "/streamKey"); k != "replacement?sig=b%2Bc" {
		t.Fatal("old key retained or signed escapes changed")
	}
	stored, _ := os.ReadFile(filepath.Join(dir, "settings.json"))
	if strings.Contains(string(stored), "public.example") || strings.Contains(string(stored), "replacement") {
		t.Fatal("credential on disk")
	}
	if err = a.DeleteDestination(profile, s.Revision(), id); err != nil {
		t.Fatal(err)
	}
	if len(a.Destinations()) != 0 || s.Has(id+"/streamKey") {
		t.Fatal("destination not removed")
	}
}

func TestDestinationAtomicSaveAndDelete(t *testing.T) {
	store, err := config.Open(t.TempDir(), false)
	if err != nil {
		t.Fatal(err)
	}
	a := New(store, nil)
	defer a.Close()
	profile := store.Profiles().Active
	initial := DestinationEdit{CustomTarget: config.CustomTarget{Label: "同名目标"}, URL: "rtmps://public.example/live", Key: "old-key", SessionOnly: true}
	id, err := a.SaveDestination(profile, store.Revision(), initial)
	if err != nil {
		t.Fatal(err)
	}
	f := a.Form()
	if len(f.Destinations) != 1 || !f.Destinations[0].HasURL || !f.Destinations[0].HasKey {
		t.Fatal("missing custom target")
	}
	first := f.Destinations[0]
	edit := initial
	edit.ID = id
	edit.URL = ""
	result := make(chan string, 2)
	ready := make(chan struct{})
	for _, secret := range []string{"left-key", "right-key"} {
		go func() {
			copy := edit
			copy.Key = secret
			<-ready
			if _, err := a.SaveDestination(profile, f.Revision, copy); err != nil {
				result <- ""
				return
			}
			result <- secret
		}()
	}
	close(ready)
	left, right := <-result, <-result
	if (left == "") == (right == "") {
		t.Fatal("the same revision must have exactly one winner")
	}
	current := a.Form()
	if current.Revision == f.Revision || first.SecretRevision == "" || current.Destinations[0].SecretRevision == first.SecretRevision {
		t.Fatal("credential replacement undetectable")
	}
	for _, pair := range [][2]string{{profile, f.Revision}, {profile, ""}, {"", current.Revision}, {"other", current.Revision}} {
		p, r := pair[0], pair[1]
		if _, err := a.SaveDestination(p, r, edit); err == nil {
			t.Fatal("stale edit accepted")
		}
		if err := a.DeleteDestination(p, r, id); err == nil {
			t.Fatal("stale delete accepted")
		}
		if _, err := a.probeURL(p, r, id); err == nil {
			t.Fatal("stale probe accepted")
		}
	}
	if key, err := store.Get(id + "/streamKey"); err != nil || key != left+right || store.Revision() != current.Revision {
		t.Fatal("winning credential changed")
	}
	raw, _ := json.Marshal(current)
	if strings.Contains(string(raw), "public.example") || strings.Contains(string(raw), "-key") {
		t.Fatal("secret in console configuration")
	}
	current.Destinations[0].Label = "not writable through general config"
	if err := a.Configure(current); err != nil {
		t.Fatal(err)
	}
	if got := a.Destinations(); len(got) != 1 || got[0].Label != initial.Label {
		t.Fatal("mutated a read-only projection")
	}
	if err := a.DeleteDestination(profile, store.Revision(), id); err != nil {
		t.Fatal(err)
	}
	if len(a.Form().Destinations) != 0 || store.Has(id+"/streamKey") || store.Has(id+"/ingestURL") {
		t.Fatal("deleted entry retained")
	}
}

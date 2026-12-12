package config

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"testing"
)

func TestOAuthIngestOriginSurvivesRestartAndManualReplacement(t *testing.T) {
	root := t.TempDir()
	s, err := Open(root, false)
	if err != nil {
		t.Fatal(err)
	}
	vault := mockVault{}
	s.vault = vault
	if err = s.SaveOAuthIngest(nil, "bilibili", "server", "key", false); err == nil {
		t.Fatal("unexpected OAuth target")
	}
	if err = s.SaveOAuthIngest(nil, "twitch", "fixture-server", "fixture-key", false); err != nil {
		t.Fatal(err)
	}
	old := s.OAuthIngestFields("twitch")
	if !old["ingestURL"] || !old["streamKey"] {
		t.Fatal(old)
	}
	delete(old, "streamKey")
	if err = s.Update(nil, map[string]string{"twitch/streamKey": "reject"}, false); !errors.Is(err, ErrVault) {
		t.Fatal(err)
	}
	if !s.OAuthIngestFields("twitch")["streamKey"] {
		t.Fatal("write rollback changed provenance")
	}
	if err = s.Update(nil, map[string]string{"twitch/ingestURL": "manual", "twitch/token": "fixture-token"}, false); err != nil {
		t.Fatal(err)
	}
	check, err := os.ReadFile(s.path)
	if err != nil || bytes.Contains(check, []byte("fixture-")) || bytes.Contains(check, []byte("manual")) {
		t.Fatal("unexpected setting contents")
	}
	s, err = Open(root, false)
	if err != nil {
		t.Fatal(err)
	}
	s.vault = vault
	after := s.OAuthIngestFields("twitch")
	if len(after) != 1 || !after["streamKey"] {
		t.Fatal(after)
	}
	plain, _ := json.Marshal(s.Settings())
	if bytes.Contains(plain, []byte("oauthIngest")) {
		t.Fatal("origin leaked into portable settings")
	}
	if err = s.Update(nil, map[string]string{"twitch/streamKey": ""}, false); err != nil {
		t.Fatal(err)
	}
	if len(s.OAuthIngestFields("twitch")) != 0 || s.Has("twitch/streamKey") {
		t.Fatal("stale marker")
	}
	if value, err := s.Get("twitch/ingestURL"); err != nil || value != "manual" {
		t.Fatal("manual URL lost")
	}
	if err = s.SaveOAuthIngest(nil, "youtube", "auto", "key", true); err != nil {
		t.Fatal(err)
	}
	if err = s.Update(nil, map[string]string{"youtube/streamKey": "mine"}, true); err != nil {
		t.Fatal(err)
	}
	after = s.OAuthIngestFields("youtube")
	if len(after) != 1 || !after["ingestURL"] {
		t.Fatal("manual key should supersede auto key")
	}
}

func TestRejectBrokenOAuthIngestMarkers(t *testing.T) {
	for _, key := range []string{"twitch/token", "youtube/streamKey", "obs/key"} {
		root := t.TempDir()
		s, err := Open(root, false)
		if err != nil {
			t.Fatal(err)
		}
		s.data.OAuthIngest = map[string]bool{key: true}
		if err := s.write(s.data); err != nil {
			t.Fatal(err)
		}
		if _, err := Open(root, false); err == nil {
			t.Fatal("unexpected marker accepted", key)
		}
	}
}

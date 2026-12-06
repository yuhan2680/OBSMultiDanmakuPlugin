//go:build windows

package config

import (
	"testing"
)

func TestWindowsCredentialRoundTrip(t *testing.T) {
	dir := t.TempDir()
	s, err := Open(dir, false)
	if err != nil {
		t.Fatal(err)
	}
	name := "obs/key"
	value := Random()
	if err := s.Update(nil, map[string]string{name: value}, false); err != nil {
		t.Skip("Windows Credential Manager unavailable for this test user")
	}
	ref := s.data.Refs[name]
	t.Cleanup(func() { _ = s.vault.Delete(Service, ref) })
	reopened, err := Open(dir, false)
	if err != nil {
		t.Fatal(err)
	}
	got, err := reopened.Get(name)
	if err != nil || got != value {
		t.Fatal("Windows vault value did not survive settings reload")
	}
	if err := reopened.Update(nil, map[string]string{name: ""}, false); err != nil {
		t.Fatal(err)
	}
	if _, err := s.vault.Get(Service, ref); err == nil {
		t.Fatal("retired vault record still accessible")
	}
}

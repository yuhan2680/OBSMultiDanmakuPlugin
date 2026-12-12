package config

import (
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

type Profile struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}
type Profiles struct {
	Active string    `json:"active"`
	Items  []Profile `json:"items"`
}

var profileID = regexp.MustCompile(`^[A-Za-z0-9_-]{43}$`)

func profilePath(dir, id string) string {
	if id == "default" {
		return filepath.Join(dir, "settings.json")
	}
	return filepath.Join(dir, "profiles", id+".json")
}
func validName(name string) bool {
	return strings.TrimSpace(name) != "" && len(name) <= 140 && utf8.ValidString(name) && strings.IndexFunc(name, unicode.IsControl) < 0
}
func loadProfiles(dir string) (Profiles, error) {
	p := Profiles{Active: "default", Items: []Profile{{"default", "默认方案"}}}
	b, err := os.ReadFile(filepath.Join(dir, "profiles.json"))
	if errors.Is(err, os.ErrNotExist) {
		return p, nil
	}
	if err != nil {
		return Profiles{}, err
	}
	p = Profiles{}
	bad := errors.New("直播方案目录损坏，请检查 profiles.json")
	if len(b) > 32<<10 || decode(b, &p) != nil || len(p.Items) > 64 {
		return p, bad
	}
	seen := map[string]bool{}
	for _, item := range p.Items {
		if item.ID != "default" && !profileID.MatchString(item.ID) || seen[item.ID] || !validName(item.Name) {
			return p, bad
		}
		seen[item.ID] = true
	}
	if !seen["default"] || !seen[p.Active] {
		return p, bad
	}
	return p, nil
}
func (s *Store) Profiles() Profiles {
	s.mu.Lock()
	defer s.mu.Unlock()
	return Profiles{s.profiles.Active, slices.Clone(s.profiles.Items)}
}

// An imported portable profile carries public preferences only. Newly created
// profiles start disarmed, with fresh empty credential references.
func (s *Store) CreateProfile(name string, portable *Settings) (Profile, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	name = strings.TrimSpace(name)
	if !validName(name) || len(s.profiles.Items) >= 64 {
		return Profile{}, errors.New("方案名称无效或数量已达上限")
	}
	for _, item := range s.profiles.Items {
		if strings.EqualFold(item.Name, name) {
			return Profile{}, errors.New("此方案名称已存在")
		}
	}
	var initial Settings
	if portable == nil {
		if err := decode(defaults, &initial); err != nil {
			return Profile{}, err
		}
	} else {
		initial = *portable
		initial.Targets = slices.Clone(portable.Targets)
		initial.Custom = slices.Clone(portable.Custom)
		initial.Automation = Automation{}
		for i := range initial.Targets {
			initial.Targets[i].Approved = false
			initial.Targets[i].DirectReadApproved = false
			initial.Targets[i].SendEnabled = false
			initial.Targets[i].IngestAccess = false
			initial.Targets[i].AutoLive = false
		}
	}
	if err := initial.Validate(); err != nil {
		return Profile{}, err
	}
	item := Profile{Random(), name}
	path := profilePath(s.root, item.ID)
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return Profile{}, err
	}
	if err := writeJSON(path, file{Settings: initial}); err != nil {
		return Profile{}, err
	}
	next := Profiles{s.profiles.Active, append(slices.Clone(s.profiles.Items), item)}
	if err := writeJSON(filepath.Join(s.root, "profiles.json"), next); err != nil {
		os.Remove(path)
		return Profile{}, err
	}
	s.profiles = next
	return item, nil
}
func (s *Store) Select(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if id == s.profiles.Active {
		return nil
	}
	if !slices.ContainsFunc(s.profiles.Items, func(p Profile) bool { return p.ID == id }) {
		return errors.New("直播方案不存在")
	}
	path := profilePath(s.root, id)
	if _, err := os.Stat(path); err != nil {
		return errors.New("直播方案文件不可读")
	}
	newStore, err := openFile(path, false, s.vault)
	if err != nil {
		return err
	}
	next := s.profiles
	next.Active = id
	if err := writeJSON(filepath.Join(s.root, "profiles.json"), next); err != nil {
		return err
	}
	s.path = path
	s.data = newStore.data
	s.revision = newStore.revision
	s.secretRevision = newStore.secretRevision
	s.profiles = next
	return nil
}

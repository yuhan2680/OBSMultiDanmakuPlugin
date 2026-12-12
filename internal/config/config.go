package config

import (
	"bytes"
	"crypto/rand"
	_ "embed"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/yuhan2680/OBSMultiDanmakuPlugin/internal/rooms"
	"github.com/zalando/go-keyring"
)

//go:embed defaults.json
var defaults []byte

const Service = "OBSMultiDanmakuPlugin"
const UIPort = 17863

var IDs = []string{"youtube", "bilibili", "twitch"}
var ErrVault = errors.New("系统凭据库不可用或凭据过长。可选择仅本次使用后重试")
var ErrMissing = errors.New("请先在设置中填写凭据")

type Target struct {
	ID                 string `json:"id"`
	Label              string `json:"label"`
	Enabled            bool   `json:"enabled"`
	Room               string `json:"room"`
	ClientID           string `json:"clientID"`
	AppID              string `json:"appID"`
	Approved           bool   `json:"approved"`
	DirectReadApproved bool   `json:"directReadApproved,omitempty"`
	RESTFallback       bool   `json:"restFallback,omitempty"`
	Mode               string `json:"mode,omitempty"`
	SendEnabled        bool   `json:"sendEnabled,omitempty"`
	PublicAPIKey       bool   `json:"publicAPIKey,omitempty"`
	AutoLive           bool   `json:"autoLive,omitempty"`
	IngestAccess       bool   `json:"ingestAccess,omitempty"`
}
type CustomTarget struct {
	ID      string `json:"id"`
	Label   string `json:"label"`
	Enabled bool   `json:"enabled"`
}
type Settings struct {
	Extra      map[string]string `json:"extraRooms,omitempty"`
	ExtraModes map[string]string `json:"extraModes,omitempty"`
	Version    int               `json:"version"`
	Port       int               `json:"port"`
	Targets    []Target          `json:"targets"`
	Automation Automation        `json:"automation,omitzero"`
	Custom     []CustomTarget    `json:"custom,omitempty"`
}

// Zero values preserve manual startup for existing installations.
type Automation struct {
	ArmOnLaunch bool `json:"armOnLaunch"`
	ChatOnArm   bool `json:"chatOnArm"`
	ChatOnInput bool `json:"chatOnInput"`
}
type file struct {
	Settings
	Refs    map[string]string `json:"credentialRefs,omitempty"`
	Retired []string          `json:"retiredCredentialRefs,omitempty"`
	// Per-field origin stays with the private profile. Settings imports and
	// edits cannot claim a manual field was obtained through OAuth.
	OAuthIngest map[string]bool `json:"oauthIngest,omitempty"`
}

func (s Settings) ExtraMode(id string) string {
	if mode := s.ExtraModes[id]; mode != "" {
		return mode
	}
	if site, ok := rooms.Lookup(id); ok {
		return site.DefaultMode()
	}
	return ""
}

func (s Settings) Get(id string) Target {
	for _, t := range s.Targets {
		if t.ID == id {
			return t
		}
	}
	return Target{}
}

var simpleID = regexp.MustCompile(`^[a-zA-Z0-9_.:-]{0,256}$`)
var roomID = regexp.MustCompile(`^[a-zA-Z0-9_-]{0,128}$`)
var digits = regexp.MustCompile(`^[0-9]*$`)
var customID = regexp.MustCompile(`^rtmp-[A-Za-z0-9_-]{12}$`)

func IsCustomID(id string) bool { return customID.MatchString(id) }

func (s Settings) Validate() error {
	if s.Version != 1 || s.Port < 1 || s.Port > 65535 || s.Port == UIPort || len(s.Targets) != len(IDs) {
		return errors.New("设置版本、监听端口或目标数量无效")
	}
	for id, mode := range s.ExtraModes {
		if site, ok := rooms.Lookup(id); !ok || s.Extra[id] == "" || !site.Supports(mode) {
			return errors.New("该平台不支持所选聊天协议")
		}
	}
	for id, room := range s.Extra {
		if _, err := rooms.Extra(id, room); err != nil {
			return errors.New("扩展直播间的平台或房间标识无效")
		}
	}
	seen := map[string]bool{}
	if len(s.Custom) > 8 {
		return errors.New("自定义推流目标最多八个")
	}
	for _, t := range s.Custom {
		if !IsCustomID(t.ID) || seen[t.ID] || !validName(t.Label) {
			return errors.New("自定义目标的标识或名称无效")
		}
		seen[t.ID] = true
	}
	for i := range s.Targets {
		t := &s.Targets[i]
		if !slices.Contains(IDs, t.ID) || seen[t.ID] {
			return errors.New("平台标识重复或无效")
		}
		seen[t.ID] = true
		if t.Mode != "" && t.Mode != "official" && !((t.ID == "twitch" && t.Mode == "irc") || ((t.ID == "bilibili" || t.ID == "youtube") && t.Mode == "web")) {
			return errors.New("该平台不支持所选聊天协议")
		}
		if t.ID == "youtube" {
			t.Room = rooms.YouTubeID(t.Room)
		}
		if t.AutoLive && t.ID == "bilibili" && t.Mode == "web" && strings.TrimSpace(t.Room) == "" {
			return errors.New("自动等待哔哩哔哩开播需要直播间号")
		}
		if t.AutoLive && t.ID == "twitch" && t.Mode == "irc" && t.ClientID == "" {
			return errors.New("自动检测 Twitch 开播需要主播 OAuth 授权，访客 IRC 可手动连接")
		}
		if strings.TrimSpace(t.Label) == "" || len(t.Label) > 100 || !simpleID.MatchString(t.ClientID) || !digits.MatchString(t.AppID) || len(t.AppID) > 19 || (!roomID.MatchString(t.Room) && !(t.ID == "youtube" && t.Mode == "web" && rooms.YouTubeChannel(t.Room))) || (t.ID == "bilibili" && !digits.MatchString(t.Room)) {
			return errors.New("请检查平台名称、房间标识和应用 ID")
		}
	}
	return nil
}
func SecretNames(id string) []string {
	names := []string{"ingestURL", "streamKey"}
	if IsCustomID(id) {
		return names
	}
	if site, ok := rooms.Lookup(id); ok && site.Supports("official") {
		return []string{"account", "credential"}
	}
	switch id {
	case "youtube":
		return append(names, "clientSecret", "token", "apiKey")
	case "twitch":
		return append(names, "token")
	case "bilibili":
		return append(names, "accessKey", "accessSecret", "identityCode", "webEndpoint", "webToken", "sessdata", "buvid3")
	}
	return nil
}

func Random() string {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		panic("random source unavailable")
	}
	return base64.RawURLEncoding.EncodeToString(b)
}

type vault interface {
	Set(string, string, string) error
	Get(string, string) (string, error)
	Delete(string, string) error
}
type systemVault struct{}

func (systemVault) Set(s, k, v string) error        { return keyring.Set(s, k, v) }
func (systemVault) Get(s, k string) (string, error) { return keyring.Get(s, k) }
func (systemVault) Delete(s, k string) error        { return keyring.Delete(s, k) }

type Store struct {
	sessionOnly    bool
	mu             sync.Mutex
	revision       string
	secretRevision map[string]string
	root           string
	profiles       Profiles
	data           file
	path           string
	vault          vault
	memory         map[string]string
}

func (s *Store) Directory() string { return s.root }

// Revision is an opaque, process-local configuration generation. Nothing
// about a credential value, the file name or a user's identity is encoded.
func (s *Store) Revision() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.revision
}

// SecretRevision changes even if two successive secrets have the same
// presence and origin flags. It is independent of the credential value.
func (s *Store) SecretRevision(id string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.secretRevision[id]
}

// OpenLiveCheck is deliberately fresh and cannot import a normal instance's
// existing profiles or create system keyring records.
func OpenLiveCheck(root string, port int) (*Store, error) {
	dir, err := os.MkdirTemp(root, "session-")
	if err != nil {
		return nil, err
	}
	s, err := Open(dir, false)
	if err != nil {
		return nil, err
	}
	s.sessionOnly = true
	cfg := s.Settings()
	cfg.Port = port
	if err = s.Update(&cfg, nil, true); err != nil {
		return nil, err
	}
	return s, nil
}
func (s *Store) LiveCheck() bool { return s.sessionOnly }

func Open(dir string, recoverFile bool) (*Store, error) {
	if err := os.MkdirAll(dir, 0700); err != nil {
		return nil, err
	}
	p, err := loadProfiles(dir)
	if err != nil && recoverFile {
		if err := backupFile(filepath.Join(dir, "profiles.json")); err != nil {
			return nil, err
		}
		p, err = loadProfiles(dir)
	}
	if err != nil {
		return nil, err
	}
	path := profilePath(dir, p.Active)
	if p.Active != "default" && !recoverFile {
		if _, err := os.Stat(path); err != nil {
			return nil, errors.New("当前直播方案文件丢失或不可读，请恢复该文件或使用 -recover-settings")
		}
	}
	s, err := openFile(path, recoverFile, systemVault{})
	if err == nil {
		s.root = dir
		s.profiles = p
	}
	return s, err
}
func openFile(path string, recoverFile bool, v vault) (*Store, error) {
	s := &Store{path: path, vault: v, memory: map[string]string{}, revision: Random()}
	b, err := os.ReadFile(s.path)
	newFile := errors.Is(err, os.ErrNotExist)
	if err != nil && !newFile {
		return nil, err
	}
	if !newFile && recoverFile {
		if err = backupFile(s.path); err != nil {
			return nil, err
		}
		newFile = true
	}
	if newFile {
		b = defaults
	}
	if err = decode(b, &s.data); err != nil || s.data.Validate() != nil {
		return nil, errors.New("设置文件损坏或版本不兼容。运行 multistream.exe -recover-settings 备份原文件并恢复默认设置")
	}
	if s.data.Refs == nil {
		s.data.Refs = map[string]string{}
	}
	for k, v := range s.data.Refs {
		if !validKey(k) || !validRef(v) {
			return nil, errors.New("凭据引用无效。可运行 -recover-settings 恢复配置")
		}
	}
	for key, enabled := range s.data.OAuthIngest {
		id, field, _ := strings.Cut(key, "/")
		if !enabled || (id != "twitch" && id != "youtube") || (field != "ingestURL" && field != "streamKey") || s.data.Refs[key] == "" {
			return nil, errors.New("推流凭据来源记录无效。可运行 -recover-settings 恢复配置")
		}
	}
	current := map[string]bool{}
	for _, ref := range s.data.Refs {
		current[ref] = true
	}
	for _, ref := range s.data.Retired {
		if !validRef(ref) || current[ref] {
			return nil, errors.New("设置中的待清理凭据引用无效")
		}
	}
	s.cleanup()
	if newFile {
		if err = s.write(s.data); err != nil {
			return nil, err
		}
	}
	return s, nil
}

func backupFile(path string) error {
	return os.Rename(path, path+"."+time.Now().Format("20060102-150405.0000000")+".bak")
}
func decode(b []byte, v any) error {
	d := json.NewDecoder(bytes.NewReader(b))
	d.DisallowUnknownFields()
	if err := d.Decode(v); err != nil {
		return err
	}
	if d.Decode(new(any)) != io.EOF {
		return errors.New("unexpected trailing data")
	}
	return nil
}
func validKey(k string) bool {
	if k == "obs/key" {
		return true
	}
	id, name, ok := strings.Cut(k, "/")
	return ok && slices.Contains(SecretNames(id), name)
}

var refPattern = regexp.MustCompile(`^(disk|ram)-[a-zA-Z0-9_-]{43}$`)

func validRef(v string) bool { return refPattern.MatchString(v) }

func (s *Store) write(v file) error {
	return writeJSON(s.path, v)
}
func writeJSON(path string, v any) error {
	f, err := os.CreateTemp(filepath.Dir(path), ".settings-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	e := json.NewEncoder(f)
	e.SetIndent("", "  ")
	err = e.Encode(v)
	if err == nil {
		err = f.Sync()
	}
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(f.Name(), path)
}
func (s *Store) Settings() Settings {
	s.mu.Lock()
	defer s.mu.Unlock()
	v := s.data.Settings
	v.Targets = slices.Clone(v.Targets)
	v.Custom = slices.Clone(v.Custom)
	v.Extra = maps.Clone(v.Extra)
	v.ExtraModes = maps.Clone(v.ExtraModes)
	return v
}
func (s *Store) Get(k string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	ref := s.data.Refs[k]
	if ref == "" {
		return "", ErrMissing
	}
	if strings.HasPrefix(ref, "ram-") {
		if v := s.memory[ref]; v != "" {
			return v, nil
		}
		return "", ErrMissing
	}
	v, err := s.vault.Get(Service, ref)
	if errors.Is(err, keyring.ErrNotFound) {
		return "", ErrMissing
	}
	if err != nil {
		return "", ErrVault
	}
	return v, nil
}
func (s *Store) Has(k string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	r := s.data.Refs[k]
	return r != "" && (!strings.HasPrefix(r, "ram-") || s.memory[r] != "")
}
func (s *Store) Temporary(k string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return strings.HasPrefix(s.data.Refs[k], "ram-")
}
func (s *Store) erase(ref string) error {
	if strings.HasPrefix(ref, "ram-") {
		delete(s.memory, ref)
		return nil
	}
	err := s.vault.Delete(Service, ref)
	if errors.Is(err, keyring.ErrNotFound) {
		return nil
	}
	return err
}

// The active settings have already committed. Keep failed deletions in the
// settings file so an unavailable vault cannot desynchronize running targets
// from saved configuration. Deletion is idempotent across process restarts.
func (s *Store) cleanup() {
	if len(s.data.Retired) == 0 {
		return
	}
	var remaining []string
	for _, ref := range s.data.Retired {
		if err := s.erase(ref); err != nil {
			remaining = append(remaining, ref)
		}
	}
	if len(remaining) > 0 {
		slog.Warn("旧凭据仍在系统凭据库中，将在下次保存设置或启动时重试清理")
	}
	if len(remaining) != len(s.data.Retired) {
		s.data.Retired = remaining
		if err := s.write(s.data); err != nil {
			slog.Warn("无法保存凭据清理进度，下次启动将重新检查")
		}
	}
}

// Update writes fresh immutable vault records before atomically replacing the
// file that references them. Failed writes leave the prior configuration usable.
func (s *Store) Update(settings *Settings, changes map[string]string, temporary bool) error {
	return s.update(settings, changes, temporary, false)
}

// SaveOAuthIngest commits both fields with their provenance. A later manual
// edit only replaces the origin of the field actually supplied.
func (s *Store) SaveOAuthIngest(settings *Settings, id, base, key string, temporary bool) error {
	if (id != "youtube" && id != "twitch") || base == "" || key == "" {
		return errors.New("平台返回了无效的推流地址或密钥")
	}
	return s.update(settings, map[string]string{id + "/ingestURL": base, id + "/streamKey": key}, temporary, true)
}

func (s *Store) OAuthIngestFields(id string) map[string]bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	fields := map[string]bool{}
	for _, name := range []string{"ingestURL", "streamKey"} {
		if s.data.OAuthIngest[id+"/"+name] {
			fields[name] = true
		}
	}
	return fields
}

func (s *Store) update(settings *Settings, changes map[string]string, temporary, fromOAuth bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	temporary = temporary || s.sessionOnly
	next := s.data
	if settings != nil {
		next.Settings = *settings
		if err := next.Validate(); err != nil {
			return err
		}
	}
	next.Refs = make(map[string]string, len(s.data.Refs))
	next.OAuthIngest = maps.Clone(s.data.OAuthIngest)
	if fromOAuth && next.OAuthIngest == nil {
		next.OAuthIngest = make(map[string]bool)
	}
	for k, v := range s.data.Refs {
		next.Refs[k] = v
	}
	var created, old []string
	for k, v := range changes {
		if !validKey(k) || len(v) > 32768 {
			return errors.New("无效的凭据字段或长度")
		}
	}
	rollback := func() {
		for _, r := range created {
			_ = s.erase(r)
		}
	}
	for k, v := range changes {
		if r := next.Refs[k]; r != "" {
			old = append(old, r)
		}
		if fromOAuth {
			next.OAuthIngest[k] = true
		} else {
			delete(next.OAuthIngest, k)
		}
		if v == "" {
			delete(next.Refs, k)
			continue
		}
		ref := "disk-" + Random()
		if temporary {
			ref = "ram-" + Random()
			s.memory[ref] = v
		} else if err := s.vault.Set(Service, ref, v); err != nil {
			rollback()
			return ErrVault
		}
		created = append(created, ref)
		next.Refs[k] = ref
	}
	next.Retired = append(slices.Clone(next.Retired), old...)
	if err := s.write(next); err != nil {
		rollback()
		return errors.New("无法保存本机设置，请检查目录权限")
	}
	s.data = next
	// A token refresh does not change what the operator can edit. Grants
	// pass settings, unlike routine rotation of an existing access token.
	generation := ""
	if settings != nil {
		generation = Random()
	}
	for field, value := range changes {
		if settings == nil && strings.HasSuffix(field, "/token") && value != "" {
			continue
		}
		if generation == "" {
			generation = Random()
		}
		if s.secretRevision == nil {
			s.secretRevision = make(map[string]string)
		}
		id, _, _ := strings.Cut(field, "/")
		s.secretRevision[id] = generation
	}
	if generation != "" {
		s.revision = generation
	}
	s.cleanup()
	return nil
}

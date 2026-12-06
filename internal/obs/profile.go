package obs

import (
	"bytes"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

type ProfileInfo struct {
	Name string `json:"name"`
	ID   string `json:"id"`
}
type localProfile struct {
	ProfileInfo
	dir     string
	service []byte
}

var (
	profileLock sync.Mutex
	profileSalt = rand.Text()
	errProfile  = errors.New("无法确认标准目录中的当前 OBS 配置文件，请使用 WebSocket 或 OBS 手动设置")
	errChanged  = errors.New("OBS 配置文件已更改，请重新预览后确认写入")
	errRunning  = errors.New("请彻底退出 OBS 后再使用配置文件向导")
)

func readFile(root *os.Root, name string) ([]byte, error) {
	info, err := root.Lstat(name)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, errProfile
	}
	f, err := root.Open(name)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	const size = 256 << 10
	b, err := io.ReadAll(io.LimitReader(f, size+1))
	if err != nil || len(b) > size {
		return nil, errProfile
	}
	return b, nil
}

func iniValue(b []byte, section, key string) string {
	active := false
	value := ""
	for line := range strings.SplitSeq(strings.TrimPrefix(string(b), "\ufeff"), "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "[") {
			active = line == "["+section+"]"
			continue
		}
		if active {
			k, v, ok := strings.Cut(line, "=")
			if ok && strings.TrimSpace(k) == key {
				value = strings.TrimSpace(v)
			}
		}
	}
	return value
}
func openProfiles() (*os.Root, error) {
	configDir, err := os.UserConfigDir()
	if err != nil {
		return nil, errProfile
	}
	r, err := os.OpenRoot(filepath.Join(configDir, "obs-studio"))
	if err != nil {
		return nil, errProfile
	}
	return r, nil
}
func selectedProfile(root *os.Root) (localProfile, error) {
	p := localProfile{}
	g, err := readFile(root, "global.ini")
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return p, errProfile
	}
	// OBS versions that support relocated storage record it in global.ini.
	// Do not act on an obsolete profile left behind in the default tree.
	for _, k := range []string{"Configuration", "Profiles"} {
		loc := iniValue(g, "Locations", k)
		if loc != "" && !strings.EqualFold(filepath.Clean(loc), filepath.Dir(root.Name())) {
			return p, errProfile
		}
	}
	selected, err := readFile(root, "user.ini")
	if errors.Is(err, fs.ErrNotExist) {
		selected = g
	} else if err != nil {
		return p, errProfile
	}
	id := iniValue(selected, "Basic", "ProfileDir")
	if !filepath.IsLocal(id) || filepath.Base(id) != id || strings.ContainsAny(id, "/\\:") || id == "." {
		return p, errProfile
	}
	p.dir = filepath.Join("basic", "profiles", id)
	for _, name := range []string{"basic", filepath.Join("basic", "profiles"), p.dir} {
		info, err := root.Lstat(name)
		if err != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
			return p, errProfile
		}
	}
	b, err := readFile(root, filepath.Join(p.dir, "basic.ini"))
	if err != nil {
		return p, errProfile
	}
	p.Name = iniValue(b, "General", "Name")
	if p.Name == "" || len(p.Name) > 256 {
		return p, errProfile
	}
	if active := iniValue(selected, "Basic", "Profile"); active != "" && active != p.Name {
		return p, errProfile
	}
	return p, nil
}
func inspectLocal(root *os.Root) (localProfile, error) {
	p, err := selectedProfile(root)
	if err != nil {
		return p, err
	}
	p.service, err = readFile(root, filepath.Join(p.dir, "service.json"))
	if errors.Is(err, fs.ErrNotExist) {
		p.service = nil
	} else if err != nil {
		return p, errProfile
	}
	if p.service != nil {
		var prior map[string]json.RawMessage
		if json.Unmarshal(p.service, &prior) != nil || prior == nil {
			return p, errors.New("OBS 的 service.json 损坏，已保留原文件")
		}
	}
	hash := hmac.New(sha256.New, []byte(profileSalt))
	hash.Write([]byte(p.dir + "\x00" + p.Name + "\x00"))
	hash.Write(p.service)
	p.ID = hex.EncodeToString(hash.Sum(nil))
	return p, nil
}
func CurrentProfile() (ProfileInfo, error) {
	if err := requireOBSClosed(); err != nil {
		return ProfileInfo{}, err
	}
	root, err := openProfiles()
	if err != nil {
		return ProfileInfo{}, err
	}
	defer root.Close()
	p, err := inspectLocal(root)
	return p.ProfileInfo, err
}

// ConfigureProfile accepts only an opaque ID obtained from CurrentProfile.
// The caller prompts for confirmation. No user-supplied path is accepted.
func ConfigureProfile(expectedID string, port int, key string) (string, error) {
	profileLock.Lock()
	defer profileLock.Unlock()
	if err := requireOBSClosed(); err != nil {
		return "", err
	}
	root, err := openProfiles()
	if err != nil {
		return "", err
	}
	defer root.Close()
	return writeProfile(root, expectedID, port, key, requireOBSClosed)
}
func writeProfile(root *os.Root, id string, port int, key string, closed func() error) (string, error) {
	settings, err := serviceSettings(port, key)
	if err != nil {
		return "", err
	}
	p, err := inspectLocal(root)
	if err != nil {
		return "", err
	}
	if id != p.ID {
		return "", errChanged
	}
	service := map[string]json.RawMessage{}
	if p.service != nil {
		if err = json.Unmarshal(p.service, &service); err != nil {
			return "", errProfile
		}
	}
	service["type"] = json.RawMessage(`"rtmp_custom"`)
	service["settings"], err = json.Marshal(settings)
	if err != nil {
		return "", errProfile
	}
	b, err := json.MarshalIndent(service, "", "  ")
	if err != nil {
		return "", errProfile
	}
	profileDir, err := root.OpenRoot(p.dir)
	if err != nil {
		return "", errProfile
	}
	defer profileDir.Close()
	// Never clobber an earlier backup. Original credential-bearing bytes stay
	// in the same user's OBS profile and are never returned to the caller.
	var backup string
	suffix := rand.Text()
	if p.service != nil {
		backup = "service.multistream-" + suffix + ".bak"
		if err = writeNew(profileDir, backup, p.service); err != nil {
			return "", errors.New("无法备份 OBS 推流设置，原文件已保留")
		}
	}
	tmp := ".service-" + suffix + ".tmp"
	if err = writeNew(profileDir, tmp, append(b, '\n')); err != nil {
		return backup, errors.New("无法创建 OBS 临时配置文件")
	}
	defer profileDir.Remove(tmp)
	// Recheck selection, bytes and running process immediately before commit.
	latest, err := inspectLocal(root)
	if err != nil || latest.ID != p.ID || !bytes.Equal(latest.service, p.service) {
		return backup, errChanged
	}
	if err = closed(); err != nil {
		return backup, err
	}
	if err = profileDir.Rename(tmp, "service.json"); err != nil {
		return backup, errors.New("替换 OBS 推流设置失败，请检查配置文件是否被占用")
	}
	return backup, nil
}
func writeNew(root *os.Root, name string, data []byte) error {
	f, err := root.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	_, err = f.Write(data)
	if err == nil {
		err = f.Sync()
	}
	end := f.Close()
	if err == nil {
		err = end
	}
	if err != nil {
		_ = root.Remove(name)
	}
	return err
}

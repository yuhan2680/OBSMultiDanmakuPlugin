//go:build linux || darwin

package desktop

import (
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"sync"
	"syscall"
)

// Keep socket paths short even for deeply nested profile directories. Check
// the actual directory owner and mode before touching any old socket.
func socketPath(dir string, create bool) (string, error) {
	base := filepath.Join(os.TempDir(), fmt.Sprintf("multistream-%d", os.Getuid()))
	socketName := profileID(filepath.Clean(dir)) + ".sock"
	// Darwin's sockaddr_un allows 104 bytes including the terminator.
	if len(filepath.Join(base, socketName)) >= 104 {
		base = filepath.Join("/tmp", filepath.Base(base))
	}
	if create {
		if err := os.Mkdir(base, 0700); err != nil && !errors.Is(err, os.ErrExist) {
			return "", err
		}
	}
	info, err := os.Lstat(base)
	if err != nil {
		return "", err
	}
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok || !info.IsDir() || info.Mode().Perm() != 0700 || int(stat.Uid) != os.Getuid() {
		return "", errors.New("单实例通知目录需要当前用户独占权限")
	}
	return filepath.Join(base, socketName), nil
}
func Activate(dir string) bool {
	path, err := socketPath(dir, false)
	if err != nil {
		return false
	}
	c, err := net.DialUnix("unixgram", nil, &net.UnixAddr{Name: path, Net: "unixgram"})
	if err != nil {
		return false
	}
	defer c.Close()
	_, err = c.Write([]byte("open"))
	return err == nil
}
func ListenActivation(dir string) (<-chan struct{}, func(), error) {
	path, err := socketPath(dir, true)
	if err != nil {
		return nil, nil, err
	}
	// The main process already owns the exclusive loopback console listener.
	if info, err := os.Lstat(path); err == nil {
		if info.Mode()&os.ModeSocket == 0 {
			return nil, nil, errors.New("单实例通知路径已被其他文件占用")
		}
		if err = os.Remove(path); err != nil {
			return nil, nil, err
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return nil, nil, err
	}
	c, err := net.ListenUnixgram("unixgram", &net.UnixAddr{Name: path, Net: "unixgram"})
	if err != nil {
		return nil, nil, err
	}
	identity, err := os.Lstat(path)
	if err != nil {
		c.Close()
		return nil, nil, err
	}
	ch := make(chan struct{}, 1)
	done := make(chan struct{})
	go func() {
		defer close(done)
		defer close(ch)
		var data [16]byte
		for {
			n, _, err := c.ReadFromUnix(data[:])
			if err != nil {
				return
			}
			if string(data[:n]) == "open" {
				select {
				case ch <- struct{}{}:
				default:
				}
			}
		}
	}()
	return ch, sync.OnceFunc(func() {
		c.Close()
		<-done
		if current, err := os.Lstat(path); err == nil && os.SameFile(identity, current) {
			os.Remove(path)
		}
	}), nil
}

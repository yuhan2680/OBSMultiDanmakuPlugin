package desktop

import (
	"errors"
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
	"os"
	"path/filepath"
	"unicode/utf16"
)

func startupCommand(path string) (string, error) {
	if !filepath.IsAbs(path) {
		return "", errors.New("启动程序路径必须是绝对路径")
	}
	command := windows.ComposeCommandLine([]string{path, "-minimized"})
	if len(utf16.Encode([]rune(command))) >= 260 {
		return "", errStartupLength
	}
	return command, nil
}
func StartupEnabled() (bool, error) {
	k, err := registry.OpenKey(registry.CURRENT_USER, startupKey, registry.QUERY_VALUE)
	if errors.Is(err, registry.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	defer k.Close()
	_, _, err = k.GetStringValue(startupValue)
	if errors.Is(err, registry.ErrNotExist) {
		return false, nil
	}
	return err == nil, err
}
func SetStartup(enable bool) error {
	var k registry.Key
	var err error
	if enable {
		path, err := os.Executable()
		if err != nil {
			return err
		}
		command, err := startupCommand(path)
		if err != nil {
			return err
		}
		k, _, err = registry.CreateKey(registry.CURRENT_USER, startupKey, registry.SET_VALUE)
		if err != nil {
			return err
		}
		defer k.Close()
		return k.SetStringValue(startupValue, command)
	}
	k, err = registry.OpenKey(registry.CURRENT_USER, startupKey, registry.SET_VALUE)
	if errors.Is(err, registry.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	defer k.Close()
	if err = k.DeleteValue(startupValue); errors.Is(err, registry.ErrNotExist) {
		return nil
	}
	return err
}

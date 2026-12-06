//go:build !windows

package desktop

type Tray struct{ Commands <-chan Command }

func StartTray() (*Tray, error)     { return nil, ErrUnavailable }
func (*Tray) Close()                {}
func (*Tray) NotifyError(string)    {}
func HideOwnConsole()               {}
func StartupEnabled() (bool, error) { return false, ErrUnavailable }
func SetStartup(bool) error         { return ErrUnavailable }

//go:build !windows && !linux && !darwin

package desktop

func Activate(string) bool                                     { return false }
func ListenActivation(string) (<-chan struct{}, func(), error) { return nil, nil, ErrUnavailable }

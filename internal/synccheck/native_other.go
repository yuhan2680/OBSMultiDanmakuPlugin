//go:build !windows

package synccheck

import "context"

func localVolume(path string) bool { return true }

func decodeNative(ctx context.Context, path string, v, a *track) error {
	return decodeFFmpeg(ctx, path, v, a)
}

//go:build !windows

package media

func newPlatformBackend() Backend { return nopBackend{} }

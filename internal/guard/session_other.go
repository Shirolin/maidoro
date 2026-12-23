//go:build !windows

package guard

// SessionLocked is a no-op on non-Windows platforms.
func SessionLocked() bool { return false }

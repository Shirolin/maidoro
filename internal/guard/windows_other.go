//go:build !windows

package guard

type noopProvider struct{}

// NewPlatformProvider returns a no-op provider on non-Windows platforms.
func NewPlatformProvider() WindowProvider {
	return noopProvider{}
}

func (noopProvider) Foreground() (WindowInfo, error) { return WindowInfo{}, nil }
func (noopProvider) ForegroundSnapshot() (ForegroundSnapshot, error) {
	return ForegroundSnapshot{}, nil
}
func (noopProvider) ListVisible() ([]WindowInfo, error) { return []WindowInfo{}, nil }

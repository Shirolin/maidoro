//go:build !windows

package cli

// AttachParentConsole is a no-op outside Windows.
func AttachParentConsole() {}

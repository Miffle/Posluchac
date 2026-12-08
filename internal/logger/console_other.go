//go:build !windows

package logger

// AttachParentConsole is a no-op on non-Windows platforms where stdout is already connected.
func AttachParentConsole() {}

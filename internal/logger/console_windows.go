//go:build windows

package logger

import (
	"os"
	"syscall"
)

const attachParentProcess = ^uintptr(0) // (DWORD)-1

// AttachParentConsole attaches a Windows GUI process to its parent terminal console
// when launched with --dev, redirecting stdout/stderr so logs print in the console.
func AttachParentConsole() {
	k32 := syscall.NewLazyDLL("kernel32.dll")
	attach := k32.NewProc("AttachConsole")
	r1, _, _ := attach.Call(attachParentProcess)
	if r1 == 0 {
		return
	}
	if f, err := os.OpenFile("CONOUT$", os.O_WRONLY, 0); err == nil {
		os.Stdout = f
		os.Stderr = f
	}
}

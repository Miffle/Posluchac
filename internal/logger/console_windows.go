//go:build windows

package logger

import (
	"os"
	"syscall"
)

const (
	attachParentProcess = ^uintptr(0) // (DWORD)-1
	utf8CodePage        = 65001
)

// AttachParentConsole attaches a Windows GUI process to its parent terminal console
// when launched with --dev, sets UTF-8 console code page, and redirects stdout/stderr.
func AttachParentConsole() {
	k32 := syscall.NewLazyDLL("kernel32.dll")
	attach := k32.NewProc("AttachConsole")
	r1, _, _ := attach.Call(attachParentProcess)
	if r1 == 0 {
		return
	}
	setOutCP := k32.NewProc("SetConsoleOutputCP")
	setInCP := k32.NewProc("SetConsoleCP")
	_, _, _ = setOutCP.Call(utf8CodePage)
	_, _, _ = setInCP.Call(utf8CodePage)

	if f, err := os.OpenFile("CONOUT$", os.O_WRONLY, 0); err == nil {
		os.Stdout = f
		os.Stderr = f
	}
}

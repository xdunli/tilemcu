//go:build windows

package main

import (
	"log"
	"os"
	"syscall"
)

const (
	attachParentProcess = ^uintptr(0)
	invalidHandleValue  = ^uintptr(0)
	// GetStdHandle/SetStdHandle DWORD constants (STD_INPUT/OUTPUT/ERROR_HANDLE
	// are -10/-11/-12 in the Windows SDK).
	stdInputHandle  = uintptr(0xFFFFFFF6)
	stdOutputHandle = uintptr(0xFFFFFFF5)
	stdErrorHandle  = uintptr(0xFFFFFFF4)
)

var (
	kernel32DLL          = syscall.NewLazyDLL("kernel32.dll")
	procAttachConsole    = kernel32DLL.NewProc("AttachConsole")
	procGetConsoleWindow = kernel32DLL.NewProc("GetConsoleWindow")
	procSetStdHandle     = kernel32DLL.NewProc("SetStdHandle")
)

func validStdHandle(h uintptr) bool {
	return h != 0 && h != invalidHandleValue
}

// ensureConsoleStream reopens a standard stream on the attached console only
// when the GUI-subsystem binary did not inherit a usable handle (or a redirected
// pipe/file) for it.
func ensureConsoleStream(cur *os.File, name string, flag int, stdID uintptr, dst **os.File) {
	if cur != nil && validStdHandle(cur.Fd()) {
		return
	}
	f, err := os.OpenFile(name, flag, 0)
	if err != nil {
		return
	}
	*dst = f
	procSetStdHandle.Call(stdID, f.Fd())
}

// prepareCLIConsole gives CLI/headless invocations working stdio on Windows.
// tilemcu.exe is linked as a GUI-subsystem binary (-H=windowsgui) so launching
// the desktop app never allocates or flashes a console window at all. When a
// CLI command is run from an existing cmd/PowerShell terminal, attach to that
// parent console and wire up the standard streams; redirected stdout/stderr
// handles inherited from the parent are kept as-is.
func prepareCLIConsole() {
	attached := false
	if hwnd, _, _ := procGetConsoleWindow.Call(); hwnd != 0 {
		attached = true
	} else if ok, _, _ := procAttachConsole.Call(attachParentProcess); ok != 0 {
		attached = true
	}
	if attached {
		ensureConsoleStream(os.Stdin, "CONIN$", os.O_RDONLY, stdInputHandle, &os.Stdin)
		ensureConsoleStream(os.Stdout, "CONOUT$", os.O_WRONLY, stdOutputHandle, &os.Stdout)
		ensureConsoleStream(os.Stderr, "CONOUT$", os.O_WRONLY, stdErrorHandle, &os.Stderr)
	}
	log.SetOutput(os.Stderr)
}

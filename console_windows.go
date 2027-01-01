//go:build windows

package main

import (
	"os"
	"os/exec"
	"syscall"
	"unsafe"
)

const (
	swHide                = 0
	detachedProcess       = 0x00000008
	createNewProcessGroup = 0x00000200
)

var (
	kernel32DLL               = syscall.NewLazyDLL("kernel32.dll")
	user32DLL                 = syscall.NewLazyDLL("user32.dll")
	procGetConsoleWindow      = kernel32DLL.NewProc("GetConsoleWindow")
	procGetConsoleProcessList = kernel32DLL.NewProc("GetConsoleProcessList")
	procFreeConsole           = kernel32DLL.NewProc("FreeConsole")
	procShowWindow            = user32DLL.NewProc("ShowWindow")
)

// consoleProcessCount reports how many processes share this process's console.
// 0 means detached/no console, 1 means Windows created a console only for this
// process (double-click in Explorer, shortcut or Start-Process), and >1 means
// we were started from an existing terminal such as cmd.exe or PowerShell.
func consoleProcessCount() int {
	var pids [64]uint32
	n, _, _ := procGetConsoleProcessList.Call(
		uintptr(unsafe.Pointer(&pids[0])),
		uintptr(len(pids)),
	)
	return int(n)
}

func hideAndDetachOwnConsole() {
	if hwnd, _, _ := procGetConsoleWindow.Call(); hwnd != 0 {
		procShowWindow.Call(hwnd, swHide)
	}
	procFreeConsole.Call()
}

// hideConsoleForGUILaunch runs before argument dispatch so a plain double-click
// (no arguments) hides the console created for this console-subsystem binary as
// early as possible and lets the desktop window take over.
func hideConsoleForGUILaunch() {
	if len(os.Args) <= 1 && consoleProcessCount() == 1 {
		hideAndDetachOwnConsole()
	}
}

// hideConsoleForHeadlessLaunch hides the console Windows created when the
// headless web server is started directly (for example via Start-Process),
// matching the old windowless experience; when run from an existing terminal,
// that terminal and its log output stay untouched.
func hideConsoleForHeadlessLaunch() {
	if consoleProcessCount() == 1 {
		hideAndDetachOwnConsole()
	}
}

// prepareGUIConsole hands off to the desktop UI after CLI/headless dispatch.
// When launched from an existing terminal, the GUI is re-launched as a detached
// process so the shell returns immediately and no extra console window lingers.
// Standalone launches simply hide/detach their temporary console. It returns
// true when the caller should exit because a detached GUI child was started.
func prepareGUIConsole() bool {
	count := consoleProcessCount()
	if count > 1 {
		return relaunchDetachedGUI()
	}
	if count == 1 {
		hideAndDetachOwnConsole()
	}
	return false
}

func relaunchDetachedGUI() bool {
	exe, err := os.Executable()
	if err != nil || exe == "" {
		exe = os.Args[0]
	}
	cmd := exec.Command(exe, os.Args[1:]...)
	cmd.Env = os.Environ()
	cmd.SysProcAttr = &syscall.SysProcAttr{
		CreationFlags: detachedProcess | createNewProcessGroup,
		HideWindow:    true,
	}
	if err := cmd.Start(); err != nil {
		return false
	}
	_ = cmd.Process.Release()
	return true
}

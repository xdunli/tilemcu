package app

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime/debug"
	"time"
)

// safelyRun keeps an unexpected panic in a UI callback or an AI completion
// from terminating the whole desktop app. The stack goes to the app's
// crash.log for diagnosis, while the user gets a plain-language notice and a
// fresh frame they can keep working from.
func (a *App) safelyRun(scope string, fn func()) {
	defer func() {
		if r := recover(); r != nil {
			a.recordRecoveredPanic(scope, r)
			a.status = "操作遇到异常，已恢复界面；当前工程内容仍在，请撤销或重试。"
			a.toast("操作遇到异常，已恢复界面；请撤销或重试")
			a.redraw()
		}
	}()
	fn()
}

func (a *App) recordRecoveredPanic(scope string, recovered any) {
	if isBrowserRuntime() {
		return
	}
	stack := string(debug.Stack())
	dir := filepath.Join(tileMCUConfigDir(), "logs")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return
	}
	f, err := os.OpenFile(filepath.Join(dir, "crash.log"), os.O_WRONLY|os.O_CREATE|os.O_APPEND, 0o644)
	if err != nil {
		return
	}
	defer f.Close()
	fmt.Fprintf(f, "recovered panic (%s) at %s: %v\n%s\n",
		scope, time.Now().Format(time.RFC3339), recovered, stack)
	a.reportCloudDiagnosticAsync("crash", fmt.Sprintf("recovered panic (%s): %v", scope, recovered), stack)
}

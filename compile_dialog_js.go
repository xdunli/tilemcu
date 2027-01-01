//go:build js

package main

import "github.com/egoist/mygo/ui"

// Browser builds cannot launch local toolchains, so the desktop compile dialog
// and diagnostics UI stay out of the main WASM bundle. Keep only the entry
// points referenced by the shared toolbar/command code.
func (a *App) startCompile() {
	if a.dialogBusy {
		return
	}
	a.openBrowserUnsupportedDialog(browserUnsupportedCompile)
}

func (a *App) compileDialog(c *ui.Context, p palette) {}

//go:build js

package main

import "github.com/egoist/mygo/ui"

// Browser builds cannot invoke local flashing tools, so the desktop flash
// dialog UI is excluded from the main WASM bundle; keep the shared entry
// points as small stubs.
func (a *App) openFlashDialog() {
	if a.dialogBusy {
		return
	}
	a.openBrowserUnsupportedDialog(browserUnsupportedFlash)
}

func (a *App) flashDialog(c *ui.Context, p palette) {}

func (a *App) runFlash() {}

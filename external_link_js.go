//go:build js

package main

import "syscall/js"

// openExternalURL opens url in a new browser tab. It must be called directly
// from a click handler so the browser keeps the user gesture and does not
// block the new tab as a popup.
func openExternalURL(url string) bool {
	open := js.Global().Get("open")
	if open.Type() != js.TypeFunction {
		return false
	}
	// Call through the global object so the browser keeps window as the
	// receiver; invoking a detached window.open can throw Illegal invocation.
	result := js.Global().Call("open", url, "_blank")
	return result.Type() == js.TypeObject && !result.IsNull()
}

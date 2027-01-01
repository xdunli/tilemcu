//go:build !js

package app

// openExternalURL is only used by browser-only UI; the desktop build never
// reaches it because its callers only run in the web runtime.
func openExternalURL(url string) bool {
	return false
}

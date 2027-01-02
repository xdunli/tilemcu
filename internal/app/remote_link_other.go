//go:build !js

package app

// openRemoteExternalURL opens a cloud-controlled link in the system browser.
func openRemoteExternalURL(raw string) bool {
	u := normalizeRemoteExternalURL(raw)
	if u == "" {
		return false
	}
	openBrowser(u)
	return true
}

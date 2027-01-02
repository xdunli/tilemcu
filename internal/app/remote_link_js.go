//go:build js

package app

// openRemoteExternalURL opens a cloud-controlled link (download page, QQ group,
// about links) in a new browser tab. It must be called directly from a click
// handler so the browser keeps the user gesture.
func openRemoteExternalURL(raw string) bool {
	u := normalizeRemoteExternalURL(raw)
	if u == "" {
		return false
	}
	return openExternalURL(u)
}

//go:build !js

package main

// browserReplaceLocation is a no-op on desktop builds; share links are handled
// by the web build (go.tilemcu.com).
func browserReplaceLocation(rawURL string) {}

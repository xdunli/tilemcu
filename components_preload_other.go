//go:build !js

package main

// preloadedComponentsOverride is a no-op on native builds; buildComponents
// uses the native catalog builders directly there (see components.go).
func preloadedComponentsOverride() []ComponentSpec { return nil }

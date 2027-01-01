//go:build js

package app

// The browser uses the embedded SVG brand logo; the 168KB PNG fallback stays
// out of tilemcu.wasm and the JS page already ships icon.png as a static file.
var iconPNG []byte

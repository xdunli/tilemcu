//go:build js

package main

import (
	"golang.org/x/image/font"
	"golang.org/x/image/font/basicfont"
)

// Browsers cannot read local system font files, so keep the basic bitmap face
// and leave the OpenType/sfnt rasterizer out of the main WASM module.
func loadOLEDSystemFace(size int) font.Face {
	return basicfont.Face7x13
}
package ui

import myui "github.com/egoist/mygo/ui"

// loadingSpinner returns a real animated loading indicator built on mygo's
// Spinner widget. Spinner paints the next spoke from Painter.After, which asks
// the runtime for another frame, so it keeps rotating without an app-level
// ticker and works in both the desktop window and the WASM web build.
func LoadingSpinner(c *myui.Context, color myui.Color, size float32, label string) myui.Element {
	if label == "" {
		label = "加载中"
	}
	if size <= 0 {
		size = 14
	}
	return myui.Spinner(c).Label(label).TextColor(color).Size(size, size).Shrink(0)
}

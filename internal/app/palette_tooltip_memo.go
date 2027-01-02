package app

import "sync"

// paletteTooltipCache memoizes the constant hover hint suffix for palette
// rows. The palette rebuilds every frame and builds dozens of rows each time;
// concatenating label + "\n点击添加或拖到画布" per row was allocating on every
// frame even while the pointer was nowhere near the sidebar.
var paletteTooltipCache sync.Map

func paletteItemTooltip(label string) string {
	if v, ok := paletteTooltipCache.Load(label); ok {
		if s, ok := v.(string); ok {
			return s
		}
	}
	s := label + "\n点击添加或拖到画布"
	paletteTooltipCache.Store(label, s)
	return s
}

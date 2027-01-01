package app

import (
	myui "github.com/egoist/mygo/ui"

	appui "tilemcu/internal/ui"
)

// Compatibility layer for the shared UI theme/motion primitives in
// internal/ui. Palette fields and font constants are aliased so existing UI
// code keeps its historical names.

type palette = appui.Palette

const (
	uiFont   = appui.UIFont
	monoFont = appui.MonoFont
)

func darkPalette() palette  { return appui.DarkPalette() }
func lightPalette() palette { return appui.LightPalette() }

func alphaColor(c myui.Color, a float32) myui.Color { return appui.AlphaColor(c, a) }

func categoryColor(cat string, p palette) myui.Color {
	return resolveColorKey(cat, p)
}

func loadingSpinner(c *myui.Context, color myui.Color, size float32, label string) myui.Element {
	return appui.LoadingSpinner(c, color, size, label)
}

const (
	motionFast = appui.MotionFast
	motionBase = appui.MotionBase
)

var (
	pressSpring   = appui.PressSpring
	chevronSpring = appui.ChevronSpring
	dialogSpring  = appui.DialogSpring
)

func colorsOnly(e myui.Element) myui.Element { return appui.ColorsOnly(e) }

func pressState(e myui.Element, pressed bool, depth float32) myui.Element {
	return appui.PressState(e, pressed, depth)
}

func paneTransition() myui.ElementTransition { return appui.PaneTransition() }

func motionPane(c *myui.Context, key any, build func()) { appui.MotionPane(c, key, build) }

func statusContentTransition() myui.ContentTransition { return appui.StatusContentTransition() }

func numberContentTransition() myui.ContentTransition { return appui.NumberContentTransition() }

func dialogEnter(c *myui.Context, e myui.Element) myui.Element { return appui.DialogEnter(c, e) }

func isDialogMotionSuspended() bool   { return appui.DialogMotionSuspended() }
func setDialogMotionSuspended(v bool) { appui.SetDialogMotionSuspended(v) }

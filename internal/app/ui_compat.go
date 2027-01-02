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

func pressHoverState(e myui.Element, pressed, hovered bool, depth float32) myui.Element {
	return appui.PressHoverState(e, pressed, hovered, depth)
}

func paneTransition() myui.ElementTransition { return appui.PaneTransition() }

func sidebarTransition(left bool) myui.ElementTransition { return appui.SidebarTransition(left) }

func motionPane(c *myui.Context, key any, build func()) { appui.MotionPane(c, key, build) }

func statusContentTransition() myui.ContentTransition { return appui.StatusContentTransition() }

func numberContentTransition() myui.ContentTransition { return appui.NumberContentTransition() }

func dialogEnter(c *myui.Context, e myui.Element) myui.Element { return appui.DialogEnter(c, e) }

// dialogBase wraps ui.DialogBase so every dialog shares the same dim backdrop
// opacity and ease-in, while the card plays its spring rise. Individual
// dialogs keep their own layout and sizing but no longer drift on tint.
func dialogBase(c *myui.Context, open *bool, build func(backdrop, panel myui.Element)) {
	myui.DialogBase(c, open, func(backdrop, panel myui.Element) {
		build(backdrop, panel)
		// 统一遮罩颜色；遮罩本身不做整屏淡入。底层 group opacity 会把整张
		// 弹窗及全屏遮罩放进离屏图层逐帧重绘，高分辨率下代价远高于卡片动画。
		// 动画由弹窗卡片承担，遮罩直接出现，视觉上依然干净利落。
		backdrop.Background(myui.RGBA(0, 0, 0, 0.52))
		// 把弹窗内容缓存为一张图层：进场弹簧/缩放时只移动位图，不逐帧重新
		// 排版绘制内部的文字、卡片、阴影与输入框。内容或尺寸变化时缓存会
		// 自动失效并重绘一次。大型选择器已主动关闭动效，不再额外建立大位图。
		if !isDialogMotionSuspended() {
			panel.Cache()
		}
	})
}

func isDialogMotionSuspended() bool   { return appui.DialogMotionSuspended() }
func setDialogMotionSuspended(v bool) { appui.SetDialogMotionSuspended(v) }

// showBrandLockup is the single rule for showing the TileMCU logo lockup in
// page headers: native desktop windows already carry the brand in the custom
// title bar, web desktop has no title bar so it shows the lockup, and all
// mobile layouts hide it to save horizontal space.
func showBrandLockup(winW float32) bool {
	return isBrowserRuntime() && !isMobileLayoutWidth(winW)
}

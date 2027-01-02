package app

import (
	"fmt"
	"runtime"
	"sync"

	"github.com/egoist/mygo/ui"
)

const windowTitleBarHeight = 34

var (
	windowGlyphOnce    sync.Once
	windowGlyphMin     *ui.SVG
	windowGlyphMax     *ui.SVG
	windowGlyphRestore *ui.SVG
)

func loadWindowGlyphs() {
	windowGlyphOnce.Do(func() {
		parse := func(body string) *ui.SVG {
			svg := fmt.Sprintf(`<svg viewBox="0 0 16 16" fill="currentColor" xmlns="http://www.w3.org/2000/svg">%s</svg>`, body)
			parsed, err := ui.ParseSVG([]byte(svg))
			if err != nil {
				return nil
			}
			return parsed
		}
		windowGlyphMin = parse(`<path d="M3 7.4h10v1.2H3z"/>`)
		windowGlyphMax = parse(`<path fill-rule="evenodd" d="M3 3h10v10H3z M4 4h8v8H4z"/>`)
		windowGlyphRestore = parse(`<path d="M5.5 3H13v7.5h-1V4H5.5V3z"/><path fill-rule="evenodd" d="M3 5h8v8H3z M4 6h6v6H4z"/>`)
	})
}

// windowTitleBar draws the app's own title bar for desktop windows created
// with mygo.TitleBarHidden/HiddenInset. The empty area drags the window and
// double-clicks to maximize (MyGo handles both for DragWindow). When the
// system keeps its own controls — macOS traffic lights on the left — only a
// centered logo is drawn and the window buttons are left to the system;
// otherwise the app draws Windows-style minimize/maximize/close on the right.
func (a *App) windowTitleBar(c *ui.Context, p palette) {
	if isBrowserRuntime() {
		return
	}
	winW, _ := c.Size()
	if isMobileLayoutWidth(winW) {
		return
	}
	bar := c.TitleBar()
	if runtime.GOOS == "darwin" {
		// Native traffic lights (macOS). bar.Bottom is their bottom edge; a
		// light is ~14 tall, so its center sits ~7 above bar.Bottom. Keep the
		// bar compact — just a little room under the lights before the toolbar
		// below — and pin the logo onto the lights' center line rather than the
		// bar's, so tightening the bar never moves it off the lights. Equal
		// left/right padding by the controls' width keeps it centered while
		// clearing them (macOS has no right-hand controls).
		const logoH = 18
		lightCenter := bar.Bottom - 7
		if bar.Bottom <= 0 {
			// Fullscreen: the controls hide and bar is zero, so just center in
			// the standard strip.
			lightCenter = windowTitleBarHeight / 2
		}
		h := bar.Bottom + 7
		if h < windowTitleBarHeight {
			h = windowTitleBarHeight
		}
		top := lightCenter - logoH/2
		if top < 0 {
			top = 0
		}
		ui.Row(c).FillWidth().Height(h).Shrink(0).Padding(top, bar.Left, 0, bar.Left).
			AlignItems(ui.Start).Justify(ui.Center).
			Background(p.Surface).DragWindow().Children(func() {
			ui.Row(c).Height(logoH).Shrink(0).AlignItems(ui.Center).Gap(6).Children(func() {
				if brandLogo != nil {
					ui.Image(c, brandLogo).Width(logoH).Height(logoH).Shrink(0)
				} else {
					ui.Box(c).Width(logoH).Height(logoH).Radius(5).Background(p.Accent).Shrink(0)
				}
				textT(c, "TileMCU").FontSize(12).Bold().TextColor(p.Text2).SingleLine()
				a.updateCapsule(c, p)
			})
		})
		return
	}
	ui.Row(c).FillWidth().Height(windowTitleBarHeight).Shrink(0).
		Padding(0, 0, 0, 12).Gap(8).AlignItems(ui.Center).
		Background(p.Surface).DragWindow().Children(func() {
		if brandLogo != nil {
			ui.Image(c, brandLogo).Width(18).Height(18).Shrink(0)
		} else {
			ui.Box(c).Width(18).Height(18).Radius(5).Background(p.Accent).Shrink(0)
		}
		textT(c, "TileMCU").FontSize(12).Bold().TextColor(p.Text2).SingleLine()
		a.updateCapsule(c, p)
		ui.Box(c).Grow(1).Height(1)
		a.windowControlButtons(c, p)
	})
}

func (a *App) windowControlButtons(c *ui.Context, p palette) {
	ui.Row(c).Height(windowTitleBarHeight).Shrink(0).Gap(0).AlignItems(ui.Center).Children(func() {
		// Minimize
		minBtn, _, minFg := windowChromeButton(c, p, "window-minimize", T("最小化"), false)
		minBtn.Children(func() {
			loadWindowGlyphs()
			if windowGlyphMin != nil {
				ui.Icon(c, windowGlyphMin).FontSize(12).TextColor(minFg).Shrink(0)
			}
		})
		if minBtn.Clicked() && a.win != nil {
			a.win.Minimize()
		}

		// Maximize / restore; MaximizeButton() gives Windows 11 snap layouts on hover.
		maxTip := T("最大化")
		if a.windowMaximized {
			maxTip = T("向下还原")
		}
		maxBtn, _, maxFg := windowChromeButton(c, p, "window-maximize", maxTip, false)
		maxBtn = maxBtn.MaximizeButton()
		glyph := windowGlyphMax
		if a.windowMaximized {
			glyph = windowGlyphRestore
		}
		maxBtn.Children(func() {
			loadWindowGlyphs()
			if glyph != nil {
				ui.Icon(c, glyph).FontSize(12).TextColor(maxFg).Shrink(0)
			}
		})
		if maxBtn.Clicked() && a.win != nil {
			a.win.ToggleMaximize()
		}

		// Close
		closeBtn, _, closeFg := windowChromeButton(c, p, "window-close", T("关闭"), true)
		closeBtn.Children(func() {
			ui.Icon(c, remixIcon("close-line")).FontSize(14).TextColor(closeFg).Shrink(0)
		})
		if closeBtn.Clicked() && a.win != nil {
			a.win.Close()
		}
	})
}

func windowChromeButton(c *ui.Context, p palette, key, tip string, danger bool) (ui.Element, bool, ui.Color) {
	btn := ui.ButtonBase(c).Key(key).Label(tip).Width(46).Height(windowTitleBarHeight).
		Padding(0).Radius(0).Background(ui.Transparent).Cursor(ui.CursorPointer).TabStop(false)
	if tip != "" {
		btn = btn.Tooltip(tip)
	}
	hovered := btn.Hovered()
	pressed := btn.Pressed()
	fg := p.Text2
	bg := ui.Transparent
	if danger {
		if hovered {
			bg = ui.Hex("#e81123")
			fg = ui.Hex("#ffffff")
		}
		if pressed {
			bg = ui.Hex("#c50f1f")
			fg = ui.Hex("#ffffff")
		}
	} else {
		if hovered {
			bg = p.Hover
			fg = p.Text
		}
		if pressed {
			bg = p.Surface3
			fg = p.Text
		}
	}
	btn = btn.Background(bg)
	return btn, hovered, fg
}

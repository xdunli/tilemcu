package main

import (
	"fmt"
	"strings"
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
// with mygo.TitleBarHidden + HideWindowButtons. The empty area drags the
// window and double-clicks to maximize (MyGo handles both for DragWindow);
// buttons call the native window methods on the captured app.win.
func (a *App) windowTitleBar(c *ui.Context, p palette) {
	if isBrowserRuntime() {
		return
	}
	winW, _ := c.Size()
	if isMobileLayoutWidth(winW) {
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
		ui.Box(c).Width(1).Height(12).Background(p.Border).Shrink(0)
		name := strings.TrimSpace(a.proj.Name)
		if name == "" {
			name = T("未命名工程")
		}
		textT(c, fitRunes(name, 44)).FontSize(11.5).TextColor(p.Text3).SingleLine()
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

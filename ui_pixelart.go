package main

import (
	"fmt"
	"math"
	"strings"

	"github.com/egoist/mygo/ui"
)

// ---- Inspector section for oled.font_pixel ----

func (a *App) inspectorOLEDPixelFontSection(c *ui.Context, p palette, b *Block) {
	if b == nil {
		return
	}
	spec, hasGlyph := parseOLEDPixelFontBlock(b)
	char, hasChar := oledPixelFontChar(b.Params["char"])
	if !hasChar {
		char = '★'
	}
	w, h, _ := oledPixelFontSizeFromParam(b.Params["size"])
	data := []byte(nil)
	sizeLabel := fmt.Sprintf("%dx%d", w, h)
	if hasGlyph {
		w, h = spec.W, spec.H
		data = spec.Data
		sizeLabel = fmt.Sprintf("%dx%d", w, h)
		char = spec.R
	}
	ui.Column(c).FillWidth().Gap(6).Padding(8).Radius(8).Background(p.Surface).Border(1, p.Border).Children(func() {
		ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).Children(func() {
			textT(c, "自定义字模 · 像素画板").FontSize(10.8).Bold().TextColor(p.Text2).Grow(1).SingleLine()
			if hasGlyph {
				badge(c, p, "已生成字模", p.Success, p.SuccessSoft)
			} else {
				badge(c, p, "待绘制", p.Warn, p.WarnSoft)
			}
		})
		if hasGlyph {
			if img := RenderOLEDBitmapPreview(data, w, h, 6); img != nil {
				if src := oledPNGImageSource(img); src != nil {
					bounds := img.Bounds()
					ui.Box(c).FillWidth().Height(112).Radius(8).Background(ui.RGBA(8, 14, 24, 1)).Border(1, p.Border).AlignItems(ui.Center).Justify(ui.Center).Children(func() {
						ui.Image(c, src).Width(float32(bounds.Dx())).Height(float32(bounds.Dy()))
					})
				}
			}
			textT(c, fmt.Sprintf("字符「%c」 · %s · %d 字节", char, sizeLabel, len(data))).FontSize(9.8).TextColor(p.Text4).Wrap()
			arrText := oledPixelArrayPreview(oledPixelFontSymbol(char, sizeLabel), data)
			area := ui.TextArea(c, &arrText).FillWidth().Height(86).Font(monoFont).FontSize(9.5).Label(T("字模 C 数组")).ReadOnly(true)
			_ = area
			row := ui.Row(c).FillWidth().Gap(6).Children(func() {
				edit := iconButtonSmall(c, "palette-line", "打开像素画板", "编辑字模")
				if edit.Clicked() {
					a.openPixelArtFont(b.ID)
				}
				cp := iconButtonSmall(c, "file-copy-line", "复制字模", "复制字模数组")
				if cp.Clicked() {
					a.copyTextValue("OLED 自定义字模", oledPixelArrayPreview(oledPixelFontSymbol(char, sizeLabel), data))
				}
			})
			_ = row
		} else {
			textT(c, "还没有字模。").FontSize(10).TextColor(p.Text3).Wrap()
			btn := primaryIconButton(c, "palette-line", "打开像素画板", "绘制字模")
			if btn.Clicked() {
				a.openPixelArtFont(b.ID)
			}
		}
		textT(c, fmt.Sprintf("在 OLED 显示里输入「%c」，选择 %s 字库。", char, sizeLabelForFontSelect(w))).FontSize(9.6).TextColor(p.Text4).Wrap()
	})
}

func sizeLabelForFontSelect(w int) string {
	if w <= 8 {
		return "8x8"
	}
	return "16x16"
}

// ---- Opening the pixel art modal ----

func (a *App) openPixelArtFont(blockID string) {
	_, b, _ := a.proj.FindBlock(blockID)
	if b == nil {
		return
	}
	d := &a.pixelArtDraft
	*d = pixelArtDraft{BlockID: blockID, Mode: "font", Tool: "点亮"}
	if ch, ok := oledPixelFontChar(b.Params["char"]); ok {
		d.Char = string(ch)
	} else {
		d.Char = "★"
	}
	w, h, _ := oledPixelFontSizeFromParam(b.Params["size"])
	d.W, d.H, d.Width, d.Height = w, h, float64(w), float64(h)
	d.Size = sizeLabelForFontSelect(w)
	if spec, ok := parseOLEDPixelFontBlock(b); ok {
		d.W, d.H = spec.W, spec.H
		d.Width, d.Height = float64(spec.W), float64(spec.H)
		d.Size = fmt.Sprintf("%dx%d", spec.W, spec.H)
		d.Char = string(spec.R)
		d.Pixels = oledPixelBoolsFromData(spec.Data, spec.W, spec.H)
	} else {
		d.Pixels = make([]bool, w*h)
	}
	a.pixelArtOpen = true
	a.pixelArtPainting = false
	a.redraw()
}

func (a *App) openPixelArtImage(blockID string) {
	_, b, _ := a.proj.FindBlock(blockID)
	if b == nil {
		return
	}
	d := &a.pixelArtDraft
	*d = pixelArtDraft{BlockID: blockID, Mode: "image", Tool: "点亮"}
	d.Symbol = sanitizeOLEDImageSymbol(b.Params["symbol"], "oled_img_1")
	w, h := 32, 32
	if data, ww, hh, err := oledImageBlockData(b); err == nil && ww > 0 && hh > 0 {
		w, h = ww, hh
		d.Pixels = oledPixelBoolsFromData(data, w, h)
	} else {
		d.Pixels = make([]bool, w*h)
	}
	d.W, d.H, d.Width, d.Height = w, h, float64(w), float64(h)
	a.pixelArtOpen = true
	a.pixelArtPainting = false
	a.redraw()
}

// ---- Saving ----

func (a *App) applyPixelArtDraft() {
	d := &a.pixelArtDraft
	if d == nil || d.BlockID == "" {
		a.pixelArtOpen = false
		return
	}
	_, b, _ := a.proj.FindBlock(d.BlockID)
	if b == nil {
		a.pixelArtOpen = false
		a.pixelArtDraft = pixelArtDraft{}
		return
	}
	if b.Params == nil {
		b.Params = map[string]string{}
	}
	if d.Mode == "font" {
		r, ok := oledPixelFontChar(d.Char)
		if !ok {
			d.Err = "请输入要绑定的字符（例如 ★ / A / 图）"
			return
		}
		w, h, _ := oledPixelFontSizeFromParam(d.Size)
		if w == 8 {
			w, h = 8, 8
		} else {
			w, h = 16, 16
		}
		if d.W != w || d.H != h {
			d.resizeTo(w, h)
		}
		data := d.data()
		sizeLabel := fmt.Sprintf("%dx%d", w, h)
		b.Params["char"] = string(r)
		b.Params["size"] = sizeLabel
		b.Params["data"] = FormatOLEDImageHex(data)
		a.markEdit()
		a.pixelArtOpen = false
		a.pixelArtPainting = false
		a.pixelArtDraft = pixelArtDraft{}
		a.toast(fmt.Sprintf("已保存字模「%c」", r))
		a.status = fmt.Sprintf("字模「%c」· %s · %d 字节", r, sizeLabel, len(data))
		a.redraw()
		return
	}
	// Image mode: write an exact 1-bit bitmap + PNG source into the oled.image block.
	w, h := d.W, d.H
	if w < 1 || h < 1 {
		d.Err = "画板尺寸无效"
		return
	}
	d.resizeTo(w, h)
	data := d.data()
	pngBytes, err := oledPixelPNG(d.Pixels, w, h)
	if err != nil {
		d.Err = err.Error()
		return
	}
	opts := parseOLEDImageOptions(b)
	opts.Width, opts.Height = w, h
	opts.Fit = "拉伸"
	opts.Dither = "阈值"
	opts.Threshold = 128
	opts.Invert = false
	opts.AlphaBg = "黑底"
	opts = clampOLEDImageOptions(opts)
	sym := sanitizeOLEDImageSymbol(d.Symbol, "oled_img_1")
	if strings.TrimSpace(d.Symbol) == "" {
		sym = sanitizeOLEDImageSymbol(b.Params["symbol"], "oled_img_1")
	}
	b.Params["symbol"] = sym
	ApplyOLEDImageToBlock(b, opts, pngBytes, w, h, data)
	a.markEdit()
	a.pixelArtOpen = false
	a.pixelArtPainting = false
	a.pixelArtDraft = pixelArtDraft{}
	a.toast(fmt.Sprintf("已保存 OLED 图片 %s", sym))
	a.status = fmt.Sprintf("OLED 图片 %s · %dx%d · %d 字节", sym, w, h, len(data))
	a.redraw()
}

// ---- Canvas drawing and pointer input ----

func (a *App) drawPixelArtCanvas(pt *ui.Painter, r ui.Rect, p palette) {
	d := &a.pixelArtDraft
	if d.W < 1 || d.H < 1 {
		return
	}
	pt.Transform(ui.Translation(r.X, r.Y), 0, 0, func() {
		pt.Fill(ui.Rect{X: 0, Y: 0, W: r.W, H: r.H}, ui.RGBA(8, 14, 24, 1), 0)
		if r.W < 40 || r.H < 40 {
			return
		}
		pad := float32(16)
		availW := r.W - pad*2
		availH := r.H - pad*2
		cell := availW / float32(d.W)
		if c2 := availH / float32(d.H); c2 < cell {
			cell = c2
		}
		if cell < 1 {
			cell = 1
		}
		gridW := cell * float32(d.W)
		gridH := cell * float32(d.H)
		ox := (r.W - gridW) / 2
		oy := (r.H - gridH) / 2
		a.pixelArtRect = ui.Rect{X: ox, Y: oy, W: gridW, H: gridH}
		off := ui.RGBA(11, 19, 31, 1)
		on := ui.RGBA(214, 244, 255, 1)
		pt.Fill(a.pixelArtRect, off, 0)
		for y := 0; y < d.H; y++ {
			for x := 0; x < d.W; x++ {
				idx := y*d.W + x
				if idx >= 0 && idx < len(d.Pixels) && d.Pixels[idx] {
					pt.Fill(ui.Rect{X: ox + float32(x)*cell, Y: oy + float32(y)*cell, W: cell, H: cell}, on, 0)
				}
			}
		}
		if cell >= 4 {
			gridCol := alphaColor(p.Text4, 0.22)
			for x := 1; x < d.W; x++ {
				gx := ox + float32(x)*cell - 0.5
				pt.Fill(ui.Rect{X: gx, Y: oy, W: 1, H: gridH}, gridCol, 0)
			}
			for y := 1; y < d.H; y++ {
				gy := oy + float32(y)*cell - 0.5
				pt.Fill(ui.Rect{X: ox, Y: gy, W: gridW, H: 1}, gridCol, 0)
			}
		}
		pt.Stroke(ui.Rect{X: ox - 1, Y: oy - 1, W: gridW + 2, H: gridH + 2}, p.BorderStrong, 0, 1.5)
	})
}

func (a *App) pixelArtCellAt(x, y float32) (int, int, bool) {
	d := &a.pixelArtDraft
	r := a.pixelArtRect
	if d.W < 1 || d.H < 1 || r.W <= 0 || r.H <= 0 {
		return 0, 0, false
	}
	if x < r.X || y < r.Y || x >= r.X+r.W || y >= r.Y+r.H {
		return 0, 0, false
	}
	gx := int((x - r.X) / (r.W / float32(d.W)))
	gy := int((y - r.Y) / (r.H / float32(d.H)))
	if gx < 0 {
		gx = 0
	}
	if gy < 0 {
		gy = 0
	}
	if gx >= d.W {
		gx = d.W - 1
	}
	if gy >= d.H {
		gy = d.H - 1
	}
	return gx, gy, true
}

func (a *App) pixelArtPaintCell(x, y int, val bool) bool {
	d := &a.pixelArtDraft
	d.ensurePixels()
	if x < 0 || y < 0 || x >= d.W || y >= d.H {
		return false
	}
	idx := y*d.W + x
	if idx < 0 || idx >= len(d.Pixels) || d.Pixels[idx] == val {
		return false
	}
	d.Pixels[idx] = val
	return true
}

func (a *App) pixelArtPaintLine(x0, y0, x1, y1 int, val bool) bool {
	changed := false
	dx := x1 - x0
	if dx < 0 {
		dx = -dx
	}
	dy := y1 - y0
	if dy < 0 {
		dy = -dy
	}
	sx, sy := 1, 1
	if x0 > x1 {
		sx = -1
	}
	if y0 > y1 {
		sy = -1
	}
	err := dx - dy
	for {
		if a.pixelArtPaintCell(x0, y0, val) {
			changed = true
		}
		if x0 == x1 && y0 == y1 {
			break
		}
		e2 := 2 * err
		if e2 > -dy {
			err -= dy
			x0 += sx
		}
		if e2 < dx {
			err += dx
			y0 += sy
		}
	}
	return changed
}

func (a *App) pixelArtInput(ev ui.InputEvent) bool {
	d := &a.pixelArtDraft
	switch ev.Kind {
	case ui.InputPointerDown:
		gx, gy, ok := a.pixelArtCellAt(ev.X, ev.Y)
		if !ok {
			return false
		}
		val := d.Tool != "熄灭"
		if ev.Button == 1 {
			val = false
		} else if ev.Button != 0 {
			return false
		}
		a.pixelArtPainting = true
		a.pixelArtPaintVal = val
		a.pixelArtLastX, a.pixelArtLastY = gx, gy
		a.pixelArtPaintCell(gx, gy, val)
		return true
	case ui.InputPointerMove:
		if !a.pixelArtPainting {
			return false
		}
		if ev.Button != 0 {
			a.pixelArtPainting = false
			return false
		}
		gx, gy, ok := a.pixelArtCellAt(ev.X, ev.Y)
		if !ok {
			return false
		}
		changed := a.pixelArtPaintLine(a.pixelArtLastX, a.pixelArtLastY, gx, gy, a.pixelArtPaintVal)
		a.pixelArtLastX, a.pixelArtLastY = gx, gy
		_ = changed
		return true
	case ui.InputPointerUp:
		if a.pixelArtPainting {
			a.pixelArtPainting = false
			return true
		}
	}
	return false
}

// ---- Pixel art modal dialog ----

func (a *App) pixelArtDialog(c *ui.Context, p palette) {
	if !a.pixelArtOpen {
		return
	}
	d := &a.pixelArtDraft
	d.ensurePixels()
	if d.Err == "" && d.Mode == "font" {
		if _, ok := oledPixelFontChar(d.Char); !ok {
			d.Err = "请输入要绑定的字符（例如 ★ / A / 图）"
		}
	}
	ui.DialogBase(c, &a.pixelArtOpen, func(backdrop, panel ui.Element) {
		backdrop.Background(ui.RGBA(0, 0, 0, 0.46))
		modalCard(c, panel, p, standardDialogW, standardDialogH)
		panel.Children(func() {
			title := "像素画板 · 字模"
			if d.Mode == "image" {
				title = "像素画板 · 图标 / 图片"
			}
			dialogHeader(c, p, "palette-line", title, "", func() {
				a.pixelArtOpen = false
				a.pixelArtPainting = false
				a.pixelArtDraft = pixelArtDraft{}
			})
			ui.Row(c).Grow(1).FillWidth().Gap(14).Padding(4, 20, 10, 20).Children(func() {
				// Left: canvas + drawing tools.
				ui.Column(c).Grow(1).FillHeight().Gap(8).Children(func() {
					ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).Children(func() {
						textT(c, "画板").FontSize(12).Bold().TextColor(p.Text2).Grow(1).SingleLine()
						badge(c, p, fmt.Sprintf("%dx%d", d.W, d.H), p.Accent, p.AccentSoft)
						if d.Mode == "font" {
							badge(c, p, "font 字模", p.Success, p.SuccessSoft)
						}
					})
					canvas := ui.Box(c).Grow(1).FillWidth().Background(ui.RGBA(8, 14, 24, 1)).Border(1, p.Border).Radius(8).Clip()
					canvas = canvas.Draw(func(pt *ui.Painter, r ui.Rect) {
						a.drawPixelArtCanvas(pt, r, p)
					}).HandleInput(func(ev ui.InputEvent) bool {
						return a.pixelArtInput(ev)
					})
					_ = canvas
					toolBtn := func(icon, label, tip string, active bool, onClick func()) {
						btn := ui.ButtonBase(c).Padding(5, 9).Radius(7).Gap(5).AlignItems(ui.Center).Cursor(ui.CursorPointer).Border(1, p.Border).Background(p.Surface2).Tooltip(tip)
						if active {
							btn = btn.Background(p.AccentSoft).Border(1, p.Accent)
						}
						btn.Children(func() {
							col := p.Text2
							if active {
								col = p.Accent
							}
							ui.Icon(c, remixIcon(icon)).FontSize(13).TextColor(col).Shrink(0)
							textT(c, label).FontSize(10.5).TextColor(col).SingleLine()
						})
						if btn.Clicked() {
							onClick()
						}
					}
					ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).Children(func() {
						toolBtn("edit-line", "画笔·点亮", "点亮像素", d.Tool != "熄灭", func() {
							d.Tool = "点亮"
							a.redraw()
						})
						toolBtn("close-circle-line", "橡皮·熄灭", "熄灭像素", d.Tool == "熄灭", func() {
							d.Tool = "熄灭"
							a.redraw()
						})
						toolBtn("refresh-line", "反色", "反色", false, func() {
							d.ensurePixels()
							for i := range d.Pixels {
								d.Pixels[i] = !d.Pixels[i]
							}
							a.redraw()
						})
						toolBtn("delete-bin-line", "清空", "清空画板", false, func() {
							d.ensurePixels()
							for i := range d.Pixels {
								d.Pixels[i] = false
							}
							a.redraw()
						})
						ui.Box(c).Grow(1)
					})
				})
				// Right: size/character/options + preview + generated array.
				ui.Scroll(c).Width(332).FillHeight().Children(func() {
					ui.Column(c).FillWidth().Gap(10).Padding(0, 0, 12, 0).Children(func() {
						if d.Mode == "font" {
							ui.Column(c).FillWidth().Gap(3).Children(func() {
								textT(c, "对应字符").FontSize(11).TextColor(p.Text3).SingleLine()
								in := ui.TextInput(c, &d.Char).FillWidth().FontSize(12).Label(T("对应字符")).Placeholder(T("★ / A / 图"))
								in.OnChange(func() {
									if r, ok := oledPixelFontChar(d.Char); ok {
										d.Char = string(r)
										d.Err = ""
									} else {
										d.Err = "请输入要绑定的字符（例如 ★ / A / 图）"
									}
									a.redraw()
								})
							})
							ui.Column(c).FillWidth().Gap(3).Children(func() {
								textT(c, "字模尺寸").FontSize(11).TextColor(p.Text3).SingleLine()
								sel := ui.Select(c, &d.Size, []string{"16x16", "8x8"}).FillWidth().FontSize(12).Label(T("字模尺寸"))
								sel.OnChange(func() {
									if d.Size == "8x8" {
										d.resizeTo(8, 8)
									} else {
										d.resizeTo(16, 16)
									}
									a.redraw()
								})
							})
						} else {
							ui.Column(c).FillWidth().Gap(3).Children(func() {
								textT(c, "画布宽度").FontSize(11).TextColor(p.Text3).SingleLine()
								textT(c, fmt.Sprintf("宽度：%.0f px", math.Round(d.Width))).FontSize(10.5).TextColor(p.Text4).SingleLine()
								s := ui.Slider(c, &d.Width, 8, 128).FillWidth().Step(1).Label(T("画布宽度"))
								s.OnChange(func() {
									nw := parsePixelArtFloat(d.Width, d.W)
									d.resizeTo(nw, d.H)
									a.redraw()
								})
							})
							ui.Column(c).FillWidth().Gap(3).Children(func() {
								textT(c, "画布高度").FontSize(11).TextColor(p.Text3).SingleLine()
								textT(c, fmt.Sprintf("高度：%.0f px", math.Round(d.Height))).FontSize(10.5).TextColor(p.Text4).SingleLine()
								s := ui.Slider(c, &d.Height, 8, 64).FillWidth().Step(1).Label(T("画布高度"))
								s.OnChange(func() {
									nh := parsePixelArtFloat(d.Height, d.H)
									d.resizeTo(d.W, nh)
									a.redraw()
								})
							})
							ui.Column(c).FillWidth().Gap(3).Children(func() {
								textT(c, "C 数组名").FontSize(11).TextColor(p.Text3).SingleLine()
								in := ui.TextInput(c, &d.Symbol).FillWidth().FontSize(12).Label(T("C 数组名")).Placeholder(T("oled_img_logo"))
								in.OnChange(func() {
									d.Symbol = sanitizeOLEDImageSymbol(d.Symbol, "oled_img_1")
									a.redraw()
								})
							})
						}
						scale := 4
						if d.Mode == "image" {
							scale = 3
						}
						for d.W*scale > 300 || d.H*scale > 160 {
							scale--
							if scale < 1 {
								break
							}
						}
						if scale < 1 {
							scale = 1
						}
						ui.Column(c).FillWidth().Gap(4).Children(func() {
							textT(c, "预览").FontSize(11).TextColor(p.Text3).SingleLine()
							ui.Box(c).FillWidth().Height(166).Radius(8).Background(ui.RGBA(8, 14, 24, 1)).Border(1, p.Border).AlignItems(ui.Center).Justify(ui.Center).Children(func() {
								if img := d.preview(scale); img != nil {
									if src := oledPNGImageSource(img); src != nil {
										bounds := img.Bounds()
										ui.Image(c, src).Width(float32(bounds.Dx())).Height(float32(bounds.Dy()))
									}
								}
							})
						})
						data := d.data()
						if d.Mode == "font" {
							char, ok := oledPixelFontChar(d.Char)
							if !ok {
								char = '★'
							}
							sizeLabel := fmt.Sprintf("%dx%d", d.W, d.H)
							arr := oledPixelArrayPreview(oledPixelFontSymbol(char, sizeLabel), data)
							textT(c, fmt.Sprintf("字模：%c · %s · %d 字节", char, sizeLabel, len(data))).FontSize(10).TextColor(p.Text3).Wrap()
							area := ui.TextArea(c, &arr).FillWidth().Height(116).Font(monoFont).FontSize(9.5).Label(T("生成的字模 C 数组")).ReadOnly(true)
							_ = area
						} else {
							arr := oledCArrayPreview(sanitizeOLEDImageSymbol(d.Symbol, "oled_img_1"), data)
							textT(c, fmt.Sprintf("点阵：%dx%d · %d 字节", d.W, d.H, len(data))).FontSize(10).TextColor(p.Text3).Wrap()
							area := ui.TextArea(c, &arr).FillWidth().Height(116).Font(monoFont).FontSize(9.5).Label(T("生成的图片 C 数组")).ReadOnly(true)
							_ = area
						}
					})
				})
			})
			dialogFooterRow(c, p, func() {
				if d.Err != "" {
					textT(c, "错误："+d.Err).FontSize(10.5).TextColor(p.Danger).Grow(1).Wrap()
				} else {
					ui.Box(c).Grow(1)
				}
				cancel := iconButton(c, "close-line", "取消", "关闭")
				if cancel.Clicked() {
					a.pixelArtOpen = false
					a.pixelArtPainting = false
					a.pixelArtDraft = pixelArtDraft{}
				}
				saveLabel := "保存并导入字库"
				saveTip := "保存并写入字模积木"
				if d.Mode == "image" {
					saveLabel = "保存到图片积木"
					saveTip = "保存并写入图片积木"
				}
				save := primaryIconButton(c, "save-line", saveLabel, saveTip)
				if save.Clicked() {
					a.applyPixelArtDraft()
				}
			})
		})
	})
}

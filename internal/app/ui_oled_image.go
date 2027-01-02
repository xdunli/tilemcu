package app

import (
	"fmt"
	"image"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

type oledPreviewCache struct {
	textKey    string
	textImg    image.Image
	textSrc    ui.ImageSource
	imgProj    *Project
	imgBlock   *Block
	imgRev     uint64
	imgScale   int
	imgW       int
	imgH       int
	img        image.Image
	imgSrc     ui.ImageSource
	arrProj    *Project
	arrBlock   *Block
	arrRev     uint64
	arrSymbol  string
	arrDataLen int
	arrText    string
}

// oledTextPreviewSource caches the rendered monochrome preview between
// repaints. Text rendering allocates an RGBA image and rasterizes glyphs; the
// inspector used to repeat that work for every hover/scroll/spring frame.
func (a *App) oledTextPreviewSource(b *Block, w, h, scale int, text string) (ui.ImageSource, image.Image) {
	if b == nil {
		return nil, nil
	}
	fontKey := oledFontKey(b.Params["font"])
	line := cIntValue(b.Params["line"], 1)
	col := cIntValue(b.Params["col"], 0)
	key := fmt.Sprintf("%p|%p|%dx%d@%d|%s|%d|%d|%d|%t", a.proj, b, w, h, scale, text, fontKey, line, col, lazyAssetIsLoaded(lazyAssetKindHZK16))
	cache := &a.oledPreviewCache
	if key == cache.textKey && cache.textSrc != nil {
		return cache.textSrc, cache.textImg
	}
	img := RenderOLEDTextPreview(a.proj, b, scale)
	src := oledPNGImageSource(img)
	if src == nil {
		return nil, nil
	}
	cache.textKey = key
	cache.textImg = img
	cache.textSrc = src
	return src, img
}

// oledImagePreviewSource caches the inspector preview for an OLED image block.
func (a *App) oledImagePreviewSource(b *Block, data []byte, w, h, scale int) (ui.ImageSource, int, int) {
	if b == nil || len(data) == 0 || w <= 0 || h <= 0 {
		return nil, 0, 0
	}
	cache := &a.oledPreviewCache
	if cache.imgSrc != nil && cache.imgBlock == b && cache.imgProj == a.proj && cache.imgRev == a.projectRev && cache.imgScale == scale {
		return cache.imgSrc, cache.imgW, cache.imgH
	}
	img := RenderOLEDBitmapPreview(data, w, h, scale)
	if img == nil {
		return nil, 0, 0
	}
	bounds := img.Bounds()
	src := oledPNGImageSource(img)
	if src == nil {
		return nil, 0, 0
	}
	cache.imgProj = a.proj
	cache.imgBlock = b
	cache.imgRev = a.projectRev
	cache.imgScale = scale
	cache.imgW, cache.imgH = bounds.Dx(), bounds.Dy()
	cache.img = img
	cache.imgSrc = src
	return src, cache.imgW, cache.imgH
}

// oledCArrayTextFor caches the formatted C array preview for the inspector.
// Formatting one hex byte at a time was previously repeated on every frame.
func (a *App) oledCArrayTextFor(b *Block, data []byte, symbol string) string {
	if b == nil {
		return ""
	}
	cache := &a.oledPreviewCache
	if cache.arrText != "" && cache.arrBlock == b && cache.arrProj == a.proj && cache.arrRev == a.projectRev && cache.arrSymbol == symbol && cache.arrDataLen == len(data) {
		return cache.arrText
	}
	text := oledCArrayPreview(symbol, data)
	cache.arrProj = a.proj
	cache.arrBlock = b
	cache.arrRev = a.projectRev
	cache.arrSymbol = symbol
	cache.arrDataLen = len(data)
	cache.arrText = text
	return text
}

func oledPNGImageSource(img image.Image) ui.ImageSource {
	if img == nil {
		return nil
	}
	// Build the bitmap directly from pixels. The previous PNG encode/decode
	// round trip re-compressed the same tiny OLED image on every frame and
	// showed up as one of the largest frame-time hotspots.
	return ui.NewBitmap(img)
}

func oledCArrayPreview(symbol string, data []byte) string {
	symbol = sanitizeOLEDImageSymbol(symbol, "oled_img_1")
	const hexDigits = "0123456789ABCDEF"
	var b strings.Builder
	b.Grow(64 + len(data)*6 + len(data)/16)
	b.WriteString("const unsigned char ")
	b.WriteString(symbol)
	b.WriteByte('[')
	b.WriteString(strconv.Itoa(len(data)))
	b.WriteString("] = {\n")
	for i, v := range data {
		if i%16 == 0 {
			b.WriteString("    ")
		}
		b.WriteString("0x")
		b.WriteByte(hexDigits[v>>4])
		b.WriteByte(hexDigits[v&0x0F])
		if i != len(data)-1 {
			b.WriteString(", ")
		}
		if i%16 == 15 || i == len(data)-1 {
			b.WriteByte('\n')
		}
	}
	b.WriteString("};")
	return b.String()
}

func (a *App) inspectorOLEDTextPreview(c *ui.Context, p palette, b *Block) {
	b = oledEffectiveShowBlock(b)
	if b == nil {
		return
	}
	w, h := oledDisplaySizeForBlock(a.proj, b)
	text, dynamic := oledTextPreviewContent(b)
	if isBrowserRuntime() && textNeedsHZK(text) && !lazyAssetIsLoaded(lazyAssetKindHZK16) {
		a.requestBrowserAsset(lazyAssetKindHZK16)
		ui.Column(c).FillWidth().Gap(5).Padding(8).Radius(8).Background(p.Surface).Border(1, p.Border).Children(func() {
			textT(c, "显示预览").FontSize(10.8).Bold().TextColor(p.Text2).SingleLine()
			if err := lazyAssetError(lazyAssetKindHZK16); err != nil {
				textT(c, "中文字库加载失败："+err.Error()).FontSize(10).TextColor(p.Text3).Wrap()
				btn := buttonT(c, "").Gap(5).Padding(5, 10).Radius(7).Cursor(ui.CursorPointer)
				if btn.Clicked() {
					a.retryBrowserAsset(lazyAssetKindHZK16)
				}
				btn.Children(func() {
					ui.Icon(c, remixIcon("refresh-line")).FontSize(13).Shrink(0)
					textT(c, "重试加载字库").FontSize(12).SingleLine()
				})
			} else {
				ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(6).Children(func() {
					loadingSpinner(c, p.Accent, 12, "正在加载中文字库（HZK16）")
					textT(c, "正在加载中文字库（HZK16）…").FontSize(10).TextColor(p.Text3).Wrap().Grow(1)
				})
			}
		})
		return
	}
	ui.Column(c).FillWidth().Gap(5).Padding(8).Radius(8).Background(p.Surface).Border(1, p.Border).Children(func() {
		ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).Children(func() {
			textT(c, "显示预览").FontSize(10.8).Bold().TextColor(p.Text2).Grow(1).SingleLine()
			badge(c, p, "模拟屏幕", p.Accent, p.AccentSoft)
		})
		if src, cachedImg := a.oledTextPreviewSource(b, w, h, oledPreviewScaleForSize(w, h), text); src != nil && cachedImg != nil {
			bounds := cachedImg.Bounds()
			ui.Image(c, src).Width(float32(bounds.Dx())).Height(float32(bounds.Dy())).AlignSelf(ui.Center)
		}
		fontName := strings.TrimSpace(b.Params["font"])
		if fontName == "" {
			fontName = "16x16"
		}
		line := strings.TrimSpace(b.Params["line"])
		if line == "" {
			line = "1"
		}
		layoutLabel := "单行"
		if oledShowIsMultiline(b) {
			lineCount := 1 + strings.Count(strings.ReplaceAll(strings.ReplaceAll(text, "\r\n", "\n"), "\r", "\n"), "\n")
			layoutLabel = fmt.Sprintf("多行（%d 行）", lineCount)
		}
		caption := fmt.Sprintf("模拟 %dx%d · %s · 第 %s 行 · %s", w, h, layoutLabel, line, fontName)
		if dynamic {
			caption += " · 动态值按示例显示"
		}
		textT(c, caption).FontSize(9.8).TextColor(p.Text4).Wrap()
		if strings.TrimSpace(text) == "" {
			textT(c, "暂无显示内容").FontSize(10).TextColor(p.Text4).Wrap()
		}
	})
}

func (a *App) inspectorOLEDImageSection(c *ui.Context, p palette, b *Block) {
	hasData := strings.TrimSpace(b.Params["data"]) != ""
	var data []byte
	var imgW, imgH int
	var dataErr error
	if hasData {
		data, imgW, imgH, dataErr = oledImageBlockData(b)
	}
	ui.Column(c).FillWidth().Gap(6).Padding(8).Radius(8).Background(p.Surface).Border(1, p.Border).Children(func() {
		ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).Children(func() {
			textT(c, "图片预览").FontSize(10.8).Bold().TextColor(p.Text2).Grow(1).SingleLine()
			if hasData {
				badge(c, p, "已生成数组", p.Success, p.SuccessSoft)
			} else {
				badge(c, p, "待上传", p.Warn, p.WarnSoft)
			}
		})
		if hasData {
			if dataErr == nil {
				if src, pw, ph := a.oledImagePreviewSource(b, data, imgW, imgH, 2); src != nil {
					ui.Image(c, src).Width(float32(pw)).Height(float32(ph)).AlignSelf(ui.Center)
				}
			}
			opts := parseOLEDImageOptions(b)
			meta := fmt.Sprintf("%dx%d · 阈值 %d · %s · %s · 反色:%s", imgW, imgH, opts.Threshold, opts.Dither, opts.Fit, map[bool]string{true: "是", false: "否"}[opts.Invert])
			textT(c, meta).FontSize(9.8).TextColor(p.Text4).Wrap()
			sym := sanitizeOLEDImageSymbol(b.Params["symbol"], "oled_img_1")
			textT(c, fmt.Sprintf("数组 %s · %d 字节", sym, len(data))).FontSize(9.8).TextColor(p.Text4).Wrap()
			row := ui.Row(c).FillWidth().Gap(6).Children(func() {
				edit := iconButtonSmall(c, "shape-line", "编辑图片", "打开图片预览/调整窗口，可改阈值、反色、缩放方式")
				if edit.Clicked() {
					a.openOLEDImageEditor(b.ID)
				}
				reupload := iconButtonSmall(c, "file-upload-line", "重新上传", "重新选择本地图片替换当前图片")
				if reupload.Clicked() {
					a.pickOLEDImage(b.ID)
				}
				cp := iconButtonSmall(c, "file-copy-line", "复制数组", "复制已生成的 C 数组内容")
				if cp.Clicked() {
					if dataErr == nil {
						a.copyTextValue("OLED 图片数组", a.oledCArrayTextFor(b, data, sym))
					}
				}
				board := iconButtonSmall(c, "palette-line", "像素画板", "打开像素画板直接绘制图标并替换当前图片")
				if board.Clicked() {
					a.openPixelArtImage(b.ID)
				}
			})
			_ = row
			if dataErr == nil {
				arr := a.oledCArrayTextFor(b, data, sym)
				area := ui.TextArea(c, &arr).FillWidth().Height(92).Font(monoFont).FontSize(9.6).Label(T("数组内容")).ReadOnly(true)
				_ = area
			}
		} else {
			textT(c, "还没有图片。").FontSize(10).TextColor(p.Text3).Wrap()
		}
		uploadLabel := "上传图片并生成数组"
		if hasData {
			uploadLabel = "上传新图片…"
		}
		ui.Row(c).FillWidth().Gap(6).Children(func() {
			btn := primaryIconButton(c, "file-upload-line", uploadLabel, "选择图片并取模")
			if btn.Clicked() {
				a.pickOLEDImage(b.ID)
			}
			board := iconButton(c, "palette-line", "像素画板", "直接打开像素画板绘制 1-bit 图标并生成图片数组")
			if board.Clicked() {
				a.openPixelArtImage(b.ID)
			}
		})
	})
}

func (a *App) openOLEDImageEditor(blockID string) {
	_, b, _ := a.proj.FindBlock(blockID)
	if b == nil {
		return
	}
	if strings.TrimSpace(b.Params["src"]) == "" {
		a.pickOLEDImage(blockID)
		return
	}
	src, pngBytes, err := decodeOLEDImageSourceBase64(b.Params["src"])
	if err != nil {
		a.toast(err.Error())
		a.pickOLEDImage(blockID)
		return
	}
	opts := parseOLEDImageOptions(b)
	ow, _ := strconv.Atoi(strings.TrimSpace(b.Params["srcw"]))
	oh, _ := strconv.Atoi(strings.TrimSpace(b.Params["srch"]))
	d := &a.oledImgDraft
	d.BlockID = blockID
	d.Src = src
	d.SrcPNG = pngBytes
	d.OrigW = ow
	d.OrigH = oh
	d.Width = float64(opts.Width)
	d.Height = float64(opts.Height)
	d.X = float64(opts.X)
	d.Y = float64(opts.Y)
	d.Threshold = float64(opts.Threshold)
	d.Dither = opts.Dither
	d.Fit = opts.Fit
	d.Bg = opts.AlphaBg
	d.Invert = opts.Invert
	d.Symbol = sanitizeOLEDImageSymbol(b.Params["symbol"], "oled_img_1")
	d.Err = ""
	d.Picking = false
	a.oledImgOpen = true
	a.redraw()
}

// pickOLEDImage opens the native file dialog on desktop or the page picker in
// the browser, then pushes bytes back to the UI thread.
func (a *App) pickOLEDImage(blockID string) {
	if a.dialogBusy {
		return
	}
	a.dialogBusy = true
	accept := ".png,.jpg,.jpeg,.gif,.bmp"
	if isBrowserRuntime() {
		promise, err := browserStartSingleFilePick(accept)
		if err != nil {
			a.dialogBusy = false
			a.toast("选择图片失败：" + err.Error())
			return
		}
		go func() {
			base, raw, err := browserAwaitSingleFilePick(promise)
			if a.win == nil {
				return
			}
			a.win.Update(func() {
				a.dialogBusy = false
				if err != nil {
					a.toast("选择图片失败：" + err.Error())
					return
				}
				if len(raw) == 0 {
					return
				}
				a.startOLEDImageDecode(blockID, base, raw)
			})
		}()
		return
	}
	dir := a.lastImageDir
	go func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Parent:      a.win,
			Title:       "选择 OLED 显示图片（PNG / JPG / GIF / BMP）",
			DefaultPath: dir,
			Filters: []mygo.FileFilter{
				{Name: "图片文件", Extensions: []string{"png", "jpg", "jpeg", "gif", "bmp"}},
				{Name: "所有文件", Extensions: []string{"*"}},
			},
		})
		if a.win == nil {
			return
		}
		if err != nil || len(paths) == 0 {
			a.win.Update(func() {
				a.dialogBusy = false
				if err != nil {
					a.toast("打开图片对话框失败：" + err.Error())
				}
			})
			return
		}
		chosen := paths[0]
		raw, rerr := os.ReadFile(chosen)
		a.win.Update(func() {
			a.dialogBusy = false
			a.lastImageDir = filepath.Dir(chosen)
			if rerr != nil {
				a.toast("读取图片失败：" + rerr.Error())
				return
			}
			a.startOLEDImageDecode(blockID, filepath.Base(chosen), raw)
		})
	}()
}

func (a *App) startOLEDImageDecode(blockID, base string, raw []byte) {
	if a.dialogBusy {
		return
	}
	a.dialogBusy = true
	a.busyText = "正在解析图片：" + base + " …"
	a.status = "正在解码图片…"
	go func() {
		src, pngBytes, ow, oh, err := DecodeOLEDImageSource(raw)
		if a.win == nil {
			return
		}
		a.win.Update(func() {
			a.busyText = ""
			a.dialogBusy = false
			if err != nil {
				a.status = "图片导入失败：" + err.Error()
				a.toast("图片导入失败：" + err.Error())
				a.redraw()
				return
			}
			a.applyOLEDImageSource(blockID, base, src, pngBytes, ow, oh)
		})
	}()
}

func (a *App) applyOLEDImageSource(blockID, base string, src *image.RGBA, pngBytes []byte, ow, oh int) {
	_, b, _ := a.proj.FindBlock(blockID)
	if b == nil {
		return
	}
	opts := parseOLEDImageOptions(b)
	preserveDraft := a.oledImgDraft.BlockID == blockID && a.oledImgDraft.Src != nil
	if preserveDraft {
		d0 := a.oledImgDraft
		opts.Width = int(math.Round(d0.Width))
		opts.Height = int(math.Round(d0.Height))
		opts.X = int(math.Round(d0.X))
		opts.Y = int(math.Round(d0.Y))
		opts.Threshold = int(math.Round(d0.Threshold))
		opts.Dither = d0.Dither
		opts.Fit = d0.Fit
		opts.AlphaBg = d0.Bg
		opts.Invert = d0.Invert
	}
	opts = clampOLEDImageOptions(opts)
	sym := strings.TrimSpace(b.Params["symbol"])
	if sym == "" || sym == "oled_img_1" {
		name := strings.TrimSuffix(base, filepath.Ext(base))
		sym = sanitizeOLEDImageSymbol(name, "oled_img_1")
	} else {
		sym = sanitizeOLEDImageSymbol(sym, "oled_img_1")
	}
	d := &a.oledImgDraft
	d.BlockID = blockID
	d.Src = src
	d.SrcPNG = pngBytes
	d.OrigW = ow
	d.OrigH = oh
	d.Width = float64(opts.Width)
	d.Height = float64(opts.Height)
	d.X = float64(opts.X)
	d.Y = float64(opts.Y)
	d.Threshold = float64(opts.Threshold)
	d.Dither = opts.Dither
	d.Fit = opts.Fit
	d.Bg = opts.AlphaBg
	d.Invert = opts.Invert
	d.Symbol = sym
	d.Err = ""
	d.Picking = false
	a.oledImgOpen = true
	a.status = fmt.Sprintf("已载入 %s（%dx%d）", base, ow, oh)
	a.redraw()
}

func (a *App) applyOLEDImageDraft() {
	d := &a.oledImgDraft
	if d.Src == nil {
		d.Err = "还没有选择图片"
		return
	}
	_, b, _ := a.proj.FindBlock(d.BlockID)
	if b == nil {
		a.oledImgOpen = false
		return
	}
	opts := clampOLEDImageOptions(OLEDImageOptions{
		Width:     int(math.Round(d.Width)),
		Height:    int(math.Round(d.Height)),
		X:         int(math.Round(d.X)),
		Y:         int(math.Round(d.Y)),
		Threshold: int(math.Round(d.Threshold)),
		Dither:    d.Dither,
		Invert:    d.Invert,
		Fit:       d.Fit,
		AlphaBg:   d.Bg,
	})
	data, w, h, err := ProcessOLEDImage(d.Src, opts)
	if err != nil {
		d.Err = err.Error()
		return
	}
	sym := sanitizeOLEDImageSymbol(d.Symbol, "oled_img_1")
	if b.Params == nil {
		b.Params = map[string]string{}
	}
	b.Params["symbol"] = sym
	ApplyOLEDImageToBlock(b, opts, d.SrcPNG, d.OrigW, d.OrigH, data)
	a.markEdit()
	a.oledImgOpen = false
	a.oledImgDraft = oledImageDraft{}
	a.toast(fmt.Sprintf("已保存 OLED 图片 %s", sym))
	a.status = fmt.Sprintf("OLED 图片 %s · %dx%d · %d 字节", sym, w, h, len(data))
	a.redraw()
}

func (a *App) oledImageDialog(c *ui.Context, p palette) {
	if !a.oledImgOpen {
		return
	}
	d := &a.oledImgDraft
	dialogBase(c, &a.oledImgOpen, func(backdrop, panel ui.Element) {
		backdrop.Background(ui.RGBA(0, 0, 0, 0.46))
		modalCard(c, panel, p, standardDialogW, standardDialogH)
		panel.Children(func() {
			dialogHeader(c, p, "shape-line", "OLED 图片取模", "",
				func() {
					a.oledImgOpen = false
					a.oledImgDraft = oledImageDraft{}
				})
			if a.dialogBusy {
				ui.Row(c).FillWidth().Shrink(0).Padding(6, 20, 8, 20).Gap(8).AlignItems(ui.Center).Background(p.AccentSoft).Children(func() {
					loadingSpinner(c, p.Accent, 15, "正在解析图片")
					textT(c, "正在生成预览…").FontSize(11).TextColor(p.Accent).SingleLine()
				})
			}
			if d.Src == nil {
				ui.Column(c).Grow(1).FillWidth().AlignItems(ui.Center).Justify(ui.Center).Gap(10).Children(func() {
					ui.Icon(c, remixIcon("file-upload-line")).FontSize(40).TextColor(p.Text4)
					textT(c, "选择图片（PNG / JPG / GIF / BMP）").FontSize(13).Bold().TextColor(p.Text2)
					if d.Err != "" {
						textT(c, d.Err).FontSize(11).TextColor(p.Danger).Wrap()
					}
					ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
						pick := primaryIconButton(c, "file-upload-line", "选择本地图片", "选择图片")
						if pick.Clicked() {
							a.pickOLEDImage(d.BlockID)
						}
						board := iconButton(c, "palette-line", "像素画板", "打开像素画板")
						if board.Clicked() {
							a.oledImgOpen = false
							a.oledImgDraft = oledImageDraft{}
							a.openPixelArtImage(d.BlockID)
						}
					})
				})
				dialogFooterRow(c, p, func() {
					ui.Box(c).Grow(1)
					closeBtn := iconButton(c, "close-line", "取消", "关闭")
					if closeBtn.Clicked() {
						a.oledImgOpen = false
						a.oledImgDraft = oledImageDraft{}
					}
				})
				return
			}
			opts := clampOLEDImageOptions(OLEDImageOptions{
				Width:     int(math.Round(d.Width)),
				Height:    int(math.Round(d.Height)),
				X:         int(math.Round(d.X)),
				Y:         int(math.Round(d.Y)),
				Threshold: int(math.Round(d.Threshold)),
				Dither:    d.Dither,
				Invert:    d.Invert,
				Fit:       d.Fit,
				AlphaBg:   d.Bg,
			})
			data, w, h, procErr := ProcessOLEDImage(d.Src, opts)
			d.Err = ""
			if procErr != nil {
				d.Err = procErr.Error()
			}
			ui.Row(c).Grow(1).FillWidth().Gap(14).Padding(4, 20, 10, 20).Children(func() {
				// Left: live monochrome preview + generated C array.
				ui.Column(c).Width(430).FillHeight().Gap(8).Children(func() {
					ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).Children(func() {
						textT(c, "预览").FontSize(12).Bold().TextColor(p.Text2).Grow(1).SingleLine()
						badge(c, p, fmt.Sprintf("%dx%d", w, h), p.Accent, p.AccentSoft)
					})
					ui.Box(c).FillWidth().Height(212).Radius(8).Background(ui.RGBA(8, 14, 24, 1)).Border(1, p.Border).AlignItems(ui.Center).Justify(ui.Center).Children(func() {
						if procErr == nil {
							if img := RenderOLEDBitmapPreview(data, w, h, 3); img != nil {
								src := oledPNGImageSource(img)
								if src != nil {
									bounds := img.Bounds()
									ui.Image(c, src).Width(float32(bounds.Dx())).Height(float32(bounds.Dy()))
								}
							}
						} else {
							textT(c, "参数无效："+procErr.Error()).FontSize(11).TextColor(p.Danger).Wrap()
						}
					})
					meta := fmt.Sprintf("原图 %dx%d → 输出 %dx%d · %d 字节 · 阈值 %d · %s%s", d.OrigW, d.OrigH, w, h, len(data), opts.Threshold, opts.Dither, map[bool]string{true: " · 反色", false: ""}[opts.Invert])
					textT(c, meta).FontSize(10).TextColor(p.Text3).Wrap()
					if hasSrc := len(d.SrcPNG) > 0; hasSrc {
						ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
							textT(c, "源图缩略图").FontSize(10).TextColor(p.Text4).SingleLine()
							if srcImg, err := ui.DecodeBitmap(d.SrcPNG); err == nil {
								ui.Image(c, srcImg).Width(90).Height(60).Border(1, p.Border).Radius(4)
							}
						})
					}
					textT(c, "C 数组").FontSize(10.5).TextColor(p.Text3).SingleLine()
					arrText := oledCArrayPreview(sanitizeOLEDImageSymbol(d.Symbol, "oled_img_1"), data)
					area := ui.TextArea(c, &arrText).FillWidth().Height(126).Font(monoFont).FontSize(9.8).Label(T("C 数组")).ReadOnly(true)
					_ = area
				})
				// Right: adjustment controls.
				ui.Scroll(c).Grow(1).FillHeight().FillWidth().Children(func() {
					ui.Column(c).FillWidth().Gap(9).Padding(0, 0, 12, 0).Children(func() {
						row := ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
							textT(c, fmt.Sprintf("原图 %dx%d", d.OrigW, d.OrigH)).FontSize(11).TextColor(p.Text2).Grow(1).SingleLine()
							re := iconButtonSmall(c, "file-upload-line", "重新选择图片", "换一张图片")
							if re.Clicked() {
								a.pickOLEDImage(d.BlockID)
							}
							board := iconButtonSmall(c, "palette-line", "像素画板", "打开像素画板")
							if board.Clicked() {
								a.oledImgOpen = false
								a.oledImgDraft = oledImageDraft{}
								a.openPixelArtImage(d.BlockID)
							}
						})
						_ = row
						sliderRow := func(label string, val *float64, lo, hi float64, unit string) {
							ui.Column(c).FillWidth().Gap(2).Children(func() {
								textT(c, fmt.Sprintf("%s：%.0f%s", label, math.Round(*val), unit)).FontSize(11).TextColor(p.Text3).SingleLine()
								s := ui.Slider(c, val, lo, hi).FillWidth().Step(1).Label(T(label))
								s.OnChange(func() { a.redraw() })
							})
						}
						ui.Row(c).FillWidth().Gap(10).Children(func() {
							ui.Column(c).Grow(1).Gap(2).Children(func() {
								textT(c, fmt.Sprintf("输出宽度：%.0f px", math.Round(d.Width))).FontSize(11).TextColor(p.Text3).SingleLine()
								ui.Slider(c, &d.Width, 8, 128).FillWidth().Step(1).Label(T("输出宽度")).OnChange(func() { a.redraw() })
							})
							ui.Column(c).Grow(1).Gap(2).Children(func() {
								textT(c, fmt.Sprintf("输出高度：%.0f px", math.Round(d.Height))).FontSize(11).TextColor(p.Text3).SingleLine()
								ui.Slider(c, &d.Height, 8, 64).FillWidth().Step(1).Label(T("输出高度")).OnChange(func() { a.redraw() })
							})
						})
						ui.Row(c).FillWidth().Gap(10).Children(func() {
							ui.Column(c).Grow(1).Gap(2).Children(func() {
								textT(c, fmt.Sprintf("显示 X：%.0f", math.Round(d.X))).FontSize(11).TextColor(p.Text3).SingleLine()
								ui.Slider(c, &d.X, 0, 127).FillWidth().Step(1).Label(T("显示 X")).OnChange(func() { a.redraw() })
							})
							ui.Column(c).Grow(1).Gap(2).Children(func() {
								textT(c, fmt.Sprintf("显示 Y：%.0f", math.Round(d.Y))).FontSize(11).TextColor(p.Text3).SingleLine()
								ui.Slider(c, &d.Y, 0, 63).FillWidth().Step(1).Label(T("显示 Y")).OnChange(func() { a.redraw() })
							})
						})
						sliderRow("亮度阈值", &d.Threshold, 0, 255, "")
						ui.Column(c).FillWidth().Gap(3).Children(func() {
							textT(c, "抖动方式").FontSize(11).TextColor(p.Text3).SingleLine()
							sel := ui.Select(c, &d.Dither, []string{"阈值", "有序抖动", "Floyd-Steinberg"}).FillWidth().FontSize(12).Label(T("抖动方式"))
							sel.OnChange(func() { a.redraw() })
							textT(c, "阈值适合文字；抖动适合照片。").FontSize(9.8).TextColor(p.Text4).Wrap()
						})
						ui.Column(c).FillWidth().Gap(3).Children(func() {
							textT(c, "缩放方式").FontSize(11).TextColor(p.Text3).SingleLine()
							sel := ui.Select(c, &d.Fit, []string{"适应", "拉伸", "裁剪"}).FillWidth().FontSize(12).Label(T("缩放方式"))
							sel.OnChange(func() { a.redraw() })
						})
						ui.Column(c).FillWidth().Gap(3).Children(func() {
							textT(c, "PNG 透明背景处理").FontSize(11).TextColor(p.Text3).SingleLine()
							sel := ui.Select(c, &d.Bg, []string{"黑底", "白底"}).FillWidth().FontSize(12).Label(T("透明背景"))
							sel.OnChange(func() { a.redraw() })
						})
						cb := checkboxT(c, &d.Invert, "反色").FontSize(11.5)
						cb.OnChange(func() { a.redraw() })
						ui.Column(c).FillWidth().Gap(3).Children(func() {
							textT(c, "C 数组名").FontSize(11).TextColor(p.Text3).SingleLine()
							sym := ui.TextInput(c, &d.Symbol).FillWidth().FontSize(12).Label(T("C 数组名")).Placeholder(T("oled_img_logo"))
							sym.OnChange(func() {
								d.Symbol = sanitizeOLEDImageSymbol(d.Symbol, "oled_img_1")
								a.redraw()
							})
						})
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
					a.oledImgOpen = false
					a.oledImgDraft = oledImageDraft{}
				}
				save := primaryIconButton(c, "save-line", "保存到积木", "保存并写入积木")
				if save.Clicked() {
					a.applyOLEDImageDraft()
				}
			})
		})
	})
}

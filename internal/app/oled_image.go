package app

import (
	"bytes"
	"encoding/base64"
	"errors"
	"fmt"
	"image"
	"image/color"
	stdDraw "image/draw"
	_ "image/gif"
	_ "image/jpeg"
	"image/png"
	"math"
	"strconv"
	"strings"
	"unicode"

	_ "golang.org/x/image/bmp"
	xdraw "golang.org/x/image/draw"
)

const (
	oledImageMaxWidth  = 128
	oledImageMaxHeight = 64
	oledImageSourceMax = 256
	oledImageMaxInput  = 4096
	oledImageMaxBytes  = 10 * 1024 * 1024
)

// OLEDImageOptions controls how an uploaded picture becomes a 1-bit OLED
// bitmap. The options are stored per block so the picture can be re-edited
// later without uploading it again.
type OLEDImageOptions struct {
	Width     int
	Height    int
	X         int
	Y         int
	Threshold int
	Dither    string // 阈值 / 有序抖动 / Floyd-Steinberg
	Invert    bool
	Fit       string // 适应 / 拉伸 / 裁剪
	AlphaBg   string // 黑底 / 白底
}

func defaultOLEDImageOptions() OLEDImageOptions {
	return OLEDImageOptions{
		Width:     128,
		Height:    64,
		X:         0,
		Y:         0,
		Threshold: 128,
		Dither:    "阈值",
		Invert:    false,
		Fit:       "适应",
		AlphaBg:   "黑底",
	}
}

func parseOLEDImageOptions(b *Block) OLEDImageOptions {
	opts := defaultOLEDImageOptions()
	if b == nil {
		return opts
	}
	if n, err := strconv.Atoi(strings.TrimSpace(b.Params["width"])); err == nil {
		opts.Width = n
	}
	if n, err := strconv.Atoi(strings.TrimSpace(b.Params["height"])); err == nil {
		opts.Height = n
	}
	if n, err := strconv.Atoi(strings.TrimSpace(b.Params["x"])); err == nil {
		opts.X = n
	}
	if n, err := strconv.Atoi(strings.TrimSpace(b.Params["y"])); err == nil {
		opts.Y = n
	}
	if n, err := strconv.Atoi(strings.TrimSpace(b.Params["threshold"])); err == nil {
		opts.Threshold = n
	}
	if v := strings.TrimSpace(b.Params["dither"]); v != "" {
		opts.Dither = v
	}
	if v := strings.TrimSpace(b.Params["fit"]); v != "" {
		opts.Fit = v
	}
	if v := strings.TrimSpace(b.Params["bg"]); v != "" {
		opts.AlphaBg = v
	}
	switch strings.TrimSpace(strings.ToLower(b.Params["invert"])) {
	case "1", "true", "yes", "是", "开启":
		opts.Invert = true
	}
	return opts
}

func clampOLEDImageOptions(opts OLEDImageOptions) OLEDImageOptions {
	if opts.Width <= 0 {
		opts.Width = 128
	}
	if opts.Height <= 0 {
		opts.Height = 64
	}
	if opts.Width > oledImageMaxWidth {
		opts.Width = oledImageMaxWidth
	}
	if opts.Height > oledImageMaxHeight {
		opts.Height = oledImageMaxHeight
	}
	if opts.X < 0 {
		opts.X = 0
	}
	if opts.Y < 0 {
		opts.Y = 0
	}
	if opts.Threshold < 0 {
		opts.Threshold = 0
	}
	if opts.Threshold > 255 {
		opts.Threshold = 255
	}
	switch opts.Dither {
	case "有序抖动", "Floyd-Steinberg":
	default:
		opts.Dither = "阈值"
	}
	switch opts.Fit {
	case "拉伸", "裁剪":
	default:
		opts.Fit = "适应"
	}
	if opts.AlphaBg != "白底" {
		opts.AlphaBg = "黑底"
	}
	return opts
}

func oledImageBoolParam(v bool) string {
	if v {
		return "1"
	}
	return "0"
}

// DecodeOLEDImageSource decodes PNG/JPEG/GIF/BMP data and returns a normalized
// RGBA source (max 256px on the longest side) plus PNG bytes for storing in the
// project. The original dimensions are returned for UI display.
func DecodeOLEDImageSource(raw []byte) (*image.RGBA, []byte, int, int, error) {
	if len(raw) == 0 {
		return nil, nil, 0, 0, errors.New("图片文件为空")
	}
	if len(raw) > oledImageMaxBytes {
		return nil, nil, 0, 0, errors.New("图片过大（超过 10MB），请先压缩后再上传")
	}
	cfg, _, err := image.DecodeConfig(bytes.NewReader(raw))
	if err != nil {
		return nil, nil, 0, 0, errors.New("无法识别图片格式，请使用 PNG / JPG / GIF / BMP")
	}
	if cfg.Width <= 0 || cfg.Height <= 0 {
		return nil, nil, 0, 0, errors.New("图片尺寸无效")
	}
	if cfg.Width > oledImageMaxInput || cfg.Height > oledImageMaxInput {
		return nil, nil, 0, 0, fmt.Errorf("图片尺寸过大（%dx%d），请缩小到 %d 像素以内", cfg.Width, cfg.Height, oledImageMaxInput)
	}
	src, _, err := image.Decode(bytes.NewReader(raw))
	if err != nil {
		return nil, nil, 0, 0, errors.New("图片解码失败：" + err.Error())
	}
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	if w <= 0 || h <= 0 {
		return nil, nil, 0, 0, errors.New("图片尺寸无效")
	}
	rgba := image.NewRGBA(image.Rect(0, 0, w, h))
	stdDraw.Draw(rgba, rgba.Bounds(), src, b.Min, stdDraw.Src)
	// Normalize very large pictures so the .tilemcu project stays compact.
	maxSide := w
	if h > maxSide {
		maxSide = h
	}
	if maxSide > oledImageSourceMax {
		scale := float64(oledImageSourceMax) / float64(maxSide)
		nw := int(math.Round(float64(w) * scale))
		nh := int(math.Round(float64(h) * scale))
		if nw < 1 {
			nw = 1
		}
		if nh < 1 {
			nh = 1
		}
		dst := image.NewRGBA(image.Rect(0, 0, nw, nh))
		xdraw.CatmullRom.Scale(dst, dst.Bounds(), rgba, rgba.Bounds(), xdraw.Src, nil)
		rgba = dst
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, rgba); err != nil {
		return nil, nil, 0, 0, errors.New("图片保存编码失败：" + err.Error())
	}
	return rgba, buf.Bytes(), w, h, nil
}

func decodeOLEDImageSourceBase64(raw string) (*image.RGBA, []byte, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, nil, errors.New("图片块没有已保存的源图，请重新上传图片")
	}
	data, err := base64.StdEncoding.DecodeString(raw)
	if err != nil {
		return nil, nil, errors.New("工程内保存的图片数据损坏")
	}
	img, pngBytes, _, _, err := DecodeOLEDImageSource(data)
	if err != nil {
		return nil, nil, err
	}
	return img, pngBytes, nil
}

func resizeOLEDRGBA(src *image.RGBA, dw, dh int) *image.RGBA {
	if dw < 1 {
		dw = 1
	}
	if dh < 1 {
		dh = 1
	}
	dst := image.NewRGBA(image.Rect(0, 0, dw, dh))
	xdraw.CatmullRom.Scale(dst, dst.Bounds(), src, src.Bounds(), xdraw.Src, nil)
	return dst
}

func fitOLEDRGBA(src *image.RGBA, w, h int, fit string) *image.RGBA {
	out := image.NewRGBA(image.Rect(0, 0, w, h))
	sw, sh := src.Bounds().Dx(), src.Bounds().Dy()
	if sw <= 0 || sh <= 0 {
		return out
	}
	switch fit {
	case "拉伸":
		return resizeOLEDRGBA(src, w, h)
	case "裁剪":
		scale := math.Max(float64(w)/float64(sw), float64(h)/float64(sh))
		dw := int(math.Round(float64(sw) * scale))
		dh := int(math.Round(float64(sh) * scale))
		if dw < w {
			dw = w
		}
		if dh < h {
			dh = h
		}
		tmp := resizeOLEDRGBA(src, dw, dh)
		ox := (dw - w) / 2
		oy := (dh - h) / 2
		stdDraw.Draw(out, out.Bounds(), tmp, image.Pt(ox, oy), stdDraw.Src)
		return out
	default: // 适应：完整显示并居中，空白处透明
		scale := math.Min(float64(w)/float64(sw), float64(h)/float64(sh))
		dw := int(math.Round(float64(sw) * scale))
		dh := int(math.Round(float64(sh) * scale))
		if dw < 1 {
			dw = 1
		}
		if dh < 1 {
			dh = 1
		}
		if dw > w {
			dw = w
		}
		if dh > h {
			dh = h
		}
		tmp := resizeOLEDRGBA(src, dw, dh)
		ox := (w - dw) / 2
		oy := (h - dh) / 2
		stdDraw.Draw(out, image.Rect(ox, oy, ox+dw, oy+dh), tmp, image.Pt(0, 0), stdDraw.Src)
		return out
	}
}

var oledBayer4 = [4][4]int{
	{0, 8, 2, 10},
	{12, 4, 14, 6},
	{3, 11, 1, 9},
	{15, 7, 13, 5},
}

// ProcessOLEDImage converts a source image to a packed 1-bit bitmap. Format:
// row-major, MSB first, stride = (width+7)/8, bit 1 = pixel lit on OLED.
func ProcessOLEDImage(src *image.RGBA, opts OLEDImageOptions) ([]byte, int, int, error) {
	if src == nil {
		return nil, 0, 0, errors.New("缺少源图片")
	}
	opts = clampOLEDImageOptions(opts)
	w, h := opts.Width, opts.Height
	fitted := fitOLEDRGBA(src, w, h, opts.Fit)
	gray := make([]float64, w*h)
	whiteBg := opts.AlphaBg == "白底"
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			r, g, b, a := fitted.At(x, y).RGBA()
			lum := (299*uint64(r) + 587*uint64(g) + 114*uint64(b)) / 1000
			if whiteBg {
				lum += 65535 - uint64(a)
				if lum > 65535 {
					lum = 65535
				}
			}
			gray[y*w+x] = float64(lum) * 255.0 / 65535.0
		}
	}
	bits := make([]byte, w*h)
	thr := float64(opts.Threshold)
	switch opts.Dither {
	case "有序抖动":
		for y := 0; y < h; y++ {
			for x := 0; x < w; x++ {
				adj := gray[y*w+x] + (float64(oledBayer4[y%4][x%4])/16.0-0.5)*64.0
				if adj >= thr {
					bits[y*w+x] = 1
				}
			}
		}
	case "Floyd-Steinberg":
		for y := 0; y < h; y++ {
			for x := 0; x < w; x++ {
				idx := y*w + x
				old := gray[idx]
				on := old >= thr
				var nv float64
				if on {
					nv = 255
					bits[idx] = 1
				}
				err := old - nv
				if x+1 < w {
					gray[idx+1] += err * 7 / 16
				}
				if y+1 < h {
					if x > 0 {
						gray[idx+w-1] += err * 3 / 16
					}
					gray[idx+w] += err * 5 / 16
					if x+1 < w {
						gray[idx+w+1] += err * 1 / 16
					}
				}
			}
		}
	default:
		for i, v := range gray {
			if v >= thr {
				bits[i] = 1
			}
		}
	}
	if opts.Invert {
		for i := range bits {
			bits[i] ^= 1
		}
	}
	stride := (w + 7) / 8
	data := make([]byte, stride*h)
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			if bits[y*w+x] != 0 {
				data[y*stride+x/8] |= 1 << uint(7-x%8)
			}
		}
	}
	return data, w, h, nil
}

func OLEDImageDataFromBits(data []byte, w, h int) []byte {
	// data is already packed row-major MSB first; return a copy so callers can
	// safely modify params without aliasing.
	return append([]byte(nil), data...)
}

func FormatOLEDImageHex(data []byte) string {
	if len(data) == 0 {
		return ""
	}
	var b strings.Builder
	for i, v := range data {
		if i > 0 {
			b.WriteString(", ")
		}
		b.WriteString(fmt.Sprintf("0x%02X", v))
	}
	return b.String()
}

func ParseOLEDImageHex(s string) ([]byte, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil, errors.New("空数组")
	}
	fields := strings.FieldsFunc(s, func(r rune) bool {
		return r == ',' || r == ';' || unicode.IsSpace(r)
	})
	out := make([]byte, 0, len(fields))
	for _, f := range fields {
		f = strings.TrimSpace(f)
		f = strings.TrimPrefix(f, "0x")
		f = strings.TrimPrefix(f, "0X")
		if f == "" {
			continue
		}
		v, err := strconv.ParseUint(f, 16, 8)
		if err != nil {
			return nil, fmt.Errorf("无效的十六进制数据 %q", f)
		}
		out = append(out, byte(v))
	}
	if len(out) == 0 {
		return nil, errors.New("空数组")
	}
	return out, nil
}

// ApplyOLEDImageToBlock stores the source picture, options and generated array
// in the block params. The array is what codegen exports; src keeps the image
// re-editable.
func ApplyOLEDImageToBlock(b *Block, opts OLEDImageOptions, srcPNG []byte, srcW, srcH int, data []byte) {
	if b == nil {
		return
	}
	if b.Params == nil {
		b.Params = map[string]string{}
	}
	opts = clampOLEDImageOptions(opts)
	b.Params["width"] = strconv.Itoa(opts.Width)
	b.Params["height"] = strconv.Itoa(opts.Height)
	b.Params["x"] = strconv.Itoa(opts.X)
	b.Params["y"] = strconv.Itoa(opts.Y)
	b.Params["threshold"] = strconv.Itoa(opts.Threshold)
	b.Params["dither"] = opts.Dither
	b.Params["fit"] = opts.Fit
	b.Params["bg"] = opts.AlphaBg
	b.Params["invert"] = oledImageBoolParam(opts.Invert)
	if srcPNG != nil {
		b.Params["src"] = base64.StdEncoding.EncodeToString(srcPNG)
	}
	if srcW > 0 {
		b.Params["srcw"] = strconv.Itoa(srcW)
	}
	if srcH > 0 {
		b.Params["srch"] = strconv.Itoa(srcH)
	}
	b.Params["data"] = FormatOLEDImageHex(data)
}

// RefreshOLEDImageBlock regenerates the stored array from the saved source
// picture and current option params (e.g. after editing invert/threshold in
// the inspector). Returns false when the block has no usable source.
func RefreshOLEDImageBlock(b *Block) bool {
	if b == nil || b.Type != "oled.image" {
		return false
	}
	raw := strings.TrimSpace(b.Params["src"])
	if raw == "" {
		return false
	}
	src, _, err := decodeOLEDImageSourceBase64(raw)
	if err != nil {
		return false
	}
	opts := parseOLEDImageOptions(b)
	data, _, _, err := ProcessOLEDImage(src, opts)
	if err != nil {
		return false
	}
	b.Params["data"] = FormatOLEDImageHex(data)
	return true
}

func sanitizeOLEDImageSymbol(raw string, fallback string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		s = fallback
	}
	var b strings.Builder
	for i, r := range s {
		if r == '_' || (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (i > 0 && r >= '0' && r <= '9') {
			b.WriteRune(r)
		} else if i == 0 && r >= '0' && r <= '9' {
			b.WriteByte('_')
			b.WriteRune(r)
		} else if r >= '0' && r <= '9' {
			b.WriteRune(r)
		} else if r == '-' || r == ' ' || r == '.' {
			b.WriteByte('_')
		}
	}
	out := b.String()
	out = strings.Trim(out, "_")
	if out == "" {
		out = fallback
	}
	if out[0] >= '0' && out[0] <= '9' {
		out = "_" + out
	}
	if cKeywords[out] {
		out += "_img"
	}
	return out
}

// oledImageBlockData returns the packed array for a block, preferring the
// stored generated array and falling back to regenerating it from src.
func oledImageBlockData(b *Block) ([]byte, int, int, error) {
	if b == nil {
		return nil, 0, 0, errors.New("图片块为空")
	}
	opts := clampOLEDImageOptions(parseOLEDImageOptions(b))
	w, h := opts.Width, opts.Height
	want := ((w + 7) / 8) * h
	if data, err := ParseOLEDImageHex(b.Params["data"]); err == nil && (len(data) == want || len(data) > 0) {
		if len(data) != want {
			// Keep the array only if it is still a plausible bitmap; prefer
			// regenerating from the stored source when dimensions changed.
			if raw := strings.TrimSpace(b.Params["src"]); raw != "" {
				if src, _, e := decodeOLEDImageSourceBase64(raw); e == nil {
					if d2, w2, h2, e2 := ProcessOLEDImage(src, opts); e2 == nil {
						return d2, w2, h2, nil
					}
				}
			}
		}
		return data, w, h, nil
	}
	if raw := strings.TrimSpace(b.Params["src"]); raw != "" {
		src, _, err := decodeOLEDImageSourceBase64(raw)
		if err != nil {
			return nil, 0, 0, err
		}
		return ProcessOLEDImage(src, opts)
	}
	return nil, 0, 0, errors.New("图片块还没有上传图片")
}

func oledImageBlockPreview(b *Block, scale int) image.Image {
	data, w, h, err := oledImageBlockData(b)
	if err != nil || w <= 0 || h <= 0 {
		return nil
	}
	return RenderOLEDBitmapPreview(data, w, h, scale)
}

func RenderOLEDBitmapPreview(data []byte, w, h, scale int) image.Image {
	if scale < 1 {
		scale = 1
	}
	if w <= 0 || h <= 0 {
		return nil
	}
	stride := (w + 7) / 8
	img := image.NewRGBA(image.Rect(0, 0, w*scale, h*scale))
	bg := color.RGBA{8, 14, 24, 255}
	fg := color.RGBA{214, 244, 255, 255}
	outStride := img.Stride
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			on := false
			idx := y*stride + x/8
			if idx < len(data) {
				on = (data[idx]>>uint(7-x%8))&1 != 0
			}
			c := bg
			if on {
				c = fg
			}
			for sy := 0; sy < scale; sy++ {
				row := (y*scale+sy)*outStride + x*scale*4
				for sx := 0; sx < scale; sx++ {
					off := row + sx*4
					img.Pix[off] = c.R
					img.Pix[off+1] = c.G
					img.Pix[off+2] = c.B
					img.Pix[off+3] = c.A
				}
			}
		}
	}
	return img
}

const (
	oledDisplayDefaultWidth  = 128
	oledDisplayDefaultHeight = 64
	oledDisplayMaxWidth      = 512
	oledDisplayMaxHeight     = 512
)

func parseOLEDDisplayDimension(raw string, fallback, maxVal int) int {
	n, err := strconv.Atoi(strings.TrimSpace(raw))
	if err != nil || n <= 0 {
		return fallback
	}
	if maxVal > 0 && n > maxVal {
		return maxVal
	}
	return n
}

func oledDisplaySizeForBlock(p *Project, b *Block) (int, int) {
	w, h := oledDisplayDefaultWidth, oledDisplayDefaultHeight
	if p == nil {
		return w, h
	}
	inst := ""
	if b != nil {
		inst = strings.TrimSpace(b.Params["instance"])
	}
	var firstW, firstH int
	foundFirst := false
	for _, r := range p.Routines {
		for _, raw := range r.Blocks {
			initBlock := oledEffectiveInitBlock(raw)
			if initBlock == nil {
				continue
			}
			iw := parseOLEDDisplayDimension(initBlock.Params["width"], oledDisplayDefaultWidth, oledDisplayMaxWidth)
			ih := parseOLEDDisplayDimension(initBlock.Params["height"], oledDisplayDefaultHeight, oledDisplayMaxHeight)
			if !foundFirst {
				firstW, firstH, foundFirst = iw, ih, true
			}
			if inst == "" || strings.TrimSpace(initBlock.Params["instance"]) == inst {
				return iw, ih
			}
		}
	}
	if foundFirst {
		return firstW, firstH
	}
	return w, h
}

// oledFramebufferSizeForProject returns the largest OLED resolution declared by
// any oled.init block. The generated driver uses these values as compile-time
// framebuffer dimensions instead of hard-coding 128x64.
func oledFramebufferSizeForProject(p *Project) (int, int) {
	w, h := oledDisplayDefaultWidth, oledDisplayDefaultHeight
	if p == nil {
		return w, h
	}
	for _, r := range p.Routines {
		for _, raw := range r.Blocks {
			initBlock := oledEffectiveInitBlock(raw)
			if initBlock == nil {
				continue
			}
			iw := parseOLEDDisplayDimension(initBlock.Params["width"], oledDisplayDefaultWidth, oledDisplayMaxWidth)
			ih := parseOLEDDisplayDimension(initBlock.Params["height"], oledDisplayDefaultHeight, oledDisplayMaxHeight)
			if iw > w {
				w = iw
			}
			if ih > h {
				h = ih
			}
		}
	}
	return w, h
}

func oledPreviewScaleForSize(w, h int) int {
	if w <= 0 || h <= 0 {
		return 2
	}
	scale := 4
	if v := 320 / w; v < scale {
		scale = v
	}
	if v := 240 / h; v < scale {
		scale = v
	}
	if scale < 1 {
		scale = 1
	}
	return scale
}

func oledTextPreviewContent(b *Block) (string, bool) {
	b = oledEffectiveShowBlock(b)
	if b == nil {
		return "", false
	}
	mode := strings.TrimSpace(b.Params["mode"])
	if oledShowIsMultiline(b) {
		raw := b.Params["text"]
		trimmed := strings.TrimSpace(raw)
		if trimmed == "" {
			return "", false
		}
		if len(trimmed) >= 2 && ((trimmed[0] == '"' && trimmed[len(trimmed)-1] == '"') || (trimmed[0] == '\'' && trimmed[len(trimmed)-1] == '\'')) {
			return oledMultilineLiteralText(raw), false
		}
		if mode == "动态文本" {
			if lit, ok := oledDynamicTextLiteral(b); ok {
				return lit, false
			}
			return trimmed, true
		}
		if mode == "数字" {
			if _, err := strconv.Atoi(trimmed); err == nil {
				return trimmed, false
			}
			return "0", true
		}
		return oledMultilineLiteralText(raw), false
	}
	raw := strings.TrimSpace(b.Params["text"])
	if raw == "" {
		return "", false
	}
	if len(raw) >= 2 && ((raw[0] == '"' && raw[len(raw)-1] == '"') || (raw[0] == '\'' && raw[len(raw)-1] == '\'')) {
		lit, _ := oledLiteralText(raw)
		return lit, false
	}
	if mode == "文本" {
		lit, _ := oledLiteralText(raw)
		return lit, false
	}
	if oledValueIsExpression(raw, mode) {
		if mode == "动态文本" {
			if lit, ok := oledDynamicTextLiteral(b); ok {
				return lit, false
			}
			return raw, true
		}
		if _, err := strconv.Atoi(raw); err == nil {
			return raw, false
		}
		return "0", true
	}
	lit, _ := oledLiteralText(raw)
	return lit, false
}

// RenderOLEDTextPreview simulates what an oled.show block writes to a fresh
// screen, using the same glyph tables as codegen.
func RenderOLEDTextPreview(p *Project, b *Block, scale int) image.Image {
	b = oledEffectiveShowBlock(b)
	if b == nil {
		return nil
	}
	if scale < 1 {
		scale = 1
	}
	w, h := oledDisplaySizeForBlock(p, b)
	on := make([]bool, w*h)
	text, _ := oledTextPreviewContent(b)
	fontKey := oledFontKey(b.Params["font"])
	line := cIntValue(b.Params["line"], 1)
	if line < 1 {
		line = 1
	}
	rowH := fontKey
	y := (line - 1) * rowH
	if y+rowH > h {
		y = h - rowH
	}
	if y < 0 {
		y = 0
	}
	startX := cIntValue(b.Params["col"], 0)
	if startX < 0 {
		startX = 0
	}
	lines := strings.Split(strings.ReplaceAll(strings.ReplaceAll(text, "\r\n", "\n"), "\r", "\n"), "\n")
	for li, lineText := range lines {
		rowY := y + li*rowH
		if rowY+rowH > h {
			break
		}
		x := 0
		if li == 0 {
			x = startX
		}
		for _, r := range lineText {
			if r == '\t' {
				x += 36
				if x >= w {
					break
				}
				continue
			}
			if r == ' ' {
				x += 9
				if x >= w {
					break
				}
				continue
			}
			g := oledGlyphForProject(p, fontKey, r)
			if g.W <= 0 || g.H <= 0 {
				continue
			}
			if x+g.W > w {
				break
			}
			for gy := 0; gy < g.H; gy++ {
				for gx := 0; gx < g.W; gx++ {
					idx := gy*g.BPR + gx/8
					if idx >= len(g.Pix) {
						continue
					}
					if (g.Pix[idx]>>uint(7-gx%8))&1 == 0 {
						continue
					}
					px := x + gx
					py := rowY + gy
					if px >= 0 && px < w && py >= 0 && py < h {
						on[py*w+px] = true
					}
				}
			}
			x += g.W + 1
		}
	}
	img := image.NewRGBA(image.Rect(0, 0, w*scale, h*scale))
	bg := color.RGBA{8, 14, 24, 255}
	fg := color.RGBA{214, 244, 255, 255}
	// Write the RGBA backing store directly instead of calling SetRGBA for
	// every scaled pixel. Besides avoiding interface bounds checks, each source
	// pixel is written once with its final background/foreground colour.
	outStride := img.Stride
	for py := 0; py < h; py++ {
		for px := 0; px < w; px++ {
			c := bg
			if on[py*w+px] {
				c = fg
			}
			for sy := 0; sy < scale; sy++ {
				row := (py*scale+sy)*outStride + px*scale*4
				for sx := 0; sx < scale; sx++ {
					off := row + sx*4
					img.Pix[off] = c.R
					img.Pix[off+1] = c.G
					img.Pix[off+2] = c.B
					img.Pix[off+3] = c.A
				}
			}
		}
	}
	return img
}

// oledImageDraft is the UI-side editable state for the image import/bitmap
// preview modal. Keeping it separate from Block.Params lets 取消 discard edits.
type oledImageDraft struct {
	BlockID   string
	Src       *image.RGBA
	SrcPNG    []byte
	OrigW     int
	OrigH     int
	Width     float64
	Height    float64
	X         float64
	Y         float64
	Threshold float64
	Dither    string
	Fit       string
	Bg        string
	Invert    bool
	Symbol    string
	Err       string
	Picking   bool
}

// collectOLEDImages scans all routines, validates every oled.image block and
// assigns a unique C symbol for its generated bitmap array.
func (g *genCtx) collectOLEDImages(p *Project) {
	g.oledImages = nil
	g.oledImageByBlock = map[string]*oledImageGenAsset{}
	if p == nil {
		return
	}
	used := map[string]int{}
	idx := 0
	for _, r := range p.Routines {
		for _, raw := range r.Blocks {
			b := expandModelBlock(raw)
			if b.Type != "oled.image" {
				continue
			}
			idx++
			data, w, h, err := oledImageBlockData(b)
			if err != nil {
				g.warn("OLED 图片块「" + BlockLabel(b, p) + "」：" + err.Error() + "，已跳过生成图片数据")
				continue
			}
			opts := clampOLEDImageOptions(parseOLEDImageOptions(b))
			base := sanitizeOLEDImageSymbol(b.Params["symbol"], fmt.Sprintf("oled_img_%d", idx))
			sym := base
			if used[base] > 0 {
				for n := 2; ; n++ {
					cand := fmt.Sprintf("%s_%d", base, n)
					if used[cand] == 0 {
						sym = cand
						break
					}
				}
				g.warn(fmt.Sprintf("OLED 图片数组名 %s 重复，已自动改为 %s", base, sym))
			}
			used[base]++
			used[sym]++
			asset := &oledImageGenAsset{
				BlockID: b.ID,
				Symbol:  sym,
				X:       opts.X,
				Y:       opts.Y,
				W:       w,
				H:       h,
				Data:    data,
			}
			g.oledImages = append(g.oledImages, asset)
			g.oledImageByBlock[b.ID] = asset
		}
	}
}

// oledImageGeneratedFiles emits Core/Inc/oled_image.h and Core/Src/oled_image.c
// containing every image block's generated 1-bit array.
func (g *genCtx) oledImageGeneratedFiles() []GeneratedFile {
	if g == nil || len(g.oledImages) == 0 {
		return nil
	}
	var h strings.Builder
	h.WriteString("/* OLED 图片点阵数据（TileMCU 图片取模生成） */\n")
	h.WriteString("#ifndef OLED_IMAGE_H\n#define OLED_IMAGE_H\n\n")
	h.WriteString("#include <stdint.h>\n\n")
	for _, a := range g.oledImages {
		h.WriteString(fmt.Sprintf("/* %s: %dx%d, 1-bit 逐行式 MSB 在左 */\n", a.Symbol, a.W, a.H))
		h.WriteString(fmt.Sprintf("#define %s_WIDTH %d\n", strings.ToUpper(a.Symbol), a.W))
		h.WriteString(fmt.Sprintf("#define %s_HEIGHT %d\n", strings.ToUpper(a.Symbol), a.H))
		h.WriteString(fmt.Sprintf("extern const unsigned char %s[%d];\n\n", a.Symbol, len(a.Data)))
	}
	h.WriteString("#endif /* OLED_IMAGE_H */\n")

	var c strings.Builder
	c.WriteString("/* OLED 图片点阵数据（TileMCU 图片取模生成，勿手动改写） */\n")
	c.WriteString("#include \"oled_image.h\"\n\n")
	for _, a := range g.oledImages {
		c.WriteString(fmt.Sprintf("/* %dx%d · 逐行式 · MSB 在左 · stride=%d */\n", a.W, a.H, (a.W+7)/8))
		c.WriteString(fmt.Sprintf("const unsigned char %s[%d] = {\n", a.Symbol, len(a.Data)))
		for i, v := range a.Data {
			if i%16 == 0 {
				c.WriteString("    ")
			}
			c.WriteString(fmt.Sprintf("0x%02X", v))
			if i != len(a.Data)-1 {
				c.WriteString(", ")
			}
			if i%16 == 15 || i == len(a.Data)-1 {
				c.WriteString("\n")
			}
		}
		c.WriteString("};\n\n")
	}
	return []GeneratedFile{
		{Path: "Core/Inc/oled_image.h", Content: h.String()},
		{Path: "Core/Src/oled_image.c", Content: c.String()},
	}
}

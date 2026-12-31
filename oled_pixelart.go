package main

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math"
	"strconv"
	"strings"
)

// oledPixelGlyphSpec is a custom 8x8 / 16x16 glyph drawn in the pixel art
// board and stored on an oled.font_pixel block. Data is 1-bit row-major,
// MSB-first, with bit 1 meaning a lit OLED pixel.
type oledPixelGlyphSpec struct {
	R       rune
	FontKey int
	W       int
	H       int
	Data    []byte
}

func oledPixelFontSizeFromParam(raw string) (w, h, fontKey int) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "8x8", "8":
		return 8, 8, 8
	default:
		return 16, 16, 16
	}
}

func oledPixelFontChar(raw string) (rune, bool) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return 0, false
	}
	for _, r := range s {
		if r == '\n' || r == '\r' || r == '\t' {
			continue
		}
		return r, true
	}
	return 0, false
}

func parseOLEDPixelFontBlock(b *Block) (oledPixelGlyphSpec, bool) {
	var spec oledPixelGlyphSpec
	if b == nil || b.Type != "oled.font_pixel" {
		return spec, false
	}
	r, ok := oledPixelFontChar(b.Params["char"])
	if !ok {
		return spec, false
	}
	w, h, fk := oledPixelFontSizeFromParam(b.Params["size"])
	data, err := ParseOLEDImageHex(b.Params["data"])
	if err != nil || len(data) != ((w+7)/8)*h {
		return spec, false
	}
	spec = oledPixelGlyphSpec{R: r, FontKey: fk, W: w, H: h, Data: data}
	return spec, true
}

// oledCustomGlyphFor returns the last drawn pixel-art glyph matching the given
// font size and rune, so it can override the built-in glyph table.
func oledCustomGlyphFor(p *Project, fontKey int, r rune) (oledGlyph, bool) {
	if p == nil {
		return oledGlyph{}, false
	}
	var out oledGlyph
	found := false
	for _, rt := range p.Routines {
		for _, raw := range rt.Blocks {
			b := expandModelBlock(raw)
			spec, ok := parseOLEDPixelFontBlock(b)
			if !ok || spec.FontKey != fontKey || spec.R != r {
				continue
			}
			out = oledGlyph{
				R:   r,
				W:   spec.W,
				H:   spec.H,
				BPR: (spec.W + 7) / 8,
				Pix: append([]byte(nil), spec.Data...),
			}
			found = true
		}
	}
	return out, found
}

func oledGlyphForProject(p *Project, fontKey int, r rune) oledGlyph {
	if custom, ok := oledCustomGlyphFor(p, fontKey, r); ok {
		return custom
	}
	return buildOLEDGlyph(fontKey, r)
}

func oledPixelDataFromBools(pix []bool, w, h int) []byte {
	if w <= 0 || h <= 0 {
		return nil
	}
	stride := (w + 7) / 8
	out := make([]byte, stride*h)
	for y := 0; y < h; y++ {
		row := y * stride
		for x := 0; x < w; x++ {
			idx := y*w + x
			if idx < 0 || idx >= len(pix) || !pix[idx] {
				continue
			}
			out[row+x/8] |= 1 << uint(7-x%8)
		}
	}
	return out
}

func oledPixelBoolsFromData(data []byte, w, h int) []bool {
	if w <= 0 || h <= 0 {
		return nil
	}
	pix := make([]bool, w*h)
	stride := (w + 7) / 8
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			idx := y*stride + x/8
			if idx >= 0 && idx < len(data) {
				pix[y*w+x] = (data[idx]>>uint(7-x%8))&1 != 0
			}
		}
	}
	return pix
}

func oledPixelResize(pix []bool, oldW, oldH, newW, newH int) []bool {
	if newW < 1 {
		newW = 1
	}
	if newH < 1 {
		newH = 1
	}
	if oldW < 0 {
		oldW = 0
	}
	if oldH < 0 {
		oldH = 0
	}
	out := make([]bool, newW*newH)
	copyW := oldW
	if copyW > newW {
		copyW = newW
	}
	copyH := oldH
	if copyH > newH {
		copyH = newH
	}
	for y := 0; y < copyH; y++ {
		for x := 0; x < copyW; x++ {
			src := y*oldW + x
			if src >= 0 && src < len(pix) {
				out[y*newW+x] = pix[src]
			}
		}
	}
	return out
}

func oledPixelPNG(pix []bool, w, h int) ([]byte, error) {
	if w <= 0 || h <= 0 {
		return nil, errors.New("画板尺寸无效")
	}
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	off := color.RGBA{0, 0, 0, 255}
	on := color.RGBA{255, 255, 255, 255}
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			c := off
			idx := y*w + x
			if idx >= 0 && idx < len(pix) && pix[idx] {
				c = on
			}
			img.SetRGBA(x, y, c)
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// pixelArtDraft is the modal-local state for the pixel art board. It is kept
// separate from Block.Params so Cancel discards edits cleanly.
type pixelArtDraft struct {
	BlockID string
	Mode    string // "font" or "image"
	W, H    int
	Width   float64 // image mode sliders (kept in sync with W/H)
	Height  float64
	Pixels  []bool
	Char    string
	Size    string // font mode: "16x16" / "8x8"
	Symbol  string
	Tool    string // "点亮" or "熄灭"
	Err     string
}

func (d *pixelArtDraft) clampSize() {
	if d.W < 1 {
		d.W = 1
	}
	if d.H < 1 {
		d.H = 1
	}
	if d.W > oledImageMaxWidth {
		d.W = oledImageMaxWidth
	}
	if d.H > oledImageMaxHeight {
		d.H = oledImageMaxHeight
	}
}

func (d *pixelArtDraft) resizeTo(nw, nh int) {
	if d == nil {
		return
	}
	if nw < 1 {
		nw = 1
	}
	if nh < 1 {
		nh = 1
	}
	if nw > oledImageMaxWidth {
		nw = oledImageMaxWidth
	}
	if nh > oledImageMaxHeight {
		nh = oledImageMaxHeight
	}
	oldW, oldH := d.W, d.H
	if oldW < 1 {
		oldW = nw
	}
	if oldH < 1 {
		oldH = nh
	}
	d.Pixels = oledPixelResize(d.Pixels, oldW, oldH, nw, nh)
	d.W, d.H = nw, nh
	d.Width, d.Height = float64(nw), float64(nh)
	if d.Mode == "font" {
		if nw == 8 && nh == 8 {
			d.Size = "8x8"
		} else {
			d.Size = "16x16"
		}
	}
}

func (d *pixelArtDraft) ensurePixels() {
	if d == nil {
		return
	}
	if d.W < 1 {
		d.W = 16
	}
	if d.H < 1 {
		d.H = 16
	}
	d.clampSize()
	if len(d.Pixels) != d.W*d.H {
		d.Pixels = oledPixelResize(d.Pixels, d.W, d.H, d.W, d.H)
	}
	if d.Tool == "" {
		d.Tool = "点亮"
	}
}

func (d *pixelArtDraft) data() []byte {
	if d == nil {
		return nil
	}
	d.ensurePixels()
	return oledPixelDataFromBools(d.Pixels, d.W, d.H)
}

func (d *pixelArtDraft) preview(scale int) image.Image {
	if d == nil {
		return nil
	}
	return RenderOLEDBitmapPreview(d.data(), d.W, d.H, scale)
}

func oledPixelArrayPreview(name string, data []byte) string {
	name = sanitizeOLEDImageSymbol(name, "oled_pixel_font")
	var b strings.Builder
	b.WriteString(fmt.Sprintf("const unsigned char %s[%d] = {\n", name, len(data)))
	for i, v := range data {
		if i%16 == 0 {
			b.WriteString("    ")
		}
		b.WriteString(fmt.Sprintf("0x%02X", v))
		if i != len(data)-1 {
			b.WriteString(", ")
		}
		if i%16 == 15 || i == len(data)-1 {
			b.WriteString("\n")
		}
	}
	b.WriteString("};")
	return b.String()
}

func oledPixelFontSymbol(r rune, size string) string {
	name := fmt.Sprintf("pixel_%04x", r)
	if strings.TrimSpace(size) == "8x8" {
		name += "_8x8"
	} else {
		name += "_16x16"
	}
	return sanitizeOLEDImageSymbol(name, "pixel_glyph")
}

func parsePixelArtFloat(v float64, fallback int) int {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return fallback
	}
	n := int(math.Round(v))
	if n < 1 {
		return fallback
	}
	return n
}

func pixelArtIntParam(raw string, fallback int) int {
	if n, err := strconv.Atoi(strings.TrimSpace(raw)); err == nil {
		return n
	}
	return fallback
}
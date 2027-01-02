//go:build !js

package app

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"unicode/utf16"

	"golang.org/x/image/draw"
	"golang.org/x/image/font"
	"golang.org/x/image/font/sfnt"
	"golang.org/x/image/math/fixed"
)

// This file renders the pin / clock report as a real vector PDF with an
// embedded system Chinese font (Microsoft YaHei on Windows, with fallbacks).
// The older bitmap renderer in pdf_report.go remains as a no-system-font
// fallback for constrained environments such as browser/WASM builds.

const (
	pdfPageWidth  = 595.28 // A4 portrait, points
	pdfPageHeight = 841.89
	pdfMargin     = 36.0
	pdfContentW   = pdfPageWidth - 2*pdfMargin
	pdfBodyTop    = 72.0
	pdfBodyBottom = pdfPageHeight - 44.0
)

type pdfColor struct{ r, g, b float64 }

func pdfRGB(r, g, b uint8) pdfColor {
	return pdfColor{float64(r) / 255, float64(g) / 255, float64(b) / 255}
}

var (
	pdfInk         = pdfRGB(32, 36, 40)
	pdfMuted       = pdfRGB(96, 104, 112)
	pdfAccent      = pdfRGB(10, 104, 96)
	pdfHeaderBG    = pdfRGB(16, 92, 86)
	pdfHeaderInk   = pdfRGB(255, 255, 255)
	pdfRule        = pdfRGB(194, 205, 209)
	pdfWarn        = pdfRGB(165, 42, 42)
	pdfWarnBG      = pdfRGB(253, 242, 242)
	pdfAccentSoft  = pdfRGB(235, 246, 244)
	pdfRowAlt      = pdfRGB(248, 250, 251)
	pdfWhite       = pdfRGB(255, 255, 255)
	pdfBoxMuted    = pdfRGB(247, 249, 250)
	pdfHeaderLabel = pdfRGB(222, 239, 236)
)

// pdfLogoImage is the brand mark embedded into the PDF header/footer as a
// compressed RGB image XObject. iconPNG is embedded on desktop builds; in
// browser/WASM builds (where iconPNG is empty) the report uses the vector
// fallback logo instead.
type pdfLogoImage struct {
	width      int
	height     int
	compressed []byte
}

var (
	pdfLogoOnce   sync.Once
	pdfLogoLoaded *pdfLogoImage
)

func loadPDFLogoImage() *pdfLogoImage {
	pdfLogoOnce.Do(func() {
		if len(iconPNG) == 0 {
			return
		}
		src, err := png.Decode(bytes.NewReader(iconPNG))
		if err != nil {
			return
		}
		const size = 128
		dst := image.NewRGBA(image.Rect(0, 0, size, size))
		for y := 0; y < size; y++ {
			for x := 0; x < size; x++ {
				off := dst.PixOffset(x, y)
				dst.Pix[off] = 16
				dst.Pix[off+1] = 92
				dst.Pix[off+2] = 86
				dst.Pix[off+3] = 255
			}
		}
		draw.CatmullRom.Scale(dst, dst.Bounds(), src, src.Bounds(), draw.Over, nil)
		raw := make([]byte, 0, size*size*3)
		for y := 0; y < size; y++ {
			for x := 0; x < size; x++ {
				off := dst.PixOffset(x, y)
				raw = append(raw, dst.Pix[off], dst.Pix[off+1], dst.Pix[off+2])
			}
		}
		var comp bytes.Buffer
		zw := zlib.NewWriter(&comp)
		_, _ = zw.Write(raw)
		_ = zw.Close()
		pdfLogoLoaded = &pdfLogoImage{width: size, height: size, compressed: comp.Bytes()}
	})
	return pdfLogoLoaded
}

type reportGlyphInfo struct {
	gid   uint16
	width float64 // em fraction
}

type reportSystemFont struct {
	name       string
	pdfBase    string
	data       []byte
	face       *sfnt.Font
	ascent     float64 // 1000-unit font units
	descent    float64
	bbox       [4]float64
	mu         sync.Mutex
	cache      map[rune]reportGlyphInfo
	compressed []byte
	compOnce   sync.Once
	compErr    error
}

var (
	reportFontOnce   sync.Once
	reportFontLoaded *reportSystemFont
)

func reportFontCandidates() []struct {
	path  string
	index int
	name  string
	pdf   string
} {
	var out []struct {
		path  string
		index int
		name  string
		pdf   string
	}
	add := func(p string, idx int, name, pdf string) {
		if strings.TrimSpace(p) == "" {
			return
		}
		out = append(out, struct {
			path  string
			index int
			name  string
			pdf   string
		}{p, idx, name, pdf})
	}
	windowsFonts := []string{}
	if w := strings.TrimSpace(os.Getenv("WINDIR")); w != "" {
		windowsFonts = append(windowsFonts, filepath.Join(w, "Fonts"))
	}
	if sp := strings.TrimSpace(os.Getenv("SystemRoot")); sp != "" {
		windowsFonts = append(windowsFonts, filepath.Join(sp, "Fonts"))
	}
	windowsFonts = append(windowsFonts, `C:\Windows\Fonts`)
	for _, dir := range windowsFonts {
		add(filepath.Join(dir, "msyh.ttc"), 0, "Microsoft YaHei", "TileMCUYaHei")
		add(filepath.Join(dir, "msyh.ttf"), 0, "Microsoft YaHei", "TileMCUYaHei")
		add(filepath.Join(dir, "Deng.ttf"), 0, "DengXian", "TileMCUDengXian")
		add(filepath.Join(dir, "simhei.ttf"), 0, "SimHei", "TileMCUSimHei")
		add(filepath.Join(dir, "simsun.ttc"), 0, "SimSun", "TileMCUSimSun")
	}
	add("/System/Library/Fonts/PingFang.ttc", 0, "PingFang SC", "TileMCUPingFang")
	add("/System/Library/Fonts/STHeiti Light.ttc", 0, "STHeiti", "TileMCUHeiti")
	add("/Library/Fonts/Arial Unicode.ttf", 0, "Arial Unicode", "TileMCUArialUnicode")
	add("/usr/share/fonts/opentype/noto/NotoSansCJK-Regular.ttc", 0, "Noto Sans CJK SC", "TileMCUNoto")
	add("/usr/share/fonts/truetype/wqy/wqy-zenhei.ttc", 0, "WenQuanYi Zen Hei", "TileMCUWQY")
	add("/usr/share/fonts/truetype/wqy/wqy-microhei.ttc", 0, "WenQuanYi Micro Hei", "TileMCUWQYMicro")
	add("/usr/share/fonts/truetype/dejavu/DejaVuSans.ttf", 0, "DejaVu Sans", "TileMCUDejaVu")
	return out
}

func loadReportSystemFont() *reportSystemFont {
	reportFontOnce.Do(func() {
		for _, c := range reportFontCandidates() {
			if f := tryLoadReportFont(c.path, c.index, c.name, c.pdf); f != nil {
				reportFontLoaded = f
				return
			}
		}
	})
	return reportFontLoaded
}

func tryLoadReportFont(path string, faceIndex int, name, pdfBase string) *reportSystemFont {
	raw, err := os.ReadFile(path)
	if err != nil || len(raw) < 12 {
		return nil
	}
	data := raw
	if string(raw[:4]) == "ttcf" {
		faceData, err := extractTTFFace(raw, faceIndex)
		if err != nil {
			return nil
		}
		data = faceData
	}
	// Only TrueType outlines (glyf) are embedded via /FontFile2. Reject OTF/CFF.
	sf, err := sfnt.Parse(data)
	if err != nil {
		return nil
	}
	var b sfnt.Buffer
	if gid, err := sf.GlyphIndex(&b, '报'); err != nil || gid == 0 {
		return nil
	}
	if gid, err := sf.GlyphIndex(&b, 'A'); err != nil || gid == 0 {
		return nil
	}
	f := &reportSystemFont{
		name:    name,
		pdfBase: pdfBase,
		data:    data,
		face:    sf,
		cache:   map[rune]reportGlyphInfo{},
	}
	ppem := fixed.I(1000)
	if bounds, err := sf.Bounds(&b, ppem, font.HintingNone); err == nil {
		f.bbox = [4]float64{
			float64(bounds.Min.X) / 64,
			float64(bounds.Min.Y) / 64,
			float64(bounds.Max.X) / 64,
			float64(bounds.Max.Y) / 64,
		}
	} else {
		f.bbox = [4]float64{-200, -300, 1200, 1100}
	}
	if m, err := sf.Metrics(&b, ppem, font.HintingNone); err == nil {
		f.ascent = float64(m.Ascent) / 64
		f.descent = float64(m.Descent) / 64
	} else {
		f.ascent = 880
		f.descent = -120
	}
	if f.ascent <= 0 {
		f.ascent = 880
	}
	if f.descent > 0 {
		f.descent = -f.descent
	}
	return f
}

// extractTTFFace copies one face out of a TrueType Collection into a standalone
// sfnt font program suitable for PDF /FontFile2 embedding.
func extractTTFFace(ttc []byte, faceIdx int) ([]byte, error) {
	if len(ttc) < 12 || string(ttc[:4]) != "ttcf" {
		return nil, errors.New("not a TTC file")
	}
	numFonts := int(binary.BigEndian.Uint32(ttc[8:12]))
	if faceIdx < 0 || faceIdx >= numFonts || 12+4*(faceIdx+1) > len(ttc) {
		return nil, fmt.Errorf("invalid TTC face index %d", faceIdx)
	}
	faceOff := int(binary.BigEndian.Uint32(ttc[12+4*faceIdx : 16+4*faceIdx]))
	if faceOff < 0 || faceOff+12 > len(ttc) {
		return nil, errors.New("invalid TTC face offset")
	}
	numTables := int(binary.BigEndian.Uint16(ttc[faceOff+4 : faceOff+6]))
	dirLen := 12 + 16*numTables
	if numTables <= 0 || faceOff+dirLen > len(ttc) {
		return nil, errors.New("invalid TTC table directory")
	}
	header := append([]byte(nil), ttc[faceOff:faceOff+12]...)
	out := make([]byte, 0, len(ttc)/2)
	out = append(out, header...)
	out = append(out, make([]byte, 16*numTables)...)
	headOff := -1
	headLen := 0
	for i := 0; i < numTables; i++ {
		rec := ttc[faceOff+12+16*i : faceOff+12+16*(i+1)]
		tag := rec[0:4]
		checksum := rec[4:8]
		toff := int(binary.BigEndian.Uint32(rec[8:12]))
		tlen := int(binary.BigEndian.Uint32(rec[12:16]))
		if toff < 0 || tlen < 0 || toff+tlen > len(ttc) {
			return nil, errors.New("TTC table out of range")
		}
		for len(out)%4 != 0 {
			out = append(out, 0)
		}
		newOff := len(out)
		out = append(out, ttc[toff:toff+tlen]...)
		dst := out[12+16*i : 12+16*(i+1)]
		copy(dst[0:4], tag)
		copy(dst[4:8], checksum)
		binary.BigEndian.PutUint32(dst[8:12], uint32(newOff))
		copy(dst[12:16], rec[12:16])
		if string(tag) == "head" {
			headOff = newOff
			headLen = tlen
		}
	}
	for len(out)%4 != 0 {
		out = append(out, 0)
	}
	if headOff >= 0 && headLen >= 12 && headOff+12 <= len(out) {
		// Recompute head.checkSumAdjustment for the extracted standalone font.
		for i := 0; i < 4; i++ {
			out[headOff+8+i] = 0
		}
		var sum uint32
		for i := 0; i+4 <= len(out); i += 4 {
			sum += binary.BigEndian.Uint32(out[i : i+4])
		}
		adj := uint32(0xB1B0AFBA) - sum
		binary.BigEndian.PutUint32(out[headOff+8:headOff+12], adj)
	}
	return out, nil
}

func (f *reportSystemFont) glyph(r rune) reportGlyphInfo {
	f.mu.Lock()
	if info, ok := f.cache[r]; ok {
		f.mu.Unlock()
		return info
	}
	f.mu.Unlock()
	if r == '\t' {
		r = ' '
	}
	var b sfnt.Buffer
	gid, err := f.face.GlyphIndex(&b, r)
	if err != nil || gid == 0 {
		if r != '?' {
			gid, _ = f.face.GlyphIndex(&b, '?')
		}
	}
	adv, _ := f.face.GlyphAdvance(&b, gid, fixed.I(1000), font.HintingNone)
	info := reportGlyphInfo{gid: uint16(gid), width: float64(adv) / 64000.0}
	if info.width <= 0 {
		info.width = 0.5
	}
	if r == ' ' || r == '\u3000' {
		if info.width <= 0 {
			info.width = 0.35
		}
	}
	f.mu.Lock()
	f.cache[r] = info
	f.mu.Unlock()
	return info
}

func (f *reportSystemFont) textWidth(s string, size float64) float64 {
	w := 0.0
	for _, r := range s {
		w += f.glyph(r).width * size
	}
	return w
}

func (f *reportSystemFont) wrap(s string, size, maxW float64) []string {
	s = strings.ReplaceAll(s, "\r", "")
	parts := strings.Split(s, "\n")
	var out []string
	for _, part := range parts {
		if part == "" {
			out = append(out, "")
			continue
		}
		var cur []rune
		curW := 0.0
		breakAt := -1
		flush := func() {
			out = append(out, strings.TrimLeft(string(cur), " "))
			cur = cur[:0]
			curW = 0
			breakAt = -1
		}
		for _, r := range part {
			rw := f.glyph(r).width * size
			if curW+rw > maxW && len(cur) > 0 {
				if breakAt > 0 && breakAt < len(cur) {
					rest := append([]rune(nil), cur[breakAt:]...)
					cur = cur[:breakAt]
					flush()
					cur = append(cur, rest...)
					for _, rr := range cur {
						curW += f.glyph(rr).width * size
					}
				} else {
					flush()
				}
			}
			cur = append(cur, r)
			curW += rw
			if r == ' ' || r == '/' || r == '|' || r == '-' || r == '%' || r == '、' || r == ',' || r == '，' {
				breakAt = len(cur)
			}
		}
		if len(cur) > 0 {
			out = append(out, strings.TrimLeft(string(cur), " "))
		}
	}
	if len(out) == 0 {
		out = append(out, "")
	}
	return out
}

func (f *reportSystemFont) compressedData() ([]byte, error) {
	f.compOnce.Do(func() {
		var buf bytes.Buffer
		zw, err := zlib.NewWriterLevel(&buf, zlib.DefaultCompression)
		if err != nil {
			f.compErr = err
			return
		}
		if _, err := zw.Write(f.data); err != nil {
			f.compErr = err
			return
		}
		if err := zw.Close(); err != nil {
			f.compErr = err
			return
		}
		f.compressed = buf.Bytes()
	})
	return f.compressed, f.compErr
}

// ---- PDF canvas / document ----

type pdfVectorReport struct {
	doc    *PinClockReport
	font   *reportSystemFont
	pages  []*pdfCanvas
	page   *pdfCanvas
	y      float64
	used   map[uint16]int  // gid -> width (1000 units)
	runes  map[uint16]rune // gid -> rune for ToUnicode
	bodyNo int
	logo   *pdfLogoImage
}

type pdfCanvas struct {
	doc *pdfVectorReport
	buf bytes.Buffer
	num int
}

func newPDFVectorReport(r *PinClockReport, f *reportSystemFont) *pdfVectorReport {
	d := &pdfVectorReport{
		doc:   r,
		font:  f,
		used:  map[uint16]int{},
		runes: map[uint16]rune{},
		logo:  loadPDFLogoImage(),
	}
	d.newPage()
	return d
}

func (d *pdfVectorReport) newPage() {
	c := &pdfCanvas{doc: d, num: len(d.pages) + 1}
	d.pages = append(d.pages, c)
	d.page = c
	d.y = pdfBodyTop
	d.drawChrome(c)
}

func (d *pdfVectorReport) ensure(h float64) {
	if d.y+h > pdfBodyBottom {
		d.newPage()
	}
}

func (c *pdfCanvas) fillColor(col pdfColor) {
	fmt.Fprintf(&c.buf, "%.3f %.3f %.3f rg\n", col.r, col.g, col.b)
}

func (c *pdfCanvas) strokeColor(col pdfColor) {
	fmt.Fprintf(&c.buf, "%.3f %.3f %.3f RG\n", col.r, col.g, col.b)
}

func (c *pdfCanvas) rect(x, top, w, h float64, fill *pdfColor, stroke *pdfColor, lineW float64) {
	if w <= 0 || h <= 0 {
		return
	}
	y := pdfPageHeight - top - h
	if fill != nil {
		c.fillColor(*fill)
		fmt.Fprintf(&c.buf, "%.2f %.2f %.2f %.2f re f\n", x, y, w, h)
	}
	if stroke != nil {
		c.strokeColor(*stroke)
		fmt.Fprintf(&c.buf, "%.2f w %.2f %.2f %.2f %.2f re S\n", lineW, x, y, w, h)
	}
}

func (c *pdfCanvas) line(x1, top1, x2, top2 float64, col pdfColor, lineW float64) {
	y1 := pdfPageHeight - top1
	y2 := pdfPageHeight - top2
	c.strokeColor(col)
	fmt.Fprintf(&c.buf, "%.2f w %.2f %.2f m %.2f %.2f l S\n", lineW, x1, y1, x2, y2)
}

func (c *pdfCanvas) image(x, top, w, h float64, name string) {
	y := pdfPageHeight - top - h
	fmt.Fprintf(&c.buf, "q %.2f 0 0 %.2f %.2f %.2f cm /%s Do Q\n", w, h, x, y, name)
}

// drawVectorLogo is the no-PNG fallback for constrained builds; it mirrors the
// brand mark geometry from assets/icon.svg (green tile + M + lime/blue pads).
func (d *pdfVectorReport) drawVectorLogo(c *pdfCanvas, x, top, size float64) {
	green := pdfRGB(18, 127, 78)
	ink := pdfRGB(247, 244, 233)
	lime := pdfRGB(184, 228, 95)
	blue := pdfRGB(125, 199, 215)
	dark := pdfRGB(11, 42, 29)
	c.rect(x, top, size, size, &green, nil, 0)
	if size < 16 {
		// Very small footer mark: keep just the white M so it stays legible.
		lw := math.Max(0.7, size*0.14)
		c.line(x+size*0.24, top+size*0.73, x+size*0.24, top+size*0.31, ink, lw)
		c.line(x+size*0.24, top+size*0.31, x+size*0.50, top+size*0.57, ink, lw)
		c.line(x+size*0.50, top+size*0.57, x+size*0.76, top+size*0.31, ink, lw)
		c.line(x+size*0.76, top+size*0.31, x+size*0.76, top+size*0.73, ink, lw)
		return
	}
	px := func(v float64) float64 { return x + v/512.0*size }
	py := func(v float64) float64 { return top + v/512.0*size }
	lw := size * 62.0 / 512.0
	c.line(px(122), py(372), px(122), py(158), ink, lw)
	c.line(px(122), py(158), px(256), py(290), ink, lw)
	c.line(px(256), py(290), px(390), py(158), ink, lw)
	c.line(px(390), py(158), px(390), py(372), ink, lw)
	padW, padH := size*74.0/512.0, size*58.0/512.0
	c.rect(px(85), py(350), padW, padH, &lime, nil, 0)
	c.rect(px(353), py(350), padW, padH, &blue, nil, 0)
	dot := size * 23.0 / 512.0
	c.rect(px(256)-dot/2, py(290)-dot/2, dot, dot, &lime, nil, 0)
	inner := size * 8.5 / 512.0
	c.rect(px(256)-inner/2, py(290)-inner/2, inner, inner, &dark, nil, 0)
}

func (c *pdfCanvas) encodeText(s string) string {
	var b strings.Builder
	for _, r := range s {
		info := c.doc.font.glyph(r)
		if info.gid == 0 {
			continue
		}
		b.WriteString(fmt.Sprintf("%04X", info.gid))
		w := int(math.Round(info.width * 1000))
		if w <= 0 {
			w = 500
		}
		c.doc.used[info.gid] = w
		if _, ok := c.doc.runes[info.gid]; !ok {
			c.doc.runes[info.gid] = r
		}
	}
	return b.String()
}

func (c *pdfCanvas) text(x, baselineTop, size float64, s string, col pdfColor, bold bool) {
	if s == "" {
		return
	}
	hex := c.encodeText(s)
	if hex == "" {
		return
	}
	y := pdfPageHeight - baselineTop
	c.buf.WriteString("BT\n")
	fmt.Fprintf(&c.buf, "/F1 %.2f Tf\n", size)
	fmt.Fprintf(&c.buf, "%.3f %.3f %.3f rg\n", col.r, col.g, col.b)
	if bold {
		fmt.Fprintf(&c.buf, "%.3f %.3f %.3f RG\n%.2f w\n2 Tr\n", col.r, col.g, col.b, math.Max(0.25, size*0.028))
	}
	fmt.Fprintf(&c.buf, "1 0 0 1 %.2f %.2f Tm\n<%s> Tj\n", x, y, hex)
	if bold {
		c.buf.WriteString("0 Tr\n")
	}
	c.buf.WriteString("ET\n")
}

func (c *pdfCanvas) textRight(rightX, baselineTop, size float64, s string, col pdfColor, bold bool) {
	w := c.doc.font.textWidth(s, size)
	c.text(rightX-w, baselineTop, size, s, col, bold)
}

func (d *pdfVectorReport) drawChrome(c *pdfCanvas) {
	// Header band with the TileMCU brand mark.
	const headerH = 56.0
	c.rect(0, 0, pdfPageWidth, headerH, &pdfHeaderBG, nil, 0)
	if d.logo != nil {
		c.image(pdfMargin, (headerH-34)/2, 34, 34, "ImLogo")
	} else {
		d.drawVectorLogo(c, pdfMargin, (headerH-34)/2, 34)
	}
	// Center the title line against the logo/header band using the embedded font's metrics.
	const titleSize = 14.0
	asc, desc := 0.88, -0.12
	if d.font != nil && d.font.ascent > 0 && d.font.descent < 0 {
		asc = d.font.ascent / 1000
		desc = d.font.descent / 1000
	}
	titleBaseline := headerH/2 + (asc+desc)/2*titleSize
	c.text(pdfMargin+44, titleBaseline, titleSize, "TileMCU 引脚 / 时钟配置报告", pdfHeaderInk, true)
	sub := strings.TrimSpace(d.doc.ProjectName)
	if sub == "" {
		sub = "未命名工程"
	}
	if chip := strings.TrimSpace(d.doc.ChipName); chip != "" {
		sub += "  ·  " + chip
	}
	c.textRight(pdfPageWidth-pdfMargin, 40, 8.6, sub, pdfHeaderLabel, false)
	// Footer with a small brand mark.
	footTop := pdfPageHeight - 30
	c.line(pdfMargin, footTop, pdfPageWidth-pdfMargin, footTop, pdfRule, 0.6)
	if d.logo != nil {
		c.image(pdfMargin, pdfPageHeight-23.5, 9, 9, "ImLogo")
	} else {
		d.drawVectorLogo(c, pdfMargin, pdfPageHeight-23.5, 9)
	}
	c.text(pdfMargin+14, pdfPageHeight-14, 8.2, "TileMCU · 自动生成", pdfMuted, false)
	c.textRight(pdfPageWidth-pdfMargin, pdfPageHeight-14, 8.2, fmt.Sprintf("第 %d 页", c.num), pdfMuted, false)
}

func (d *pdfVectorReport) sectionTitle(title string) {
	d.ensure(38)
	d.y += 10
	c := d.page
	c.rect(pdfMargin, d.y+1, 4, 17, &pdfAccent, nil, 0)
	c.text(pdfMargin+11, d.y+14.5, 13.2, title, pdfAccent, true)
	d.y += 27
}

func (d *pdfVectorReport) paragraph(text string, col pdfColor, size float64) {
	if strings.TrimSpace(text) == "" {
		return
	}
	lines := d.font.wrap(text, size, pdfContentW)
	lineH := size * 1.55
	for _, ln := range lines {
		d.ensure(lineH)
		d.page.text(pdfMargin, d.y+size, size, ln, col, false)
		d.y += lineH
	}
}

func (d *pdfVectorReport) bullet(text string, col pdfColor, size float64) {
	lines := d.font.wrap(text, size, pdfContentW-14)
	lineH := size * 1.55
	for i, ln := range lines {
		d.ensure(lineH)
		if i == 0 {
			d.page.text(pdfMargin+2, d.y+size, size, "•", pdfAccent, true)
		}
		d.page.text(pdfMargin+14, d.y+size, size, ln, col, false)
		d.y += lineH
	}
}

func (d *pdfVectorReport) infoBox(text string, bg, border pdfColor, ink pdfColor) {
	if strings.TrimSpace(text) == "" {
		return
	}
	padX := 10.0
	padY := 7.0
	size := 9.2
	lines := d.font.wrap(text, size, pdfContentW-2*padX-4)
	lineH := size * 1.55
	h := float64(len(lines))*lineH + 2*padY
	d.ensure(h)
	top := d.y
	c := d.page
	c.rect(pdfMargin, top, pdfContentW, h, &bg, &border, 0.6)
	c.rect(pdfMargin, top, 3.5, h, &border, nil, 0)
	for i, ln := range lines {
		c.text(pdfMargin+padX+3, top+padY+size+float64(i)*lineH, size, ln, ink, false)
	}
	d.y = top + h + 7
}

type pdfTableColumn struct {
	title string
	width float64
}

type pdfTableOptions struct {
	header   bool
	fontSize float64
	padX     float64
	padY     float64
	minRowH  float64
	headerH  float64
	boldCols map[int]bool
	cellBg   func(row, col int) (pdfColor, bool)
	cellInk  func(row, col int, text string) (pdfColor, bool)
}

func (d *pdfVectorReport) table(cols []pdfTableColumn, rows [][]string, opts pdfTableOptions) {
	if len(cols) == 0 {
		return
	}
	if opts.fontSize <= 0 {
		opts.fontSize = 8.6
	}
	if opts.padX <= 0 {
		opts.padX = 5
	}
	if opts.padY <= 0 {
		opts.padY = 4
	}
	if opts.minRowH <= 0 {
		opts.minRowH = opts.fontSize + 2*opts.padY + 2
	}
	lineH := opts.fontSize * 1.47
	calcCells := func(row []string) ([][]string, int) {
		cellLines := make([][]string, len(cols))
		maxLines := 1
		for j, col := range cols {
			val := ""
			if j < len(row) {
				val = row[j]
			}
			cellLines[j] = d.font.wrap(val, opts.fontSize, col.width-2*opts.padX)
			if len(cellLines[j]) > maxLines {
				maxLines = len(cellLines[j])
			}
		}
		return cellLines, maxLines
	}
	calcH := func(maxLines int) float64 {
		h := float64(maxLines)*lineH + 2*opts.padY
		if h < opts.minRowH {
			h = opts.minRowH
		}
		return h
	}
	headerEstH := lineH + 2*opts.padY
	drawHeader := func() {
		if !opts.header {
			return
		}
		// Compute header wrapped lines.
		maxLines := 1
		cellLines := make([][]string, len(cols))
		for j, col := range cols {
			cellLines[j] = d.font.wrap(col.title, opts.fontSize, col.width-2*opts.padX)
			if len(cellLines[j]) > maxLines {
				maxLines = len(cellLines[j])
			}
		}
		h := calcH(maxLines)
		if opts.headerH > 0 && h < opts.headerH {
			h = opts.headerH
		}
		top := d.y
		c := d.page
		c.rect(pdfMargin, top, pdfContentW, h, &pdfHeaderBG, nil, 0)
		x := pdfMargin
		for j, col := range cols {
			for i, ln := range cellLines[j] {
				c.text(x+opts.padX, top+opts.padY+opts.fontSize*0.88+float64(i)*lineH, opts.fontSize, ln, pdfHeaderInk, true)
			}
			x += col.width
		}
		x = pdfMargin
		for j := 0; j <= len(cols); j++ {
			c.line(x, top, x, top+h, pdfHeaderBG, 0.4)
			if j < len(cols) {
				x += cols[j].width
			}
		}
		d.y = top + h
	}
	if opts.header && len(rows) > 0 {
		// Never leave a table header orphaned at the bottom of a page.
		_, firstLines := calcCells(rows[0])
		if d.y+headerEstH+calcH(firstLines) > pdfBodyBottom {
			d.newPage()
		}
	}
	drawHeader()
	for ri, row := range rows {
		// Pre-wrap each cell.
		cellLines, maxLines := calcCells(row)
		h := calcH(maxLines)
		if d.y+h > pdfBodyBottom {
			d.newPage()
			drawHeader()
		}
		top := d.y
		c := d.page
		// Row background.
		bg := pdfWhite
		hasBG := true
		if opts.cellBg != nil {
			if colBG, ok := opts.cellBg(ri, 0); ok {
				bg = colBG
			} else {
				hasBG = false
			}
		} else if ri%2 == 1 {
			bg = pdfRowAlt
		}
		if hasBG {
			c.rect(pdfMargin, top, pdfContentW, h, &bg, nil, 0)
		}
		x := pdfMargin
		for j, col := range cols {
			// Optional per-cell background override (key/value tables).
			if opts.cellBg != nil {
				if cbg, ok := opts.cellBg(ri, j); ok {
					c.rect(x, top, col.width, h, &cbg, nil, 0)
				}
			}
			ink := pdfInk
			if opts.cellInk != nil {
				if ci, ok := opts.cellInk(ri, j, strings.Join(cellLines[j], "")); ok {
					ink = ci
				}
			}
			bold := opts.boldCols != nil && opts.boldCols[j]
			for i, ln := range cellLines[j] {
				c.text(x+opts.padX, top+opts.padY+opts.fontSize*0.88+float64(i)*lineH, opts.fontSize, ln, ink, bold)
			}
			x += col.width
		}
		// Grid lines.
		x = pdfMargin
		for j := 0; j <= len(cols); j++ {
			c.line(x, top, x, top+h, pdfRule, 0.45)
			if j < len(cols) {
				x += cols[j].width
			}
		}
		c.line(pdfMargin, top, pdfMargin+pdfContentW, top, pdfRule, 0.45)
		c.line(pdfMargin, top+h, pdfMargin+pdfContentW, top+h, pdfRule, 0.45)
		d.y = top + h
	}
	d.y += 8
}

func pinAssignmentCells(a PinAssignment) []string {
	periph := a.Peripheral
	if periph == "" {
		periph = "-"
	}
	if a.Bus != "" && !strings.EqualFold(a.Bus, periph) {
		periph += " (" + a.Bus + ")"
	}
	loc := strings.TrimSpace(a.Routine)
	if loc == "" {
		loc = "-"
	}
	blk := a.BlockLabel
	if blk == "" {
		blk = a.BlockType
	}
	if a.BlockID != "" {
		blk += " [" + a.BlockID + "]"
	}
	mode := a.Mode
	if mode == "" {
		mode = a.PinNote
	}
	if mode == "" {
		mode = "-"
	}
	status := "正常"
	if !a.Valid {
		status = "无效引脚"
	}
	return []string{a.Pin, a.Signal, periph, loc + " / " + blk, mode, status}
}

func (d *pdfVectorReport) drawOverview() {
	r := d.doc
	kv := func(v string) string { return dash(v) }
	flash := "-"
	if r.FlashKB > 0 {
		flash = fmt.Sprintf("%d KB", r.FlashKB)
	}
	ram := "-"
	if r.RAMKB > 0 {
		ram = fmt.Sprintf("%d KB", r.RAMKB)
	}
	maxMHz := "-"
	if r.MaxClockMHz > 0 {
		maxMHz = fmt.Sprintf("%d MHz", r.MaxClockMHz)
	}
	rows := [][]string{
		{"工程名称", kv(r.ProjectName), "目标芯片", kv(r.ChipName)},
		{"芯片厂商", kv(r.Vendor), "内核", kv(r.Core)},
		{"芯片系列", kv(r.Family), "封装", kv(r.Package)},
		{"Flash", flash, "RAM", ram},
		{"标称主频", maxMHz, "导出目标", kv(r.TargetLabel)},
		{"流程数", strconv.Itoa(r.Routines), "代码块数", strconv.Itoa(r.Blocks)},
		{"生成时间", r.GeneratedAt.Format("2006-01-02 15:04:05"), "报告来源", "TileMCU 自动汇总"},
	}
	labelW := 68.0
	valW := pdfContentW/2 - labelW
	cols := []pdfTableColumn{{"", labelW}, {"", valW}, {"", labelW}, {"", valW}}
	opts := pdfTableOptions{
		header:   false,
		fontSize: 8.65,
		padX:     6,
		padY:     4.5,
		minRowH:  20,
		boldCols: map[int]bool{0: true, 2: true},
		cellBg: func(row, col int) (pdfColor, bool) {
			if col == 0 || col == 2 {
				return pdfAccentSoft, true
			}
			if row%2 == 1 {
				return pdfRowAlt, true
			}
			return pdfWhite, true
		},
	}
	d.table(cols, rows, opts)
}

func (d *pdfVectorReport) drawClockSection() {
	r := d.doc
	d.sectionTitle("一、时钟配置")
	if len(r.Clocks) == 0 {
		text := "工程中未显式添加「时钟树配置」积木；请按芯片数据手册确认时钟树。"
		if r.DefaultClockMHz > 0 {
			if r.MaxClockMHz > 0 {
				text = fmt.Sprintf("工程中未显式添加「时钟树配置」积木；导出工程按实际默认主频 %d MHz 运行（芯片标称最高 %d MHz，%s）。", r.DefaultClockMHz, r.MaxClockMHz, dash(r.ChipNote))
			} else {
				text = fmt.Sprintf("工程中未显式添加「时钟树配置」积木；导出工程按实际默认主频 %d MHz 运行。", r.DefaultClockMHz)
			}
		} else if r.MaxClockMHz > 0 {
			text = fmt.Sprintf("工程中未显式添加「时钟树配置」积木；导出工程使用默认时钟初始化（芯片标称最高 %d MHz，实际主频以导出系统时钟配置为准，%s）。", r.MaxClockMHz, dash(r.ChipNote))
		}
		d.infoBox(text, pdfBoxMuted, pdfRule, pdfInk)
	} else {
		rows := make([][]string, 0, len(r.Clocks))
		for _, c := range r.Clocks {
			rows = append(rows, []string{dash(c.Routine), "时钟树配置 [" + c.BlockID + "]", dash(c.Source), formatClockForReport(c)})
		}
		cols := []pdfTableColumn{
			{"流程", 110},
			{"积木", 185},
			{"时钟源", 90},
			{"系统主频", pdfContentW - 110 - 185 - 90},
		}
		d.table(cols, rows, pdfTableOptions{header: true, fontSize: 8.8, boldCols: map[int]bool{3: true}})
	}
	if len(r.ClockAlerts) > 0 {
		d.ensure(22)
		d.page.text(pdfMargin, d.y+9.5, 9.2, "时钟告警:", pdfWarn, true)
		d.y += 18
		for _, alert := range r.ClockAlerts {
			d.bullet(alert, pdfWarn, 8.9)
		}
		d.y += 4
	}
}

func (d *pdfVectorReport) drawPinSection() {
	r := d.doc
	d.sectionTitle("二、引脚配置")
	if len(r.Pins) == 0 {
		d.infoBox("工程中未配置任何引脚（未发现 GPIO / 总线 / 元器件初始化引脚配置）。", pdfBoxMuted, pdfRule, pdfInk)
		return
	}
	used := map[string]bool{}
	for _, a := range r.Pins {
		used[pinNorm(a.Pin)] = true
	}
	if r.TotalChipPins > 0 {
		d.paragraph(fmt.Sprintf("已配置 %d 个引脚（去重后 %d 个），芯片可选引脚 %d 个。", len(r.Pins), len(used), r.TotalChipPins), pdfMuted, 8.9)
	} else {
		d.paragraph(fmt.Sprintf("已配置 %d 个引脚（去重后 %d 个）。", len(r.Pins), len(used)), pdfMuted, 8.9)
	}
	d.y += 2
	rows := make([][]string, 0, len(r.Pins))
	for _, a := range r.Pins {
		rows = append(rows, pinAssignmentCells(a))
	}
	cols := []pdfTableColumn{
		{"引脚", 46},
		{"信号", 40},
		{"外设 / 模块", 88},
		{"流程 / 积木", 150},
		{"模式 / 说明", pdfContentW - 46 - 40 - 88 - 150 - 42},
		{"状态", 42},
	}
	opts := pdfTableOptions{
		header:   true,
		fontSize: 8.2,
		padX:     4.2,
		padY:     3.6,
		cellBg: func(row, col int) (pdfColor, bool) {
			if row >= 0 && row < len(rows) && len(rows[row]) > 5 && rows[row][5] != "正常" {
				return pdfWarnBG, true
			}
			if row%2 == 1 {
				return pdfRowAlt, true
			}
			return pdfWhite, true
		},
		cellInk: func(row, col int, text string) (pdfColor, bool) {
			if col == 5 && text != "正常" {
				return pdfWarn, true
			}
			return pdfInk, false
		},
	}
	d.table(cols, rows, opts)
}

func (d *pdfVectorReport) drawConflictSection() {
	r := d.doc
	d.sectionTitle("三、引脚复用与冲突检查")
	if len(r.Conflicts) == 0 {
		d.infoBox("未发现引脚冲突（同一总线上的共享 SCK/MOSI/MISO/SCL/SDA/TX/RX 视为正常复用）。", pdfAccentSoft, pdfAccent, pdfInk)
	} else {
		cols := []pdfTableColumn{
			{"引脚", 46},
			{"信号", 40},
			{"外设 / 模块", 88},
			{"流程 / 积木", 150},
			{"模式 / 说明", pdfContentW - 46 - 40 - 88 - 150 - 42},
			{"状态", 42},
		}
		for i, cf := range r.Conflicts {
			title := fmt.Sprintf("冲突 %d：引脚 %s 被以下不同信号重复使用", i+1, cf.Pin)
			lines := d.font.wrap(title, 9.4, pdfContentW-20)
			titleH := float64(len(lines))*9.4*1.5 + 12
			d.ensure(titleH + 62)
			top := d.y
			d.page.rect(pdfMargin, top, pdfContentW, titleH, &pdfWarnBG, &pdfRule, 0.5)
			d.page.rect(pdfMargin, top, 3.5, titleH, &pdfWarn, nil, 0)
			for li, ln := range lines {
				d.page.text(pdfMargin+12, top+6+9.4*0.88+float64(li)*9.4*1.5, 9.4, ln, pdfWarn, true)
			}
			d.y = top + titleH + 4
			rows := make([][]string, 0, len(cf.Assignments))
			for _, a := range cf.Assignments {
				rows = append(rows, pinAssignmentCells(a))
			}
			d.table(cols, rows, pdfTableOptions{
				header:   true,
				fontSize: 8.2,
				padX:     4.2,
				padY:     3.6,
				cellBg: func(row, col int) (pdfColor, bool) {
					if row >= 0 && row < len(rows) && len(rows[row]) > 5 && rows[row][5] != "正常" {
						return pdfWarnBG, true
					}
					if row%2 == 1 {
						return pdfRowAlt, true
					}
					return pdfWhite, true
				},
				cellInk: func(row, col int, text string) (pdfColor, bool) {
					if col == 5 && text != "正常" {
						return pdfWarn, true
					}
					return pdfInk, false
				},
			})
		}
	}
	if len(r.InvalidPins) > 0 {
		d.ensure(22)
		d.page.text(pdfMargin, d.y+9.5, 9.2, "无效引脚告警:", pdfWarn, true)
		d.y += 17
		seen := map[string]bool{}
		for _, a := range r.InvalidPins {
			key := pinNorm(a.Pin) + "|" + a.Routine + "|" + a.BlockID
			if seen[key] {
				continue
			}
			seen[key] = true
			blk := a.BlockLabel
			if blk == "" {
				blk = a.BlockType
			}
			msg := fmt.Sprintf("%s 不属于当前芯片 %s（%s / %s）", a.Pin, r.ChipName, dash(a.Routine), dash(blk))
			d.infoBox(msg, pdfWarnBG, pdfWarn, pdfWarn)
		}
	}
}

func (d *pdfVectorReport) drawUnusedSection() {
	r := d.doc
	d.sectionTitle("四、未使用引脚")
	if len(r.UnusedPins) == 0 {
		if r.TotalChipPins > 0 {
			d.infoBox("芯片没有剩余未使用引脚。", pdfBoxMuted, pdfRule, pdfInk)
		} else {
			d.infoBox("未知芯片引脚列表。", pdfBoxMuted, pdfRule, pdfInk)
		}
	} else {
		d.paragraph(fmt.Sprintf("未使用引脚（%d 个）：", len(r.UnusedPins)), pdfMuted, 8.9)
		d.y += 2
		// Render unused pins as compact tag chips.
		x := pdfMargin
		top := d.y
		h := 18.0
		gapX := 5.0
		gapY := 5.0
		padX := 6.0
		for _, pin := range r.UnusedPins {
			w := d.font.textWidth(pin, 8.2) + 2*padX
			if x+w > pdfMargin+pdfContentW {
				x = pdfMargin
				top += h + gapY
			}
			if top+h > pdfBodyBottom {
				d.newPage()
				top = d.y
				x = pdfMargin
			}
			c := d.page
			c.rect(x, top, w, h, &pdfBoxMuted, &pdfRule, 0.5)
			c.text(x+padX, top+12.2, 8.2, pin, pdfInk, false)
			x += w + gapX
		}
		d.y = top + h + 7
	}
	d.y += 2
	d.paragraph("说明：本报告根据 TileMCU 可视化工程中的积木参数自动汇总；导入工程的原始 C 文件中可能包含额外引脚/时钟初始化代码，迁移前请同时核对原始外设初始化文件。", pdfMuted, 8.3)
}

func (d *pdfVectorReport) finish() ([]byte, error) {
	fontData, err := d.font.compressedData()
	if err != nil {
		return nil, err
	}
	nPages := len(d.pages)
	const (
		catalogObj   = 1
		pagesObj     = 2
		fontObj      = 3
		cidObj       = 4
		descObj      = 5
		fontFileObj  = 6
		toUniObj     = 7
		logoObj      = 8
		firstPageObj = 9
	)
	totalObjects := firstPageObj + 2*nPages - 1
	var out bytes.Buffer
	out.WriteString("%PDF-1.4\n%\xE2\xE3\xCF\xD3\n")
	offsets := make([]int, totalObjects+1)
	addObj := func(num int, body []byte) {
		offsets[num] = out.Len()
		fmt.Fprintf(&out, "%d 0 obj\n", num)
		out.Write(body)
		out.WriteString("\nendobj\n")
	}
	writeStreamObj := func(num int, dict string, data []byte) {
		var body bytes.Buffer
		fmt.Fprintf(&body, "%s\nstream\n", dict)
		body.Write(data)
		body.WriteString("\nendstream")
		addObj(num, body.Bytes())
	}

	// Catalog + Pages (with page kids).
	var kids strings.Builder
	for i := 0; i < nPages; i++ {
		if i > 0 {
			kids.WriteString(" ")
		}
		fmt.Fprintf(&kids, "%d 0 R", firstPageObj+2*i)
	}
	addObj(catalogObj, []byte("<< /Type /Catalog /Pages 2 0 R >>"))
	addObj(pagesObj, []byte(fmt.Sprintf("<< /Type /Pages /Kids [%s] /Count %d >>", kids.String(), nPages)))

	// Widths array for used glyphs.
	gids := make([]int, 0, len(d.used))
	for gid := range d.used {
		gids = append(gids, int(gid))
	}
	sort.Ints(gids)
	var wArr strings.Builder
	wArr.WriteString("[")
	for _, gid := range gids {
		fmt.Fprintf(&wArr, " %d [%d]", gid, d.used[uint16(gid)])
	}
	wArr.WriteString(" ]")

	addObj(fontObj, []byte(fmt.Sprintf("<< /Type /Font /Subtype /Type0 /BaseFont /%s /Encoding /Identity-H /DescendantFonts [%d 0 R] /ToUnicode %d 0 R >>", d.font.pdfBase, cidObj, toUniObj)))
	addObj(cidObj, []byte(fmt.Sprintf("<< /Type /Font /Subtype /CIDFontType2 /BaseFont /%s /CIDSystemInfo << /Registry (Adobe) /Ordering (Identity) /Supplement 0 >> /FontDescriptor %d 0 R /CIDToGIDMap /Identity /DW 1000 /W %s >>", d.font.pdfBase, descObj, wArr.String())))
	ascent := int(math.Round(d.font.ascent))
	descent := int(math.Round(d.font.descent))
	if descent > 0 {
		descent = -descent
	}
	capH := int(math.Round(d.font.ascent * 0.72))
	bbox := fmt.Sprintf("[%d %d %d %d]", int(math.Round(d.font.bbox[0])), int(math.Round(d.font.bbox[1])), int(math.Round(d.font.bbox[2])), int(math.Round(d.font.bbox[3])))
	addObj(descObj, []byte(fmt.Sprintf("<< /Type /FontDescriptor /FontName /%s /Flags 4 /FontBBox %s /ItalicAngle 0 /Ascent %d /Descent %d /CapHeight %d /StemV 80 /FontFile2 %d 0 R >>", d.font.pdfBase, bbox, ascent, descent, capH, fontFileObj)))
	writeStreamObj(fontFileObj, fmt.Sprintf("<< /Length %d /Length1 %d /Filter /FlateDecode >>", len(fontData), len(d.font.data)), fontData)

	// ToUnicode CMap.
	var cmap bytes.Buffer
	cmap.WriteString("/CIDInit /ProcSet findresource begin\n12 dict begin\nbegincmap\n")
	cmap.WriteString("/CIDSystemInfo << /Registry (Adobe) /Ordering (UCS) /Supplement 0 >> def\n")
	cmap.WriteString("/CMapName /Adobe-Identity-UCS def\n/CMapType 2 def\n")
	cmap.WriteString("1 begincodespacerange\n<0000> <FFFF>\nendcodespacerange\n")
	type mapEntry struct {
		gid int
		r   rune
	}
	entries := make([]mapEntry, 0, len(d.runes))
	for gid, r := range d.runes {
		entries = append(entries, mapEntry{int(gid), r})
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].gid < entries[j].gid })
	for start := 0; start < len(entries); start += 100 {
		end := start + 100
		if end > len(entries) {
			end = len(entries)
		}
		fmt.Fprintf(&cmap, "%d beginbfchar\n", end-start)
		for _, e := range entries[start:end] {
			units := utf16.Encode([]rune{e.r})
			var dst strings.Builder
			for _, u := range units {
				fmt.Fprintf(&dst, "%04X", u)
			}
			fmt.Fprintf(&cmap, "<%04X> <%s>\n", e.gid, dst.String())
		}
		cmap.WriteString("endbfchar\n")
	}
	cmap.WriteString("endcmap\nCMapName currentdict /CMap defineresource pop\nend\nend")
	cmapData := cmap.Bytes()
	writeStreamObj(toUniObj, fmt.Sprintf("<< /Length %d >>", len(cmapData)), cmapData)

	// Brand logo image XObject (RGB, Flate compressed). Fallback 1x1 image keeps
	// the resource table valid for builds without iconPNG.
	if d.logo != nil {
		writeStreamObj(logoObj, fmt.Sprintf("<< /Type /XObject /Subtype /Image /Width %d /Height %d /ColorSpace /DeviceRGB /BitsPerComponent 8 /Filter /FlateDecode /Length %d >>", d.logo.width, d.logo.height, len(d.logo.compressed)), d.logo.compressed)
	} else {
		tiny := []byte{255, 255, 255}
		writeStreamObj(logoObj, fmt.Sprintf("<< /Type /XObject /Subtype /Image /Width 1 /Height 1 /ColorSpace /DeviceRGB /BitsPerComponent 8 /Filter /FlateDecode /Length %d >>", len(tiny)), tiny)
	}

	// Pages + content streams.
	for i, pg := range d.pages {
		pageNum := firstPageObj + 2*i
		contentNum := pageNum + 1
		addObj(pageNum, []byte(fmt.Sprintf("<< /Type /Page /Parent 2 0 R /MediaBox [0 0 %.2f %.2f] /Resources << /Font << /F1 %d 0 R >> /XObject << /ImLogo %d 0 R >> >> /Contents %d 0 R >>", pdfPageWidth, pdfPageHeight, fontObj, logoObj, contentNum)))
		var comp bytes.Buffer
		zw := zlib.NewWriter(&comp)
		_, _ = zw.Write(pg.buf.Bytes())
		_ = zw.Close()
		writeStreamObj(contentNum, fmt.Sprintf("<< /Length %d /Filter /FlateDecode >>", comp.Len()), comp.Bytes())
	}

	xrefPos := out.Len()
	fmt.Fprintf(&out, "xref\n0 %d\n", totalObjects+1)
	out.WriteString("0000000000 65535 f \n")
	for i := 1; i <= totalObjects; i++ {
		fmt.Fprintf(&out, "%010d 00000 n \n", offsets[i])
	}
	fmt.Fprintf(&out, "trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", totalObjects+1, xrefPos)
	return out.Bytes(), nil
}

func renderPinClockReportVectorPDF(r *PinClockReport, f *reportSystemFont) ([]byte, error) {
	if r == nil || f == nil {
		return nil, errors.New("report font unavailable")
	}
	d := newPDFVectorReport(r, f)
	d.drawOverview()
	d.drawClockSection()
	d.drawPinSection()
	d.drawConflictSection()
	d.drawUnusedSection()
	return d.finish()
}

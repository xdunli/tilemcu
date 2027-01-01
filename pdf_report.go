//go:build !js || codegen_worker

package main

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"strings"

	"golang.org/x/image/font/basicfont"
)

const (
	reportPageW  = 1240
	reportPageH  = 1754
	reportMargin = 72
	reportScale  = 2
	reportLineH  = 46
)

var (
	reportInk       = color.RGBA{32, 36, 40, 255}
	reportMuted     = color.RGBA{105, 112, 120, 255}
	reportAccent    = color.RGBA{10, 104, 96, 255}
	reportWarn      = color.RGBA{165, 42, 42, 255}
	reportRule      = color.RGBA{208, 216, 220, 255}
	reportHeaderBG  = color.RGBA{16, 92, 86, 255}
	reportHeaderInk = color.RGBA{255, 255, 255, 255}
)

func reportRuneWidth(r rune) int {
	if r < 128 {
		return 8 * reportScale
	}
	return 16 * reportScale
}

func reportTextWidth(s string) int {
	w := 0
	for _, r := range s {
		if r == '\t' {
			w += 4 * 8 * reportScale
			continue
		}
		w += reportRuneWidth(r)
	}
	return w
}

func expandReportTabs(s string) string {
	if !strings.Contains(s, "\t") {
		return s
	}
	return strings.ReplaceAll(s, "\t", "    ")
}

// drawReportGlyph renders one rune using the embedded HZK16 bitmap for CJK
// and Go's built-in basicfont for ASCII, so PDF generation is deterministic on
// desktop and browser/WASM builds without depending on system fonts.
func drawReportGlyph(img *image.RGBA, x, y int, r rune, col color.RGBA) {
	if r == ' ' || r == '\t' || r == '\n' || r == '\r' {
		return
	}
	var w, h, bpr int
	var pix []byte
	if r < 128 {
		w, h = 8, 16
		bpr = 1
		pix = rasterizeOLEDGlyph(basicfont.Face7x13, r, w, h, 13)
	} else {
		hzk, ok := oledHZKGlyph16(r)
		if !ok {
			// Fall back to '?' for glyphs outside GB2312.
			pix = rasterizeOLEDGlyph(basicfont.Face7x13, '?', 8, 16, 13)
			w, h, bpr = 8, 16, 1
		} else {
			w, h, bpr = 16, 16, 2
			pix = hzk
		}
	}
	for gy := 0; gy < h; gy++ {
		row := pix[gy*bpr : gy*bpr+bpr]
		for gx := 0; gx < w; gx++ {
			if row[gx/8]&(0x80>>uint(gx%8)) == 0 {
				continue
			}
			px := x + gx*reportScale
			py := y + gy*reportScale
			for dy := 0; dy < reportScale; dy++ {
				for dx := 0; dx < reportScale; dx++ {
					xx, yy := px+dx, py+dy
					if xx >= 0 && xx < img.Bounds().Dx() && yy >= 0 && yy < img.Bounds().Dy() {
						img.SetRGBA(xx, yy, col)
					}
				}
			}
		}
	}
}

func drawReportText(img *image.RGBA, x, y int, text string, col color.RGBA) {
	cx := x
	for _, r := range text {
		if r == '\t' {
			cx += 4 * 8 * reportScale
			continue
		}
		drawReportGlyph(img, cx, y, r, col)
		cx += reportRuneWidth(r)
	}
}

func wrapReportText(line string, maxWidth int) []string {
	line = expandReportTabs(line)
	if strings.TrimSpace(line) == "" {
		return []string{""}
	}
	var out []string
	var cur strings.Builder
	curW := 0
	for _, r := range line {
		rw := reportRuneWidth(r)
		if curW+rw > maxWidth && cur.Len() > 0 {
			out = append(out, cur.String())
			cur.Reset()
			curW = 0
		}
		cur.WriteRune(r)
		curW += rw
	}
	if cur.Len() > 0 {
		out = append(out, cur.String())
	}
	if len(out) == 0 {
		out = append(out, "")
	}
	return out
}

func fillReportRect(img *image.RGBA, x0, y0, x1, y1 int, col color.RGBA) {
	for y := y0; y < y1; y++ {
		for x := x0; x < x1; x++ {
			if x >= 0 && x < img.Bounds().Dx() && y >= 0 && y < img.Bounds().Dy() {
				img.SetRGBA(x, y, col)
			}
		}
	}
}

func fillReportRoundedRect(img *image.RGBA, x0, y0, x1, y1, r int, col color.RGBA) {
	if r < 0 {
		r = 0
	}
	for y := y0; y < y1; y++ {
		for x := x0; x < x1; x++ {
			dx, dy := 0, 0
			if x < x0+r {
				dx = x0 + r - x
			} else if x >= x1-r {
				dx = x - (x1 - r - 1)
			}
			if y < y0+r {
				dy = y0 + r - y
			} else if y >= y1-r {
				dy = y - (y1 - r - 1)
			}
			if dx > 0 && dy > 0 && dx*dx+dy*dy > r*r {
				continue
			}
			if x >= 0 && x < img.Bounds().Dx() && y >= 0 && y < img.Bounds().Dy() {
				img.SetRGBA(x, y, col)
			}
		}
	}
}

func fillReportCircle(img *image.RGBA, cx, cy, r int, col color.RGBA) {
	for y := cy - r; y <= cy+r; y++ {
		for x := cx - r; x <= cx+r; x++ {
			dx, dy := x-cx, y-cy
			if dx*dx+dy*dy <= r*r && x >= 0 && x < img.Bounds().Dx() && y >= 0 && y < img.Bounds().Dy() {
				img.SetRGBA(x, y, col)
			}
		}
	}
}

func drawReportThickLine(img *image.RGBA, x0, y0, x1, y1, radius int, col color.RGBA) {
	steps := absInt(x1-x0) + absInt(y1-y0)
	if steps < 1 {
		steps = 1
	}
	for i := 0; i <= steps; i++ {
		x := x0 + (x1-x0)*i/steps
		y := y0 + (y1-y0)*i/steps
		fillReportCircle(img, x, y, radius, col)
	}
}

func absInt(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

// drawReportLogo draws the TileMCU brand mark in the raster fallback report.
func drawReportLogo(img *image.RGBA, x, y, size int) {
	green := color.RGBA{18, 127, 78, 255}
	ink := color.RGBA{247, 244, 233, 255}
	lime := color.RGBA{184, 228, 95, 255}
	blue := color.RGBA{125, 199, 215, 255}
	dark := color.RGBA{11, 42, 29, 255}
	radius := size * 112 / 512
	fillReportRoundedRect(img, x, y, x+size, y+size, radius, green)
	px := func(v int) int { return x + v*size/512 }
	py := func(v int) int { return y + v*size/512 }
	lineR := size * 31 / 512
	if lineR < 1 {
		lineR = 1
	}
	drawReportThickLine(img, px(122), py(372), px(122), py(158), lineR, ink)
	drawReportThickLine(img, px(122), py(158), px(256), py(290), lineR, ink)
	drawReportThickLine(img, px(256), py(290), px(390), py(158), lineR, ink)
	drawReportThickLine(img, px(390), py(158), px(390), py(372), lineR, ink)
	if size >= 28 {
		padW, padH := size*74/512, size*58/512
		padR := size * 17 / 512
		fillReportRoundedRect(img, px(85), py(350), px(85)+padW, py(350)+padH, padR, lime)
		fillReportRoundedRect(img, px(353), py(350), px(353)+padW, py(350)+padH, padR, blue)
		fillReportCircle(img, px(256), py(290), size*23/512, lime)
		fillReportCircle(img, px(256), py(290), size*9/512, dark)
	} else {
		fillReportRoundedRect(img, px(85), py(350), px(85)+size*74/512, py(350)+size*58/512, 1, lime)
		fillReportRoundedRect(img, px(353), py(350), px(353)+size*74/512, py(350)+size*58/512, 1, blue)
	}
}

func drawReportPageChrome(img *image.RGBA, pageNum int) {
	fillReportRect(img, 0, 0, reportPageW, 92, reportHeaderBG)
	drawReportLogo(img, reportMargin, 16, 60)
	drawReportText(img, reportMargin+76, 28, "TileMCU 引脚 / 时钟配置报告", reportHeaderInk)
	fillReportRect(img, reportMargin, reportPageH-58, reportPageW-reportMargin, reportPageH-57, reportRule)
	drawReportLogo(img, reportMargin, reportPageH-54, 16)
	drawReportText(img, reportMargin+26, reportPageH-46, fmt.Sprintf("TileMCU · 第 %d 页", pageNum), reportMuted)
}

func renderReportLineStyle(line string, img *image.RGBA, y int) (int, bool) {
	trim := strings.TrimSpace(line)
	// Horizontal rules: draw a quiet divider instead of repeated ASCII art.
	if len(trim) >= 8 && (strings.Trim(trim, "=") == "" || strings.Trim(trim, "-") == "") {
		col := reportRule
		if strings.Trim(trim, "=") == "" {
			col = reportAccent
		}
		fillReportRect(img, reportMargin, y+reportLineH/2, reportPageW-reportMargin, y+reportLineH/2+2, col)
		return 14, true
	}
	if strings.TrimSpace(line) == "" {
		return 18, true
	}
	col := reportInk
	if strings.HasPrefix(trim, "一、") || strings.HasPrefix(trim, "二、") || strings.HasPrefix(trim, "三、") || strings.HasPrefix(trim, "四、") {
		col = reportAccent
	} else if strings.Contains(trim, "冲突") || strings.Contains(trim, "告警") || strings.Contains(trim, "无效") {
		col = reportWarn
	}
	drawReportText(img, reportMargin, y, expandReportTabs(line), col)
	return reportLineH, false
}

func renderPinClockReportPages(lines []string) ([][]byte, error) {
	// First line is the document title already shown in the page header.
	if len(lines) > 0 && strings.TrimSpace(lines[0]) == "TileMCU 引脚 / 时钟配置报告" {
		lines = lines[1:]
	}
	maxW := reportPageW - 2*reportMargin
	var pages [][]byte
	pageIdx := 1
	newPage := func() *image.RGBA {
		img := image.NewRGBA(image.Rect(0, 0, reportPageW, reportPageH))
		fillReportRect(img, 0, 0, reportPageW, reportPageH, color.RGBA{255, 255, 255, 255})
		drawReportPageChrome(img, pageIdx)
		return img
	}
	img := newPage()
	y := 124
	bottom := reportPageH - 82

	flush := func() error {
		var buf bytes.Buffer
		if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: 86}); err != nil {
			return err
		}
		pages = append(pages, buf.Bytes())
		return nil
	}
	startNewPage := func() error {
		if err := flush(); err != nil {
			return err
		}
		pageIdx++
		img = newPage()
		y = 124
		return nil
	}

	for _, line := range lines {
		trim := strings.TrimSpace(line)
		// Rules and short headings are handled as single visual rows.
		if (len(trim) >= 8 && (strings.Trim(trim, "=") == "" || strings.Trim(trim, "-") == "")) || trim == "" {
			if y+reportLineH > bottom {
				if err := startNewPage(); err != nil {
					return nil, err
				}
			}
			adv, _ := renderReportLineStyle(line, img, y)
			y += adv
			continue
		}
		wrapped := wrapReportText(line, maxW)
		isHeading := strings.HasPrefix(trim, "一、") || strings.HasPrefix(trim, "二、") || strings.HasPrefix(trim, "三、") || strings.HasPrefix(trim, "四、")
		if isHeading && y+reportLineH+10 > bottom {
			if err := startNewPage(); err != nil {
				return nil, err
			}
		}
		if isHeading {
			y += 8
		}
		for _, wl := range wrapped {
			if y+reportLineH > bottom {
				if err := startNewPage(); err != nil {
					return nil, err
				}
			}
			col := reportInk
			if isHeading {
				col = reportAccent
			} else if strings.Contains(trim, "冲突") || strings.Contains(trim, "告警") || strings.Contains(trim, "无效") {
				col = reportWarn
			}
			drawReportText(img, reportMargin, y, wl, col)
			y += reportLineH
		}
	}
	if err := flush(); err != nil {
		return nil, err
	}
	return pages, nil
}

// buildImagePDF wraps JPEG page images into a valid PDF 1.4 document.
func buildImagePDF(pages [][]byte, width, height int) []byte {
	var out bytes.Buffer
	out.WriteString("%PDF-1.4\n%\xE2\xE3\xCF\xD3\n")
	offsets := []int{0}
	addObject := func(body []byte) int {
		num := len(offsets)
		offsets = append(offsets, out.Len())
		fmt.Fprintf(&out, "%d 0 obj\n", num)
		out.Write(body)
		out.WriteString("\nendobj\n")
		return num
	}
	// 1 catalog, 2 pages; each page uses 3 objects: page, contents, image.
	addObject([]byte("<< /Type /Catalog /Pages 2 0 R >>"))
	var kids strings.Builder
	for i := range pages {
		pageObj := 3 + 3*i
		if i > 0 {
			kids.WriteString(" ")
		}
		fmt.Fprintf(&kids, "%d 0 R", pageObj)
	}
	addObject([]byte(fmt.Sprintf("<< /Type /Pages /Kids [%s] /Count %d >>", kids.String(), len(pages))))
	for i, jpgData := range pages {
		pageObj := 3 + 3*i
		contentObj := pageObj + 1
		imageObj := pageObj + 2
		pageBody := fmt.Sprintf("<< /Type /Page /Parent 2 0 R /MediaBox [0 0 595 842] /Resources << /XObject << /Im0 %d 0 R >> >> /Contents %d 0 R >>", imageObj, contentObj)
		addObject([]byte(pageBody))
		content := fmt.Sprintf("q\n595 0 0 842 0 0 cm\n/Im0 Do\nQ\n")
		var contentBuf bytes.Buffer
		fmt.Fprintf(&contentBuf, "<< /Length %d >>\nstream\n", len(content))
		contentBuf.WriteString(content)
		contentBuf.WriteString("endstream")
		num := addObject(contentBuf.Bytes())
		if num != contentObj {
			// Object numbering must stay in sync with the Kids/Resources refs.
			panic("pdf object numbering mismatch")
		}
		var imgBuf bytes.Buffer
		fmt.Fprintf(&imgBuf, "<< /Type /XObject /Subtype /Image /Width %d /Height %d /ColorSpace /DeviceRGB /BitsPerComponent 8 /Filter /DCTDecode /Length %d >>\nstream\n", width, height, len(jpgData))
		imgBuf.Write(jpgData)
		imgBuf.WriteString("\nendstream")
		num = addObject(imgBuf.Bytes())
		if num != imageObj {
			panic("pdf image object numbering mismatch")
		}
	}
	xrefPos := out.Len()
	fmt.Fprintf(&out, "xref\n0 %d\n", len(offsets))
	out.WriteString("0000000000 65535 f \n")
	for _, off := range offsets[1:] {
		fmt.Fprintf(&out, "%010d 00000 n \n", off)
	}
	fmt.Fprintf(&out, "trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(offsets), xrefPos)
	return out.Bytes()
}

// BuildPinClockReportPDF renders the pin / clock configuration report to PDF.
// On desktop platforms it embeds the default system Chinese font (Microsoft
// YaHei on Windows) and emits a real vector PDF with tables. If no usable
// system font is available (for example in a browser/WASM build), it falls
// back to the built-in HZK16 bitmap renderer.
func BuildPinClockReportPDF(p *Project) ([]byte, error) {
	r := BuildPinClockReport(p)
	if f := loadReportSystemFont(); f != nil {
		if data, err := renderPinClockReportVectorPDF(r, f); err == nil && len(data) > 0 {
			return data, nil
		}
	}
	pages, err := renderPinClockReportPages(buildPinClockReportLines(r))
	if err != nil {
		return nil, err
	}
	if len(pages) == 0 {
		return nil, fmt.Errorf("报告没有可输出的页面")
	}
	return buildImagePDF(pages, reportPageW, reportPageH), nil
}

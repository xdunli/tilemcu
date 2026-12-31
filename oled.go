package main

import (
	"fmt"
	"image"
	"os"
	"sort"
	"strings"
	"sync"

	"golang.org/x/image/font"
	"golang.org/x/image/font/basicfont"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"
)

// buildOLEDBlockDefs defines dedicated OLED blocks that know about custom text
// and generated 8x8 / 16x16 fonts instead of treating the display like a raw
// byte sink.
func buildOLEDBlockDefs() []*BlockDef {
	ioIn, ioOut := inOut()
	return []*BlockDef{
		{
			Type: "oled.init", Name: "OLED 初始化", Category: CatPeripheral,
			Description: "按 I2C 或 SPI 初始化 SSD1306 / SH1106 OLED 屏幕，并准备本项目需要的 8x8、16x16 中英文点阵字库。",
			Inputs:      ioIn, Outputs: ioOut,
			Params: []ParamDef{
				{Key: "interface", Label: "接口", Kind: "select", Default: "I2C", Options: []string{"I2C", "SPI"}},
				{Key: "bus", Label: "总线实例", Kind: "text", Default: "I2C1", Placeholder: "I2C1 / SPI1"},
				{Key: "address", Label: "I2C 地址", Kind: "text", Default: "0x3C", Placeholder: "0x3C / 0x3D"},
				{Key: "driver", Label: "驱动芯片", Kind: "select", Default: "SSD1306", Options: []string{"SSD1306", "SH1106", "SSD1309"}},
				{Key: "width", Label: "像素宽度", Kind: "number", Default: "128"},
				{Key: "height", Label: "像素高度", Kind: "number", Default: "64"},
			},
			CodeTemplate: "oled_init(iface, bus, address, width, height, driver);",
		},
		{
			Type: "oled.clear", Name: "OLED 清屏", Category: CatPeripheral,
			Description: "清空 OLED 显存并刷新到屏幕。",
			Inputs:      ioIn, Outputs: ioOut,
			CodeTemplate: "oled_clear(); oled_flush();",
		},
		{
			Type: "oled.show", Name: "OLED 显示自定义内容", Category: CatPeripheral,
			Description: "在指定行显示自定义文本或表达式（如 123、Hello、温湿度值、nums[i]）；自动导入 8x8 / 16x16 中英文字库并支持 8x8、8x16、16x16 点阵。",
			Inputs:      ioIn, Outputs: ioOut,
			Params: []ParamDef{
				{Key: "text", Label: "显示内容 / 表达式", Kind: "text", Default: "123", Placeholder: "自定义文本，或 nums[i] / counter 等表达式"},
				{Key: "mode", Label: "内容类型", Kind: "select", Default: "自动", Options: []string{"自动", "文本", "数字", "动态文本"}},
				{Key: "font", Label: "字库尺寸", Kind: "select", Default: "16x16", Options: []string{"16x16", "8x16", "8x8"}},
				{Key: "line", Label: "显示第几行", Kind: "number", Default: "1", Help: "从 1 开始；16x16 可选 1-4 行，8x8 可选 1-8 行"},
				{Key: "col", Label: "起始列（像素）", Kind: "number", Default: "0"},
			},
			CodeTemplate: "oled_show_text(line, \"text\", font_size); /* 或 oled_show_number(line, expr) / oled_show_expr(line, buf, font) */",
		},
	}
}

type oledGlyph struct {
	R   rune
	W   int
	H   int
	BPR int
	Pix []byte // row-major, MSB first
}

func oledFontHeight(fontSpec string) int {
	switch strings.TrimSpace(strings.ToLower(fontSpec)) {
	case "8x8", "8", "8x16":
		if strings.TrimSpace(strings.ToLower(fontSpec)) == "8x16" {
			return 16
		}
		return 8
	default:
		return 16
	}
}

func oledFontKey(fontSpec string) int {
	low := strings.TrimSpace(strings.ToLower(fontSpec))
	if strings.Contains(low, "8x8") {
		return 8
	}
	return 16
}

func oledBlockFontHeight(b *Block) int {
	if b == nil {
		return 16
	}
	return oledFontKey(b.Params["font"])
}

func oledIsLiteralText(s string) bool {
	s = strings.TrimSpace(s)
	if s == "" {
		return true
	}
	// Simple numeric literal or quoted string literal should be shown verbatim.
	if _, err := parseFloatLoose(s); err == nil {
		return true
	}
	if len(s) >= 2 && ((s[0] == '"' && s[len(s)-1] == '"') || (s[0] == '\'' && s[len(s)-1] == '\'')) {
		return true
	}
	// Plain text containing Chinese or spaces is obviously literal text.
	for _, r := range s {
		if r > 127 || r == ' ' || r == '.' || r == '-' || r == '_' || r == ':' || r == '/' {
			return true
		}
		if r == '[' || r == ']' || r == '(' || r == ')' || r == '+' || r == '*' {
			return false
		}
		if r >= 'a' && r <= 'z' {
			// "counter" / "temp" are expressions; "Hello" also looks like an
			// identifier. Treat single identifiers with uppercase as text, all
			// lowercase without digits as expression only when mode=自动? To keep
			// ordinary English words readable, default to literal text.
			_ = r
		}
	}
	return true
}

func parseFloatLoose(s string) (float64, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0, fmt.Errorf("empty")
	}
	var f float64
	_, err := fmt.Sscanf(s, "%f", &f)
	if err != nil {
		return 0, err
	}
	return f, nil
}

func oledLiteralText(s string) (string, bool) {
	s = strings.TrimSpace(s)
	if len(s) >= 2 && ((s[0] == '"' && s[len(s)-1] == '"') || (s[0] == '\'' && s[len(s)-1] == '\'')) {
		return s[1 : len(s)-1], true
	}
	return s, true
}

func oledIsSimpleIdent(s string) bool {
	if s == "" {
		return false
	}
	for i, r := range s {
		if r == '_' || (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (i > 0 && r >= '0' && r <= '9') {
			continue
		}
		return false
	}
	return true
}

// oledValueIsExpression reports whether a display value should be evaluated at
// runtime (array element, variable or arithmetic) instead of emitted verbatim.
func oledValueIsExpression(raw, mode string) bool {
	s := strings.TrimSpace(raw)
	mode = strings.TrimSpace(mode)
	if s == "" {
		return false
	}
	if len(s) >= 2 && ((s[0] == '"' && s[len(s)-1] == '"') || (s[0] == '\'' && s[len(s)-1] == '\'')) {
		return mode == "动态文本"
	}
	if mode == "文本" {
		return false
	}
	if mode == "数字" || mode == "动态文本" {
		return true
	}
	if _, err := parseFloatLoose(s); err == nil {
		return false
	}
	if strings.ContainsAny(s, "[]()+*/%") {
		return true
	}
	if oledIsSimpleIdent(s) {
		// Lowercase identifiers usually denote variables (counter, temp); an
		// uppercase first letter ("Hello") or text with spaces stays literal.
		first := s[0]
		return first >= 'a' && first <= 'z'
	}
	return false
}

func expandOLEDText(b *Block) string {
	if b == nil {
		return ""
	}
	switch b.Type {
	case "oled.show":
		return b.Params["text"]
	case "component.write":
		if ComponentIDFromChoice(b.Params["component"]) == "oled" {
			if strings.TrimSpace(b.Params["value"]) != "" {
				return b.Params["value"]
			}
		}
	}
	return ""
}

// oledGlyphRuneSet collects all runes that the generated font tables must hold.
func oledGlyphRuneSet(p *Project) (map[string]map[rune]bool, map[int]bool) {
	byFont := map[string]map[rune]bool{}
	sizes := map[int]bool{}
	for _, r := range p.Routines {
		for _, raw := range r.Blocks {
			b := expandModelBlock(raw)
			txt := expandOLEDText(b)
			if txt == "" {
				continue
			}
			if b.Type == "oled.show" {
				sizes[oledFontKey(b.Params["font"])] = true
			} else {
				sizes[16] = true
			}
			mode := ""
			if b.Type == "oled.show" {
				mode = strings.TrimSpace(b.Params["mode"])
			}
			if mode == "数字" {
				continue
			}
			text, _ := oledLiteralText(txt)
			// 把工程里出现的全部中英文字符同时放进 8x8 与 16x16 字库，
			// 这样之后在属性面板切换字库尺寸时无需重新扫描也能正常显示。
			// 动态文本 / sprintf 文本里的中文标签也要收进字库。
			for _, fkey := range []string{"8", "16"} {
				if byFont[fkey] == nil {
					byFont[fkey] = map[rune]bool{}
				}
				for _, ch := range text {
					if mode == "动态文本" && ch < 128 && ch != ' ' && ch != ':' && ch != '：' {
						continue
					}
					if ch == '%' || ch == '\\' || ch == '"' {
						continue
					}
					byFont[fkey][ch] = true
				}
			}
		}
	}
	return byFont, sizes
}

var (
	oledFaceMu    sync.Mutex
	oledFaceCache = map[int]font.Face{}
	oledFaceErr   = map[int]bool{}
)

var oledFontCandidates = []struct {
	path  string
	index int
}{
	{`C:\Windows\Fonts\simhei.ttf`, 0},
	{`C:\Windows\Fonts\msyh.ttc`, 0},
	{`C:\Windows\Fonts\simsun.ttc`, 0},
	{`C:\Windows\Fonts\arial.ttf`, 0},
	{`/usr/share/fonts/opentype/noto/NotoSansCJK-Regular.ttc`, 0},
	{`/usr/share/fonts/truetype/wqy/wqy-zenhei.ttc`, 0},
	{`/usr/share/fonts/truetype/dejavu/DejaVuSans.ttf`, 0},
	{`/System/Library/Fonts/PingFang.ttc`, 0},
}

func loadOLEDSystemFace(size int) font.Face {
	oledFaceMu.Lock()
	defer oledFaceMu.Unlock()
	if f, ok := oledFaceCache[size]; ok {
		return f
	}
	if oledFaceErr[size] {
		return basicfont.Face7x13
	}
	for _, cand := range oledFontCandidates {
		raw, err := os.ReadFile(cand.path)
		if err != nil || len(raw) == 0 {
			continue
		}
		var sf *opentype.Font
		if strings.HasSuffix(strings.ToLower(cand.path), ".ttc") {
			col, err := opentype.ParseCollection(raw)
			if err != nil || col.NumFonts() == 0 {
				continue
			}
			f, err := col.Font(cand.index)
			if err != nil {
				continue
			}
			sf = f
		} else {
			f, err := opentype.Parse(raw)
			if err != nil {
				continue
			}
			sf = f
		}
		face, err := opentype.NewFace(sf, &opentype.FaceOptions{Size: float64(size), DPI: 72, Hinting: font.HintingFull})
		if err != nil {
			continue
		}
		oledFaceCache[size] = face
		return face
	}
	oledFaceErr[size] = true
	return basicfont.Face7x13
}

func rasterizeOLEDGlyph(face font.Face, r rune, w, h, ptSize int) []byte {
	img := image.NewAlpha(image.Rect(0, 0, w, h))
	d := font.Drawer{Dst: img, Src: image.Opaque, Face: face}
	m := face.Metrics()
	ascent := m.Ascent.Ceil()
	descent := m.Descent.Ceil()
	lineH := ascent + descent
	baseline := (h-lineH)/2 + ascent
	if baseline <= 0 {
		baseline = ascent
	}
	// Horizontally measure the glyph and center it inside the fixed grid.
	adv := d.MeasureString(string(r)).Ceil()
	x0 := 0
	if adv < w && adv > 0 {
		x0 = (w - adv) / 2
	}
	d.Dot = fixed.P(x0, baseline)
	d.DrawString(string(r))
	bpr := (w + 7) / 8
	pix := make([]byte, bpr*h)
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			a := img.AlphaAt(x, y).A
			if a >= 72 {
				pix[y*bpr+x/8] |= 1 << uint(7-x%8)
			}
		}
	}
	return pix
}

func buildOLEDGlyph(fontKey int, r rune) oledGlyph {
	var w, h, pt int
	if fontKey == 8 {
		w, h = 8, 8
		pt = 8
		if r < 128 {
			pt = 8
		}
	} else {
		if r < 128 {
			w, h = 8, 16
			pt = 14
		} else {
			w, h = 16, 16
			pt = 16
		}
	}
	if r == ' ' {
		return oledGlyph{R: r, W: w, H: h, BPR: (w + 7) / 8, Pix: make([]byte, ((w+7)/8)*h)}
	}
	face := loadOLEDSystemFace(pt)
	pix := rasterizeOLEDGlyph(face, r, w, h, pt)
	return oledGlyph{R: r, W: w, H: h, BPR: (w + 7) / 8, Pix: pix}
}

func buildOLEDFontTables(p *Project) (string, string) {
	byFont, sizes := oledGlyphRuneSet(p)
	// Keep both tables present so the driver never references an undefined symbol.
	sizes[8] = true
	sizes[16] = true
	// Every OLED project gets printable ASCII so counters / numbers / English
	// text always render without a runtime font dependency.
	for fk := range sizes {
		if byFont[fmt.Sprint(fk)] == nil {
			byFont[fmt.Sprint(fk)] = map[rune]bool{}
		}
		for r := rune(32); r <= 126; r++ {
			byFont[fmt.Sprint(fk)][r] = true
		}
	}
	fontKeys := make([]int, 0, len(sizes))
	for k := range sizes {
		fontKeys = append(fontKeys, k)
	}
	sort.Ints(fontKeys)

	var ch strings.Builder
	ch.WriteString("/* 自动生成的 OLED 中英文点阵字库 - TileMCU */\n")
	ch.WriteString("#ifndef OLED_FONT_H\n#define OLED_FONT_H\n\n#include <stdint.h>\n\n")
	ch.WriteString("typedef struct {\n    uint32_t codepoint;\n    uint8_t width;\n    uint8_t height;\n    uint8_t bytes_per_row;\n    const uint8_t *data;\n} oled_glyph_t;\n\n")
	for _, fk := range fontKeys {
		prefix := fmt.Sprintf("oled_font_%d", fk)
		ch.WriteString(fmt.Sprintf("extern const oled_glyph_t %s[];\n", prefix))
		ch.WriteString(fmt.Sprintf("extern const int %s_count;\n", prefix))
	}
	ch.WriteString("\nconst oled_glyph_t *oled_font_lookup(uint32_t codepoint, int font_size);\n")
	ch.WriteString("\n#endif /* OLED_FONT_H */\n")

	var cs strings.Builder
	cs.WriteString("/* 自动生成的 OLED 中英文点阵字库数据（8x8 / 8x16 / 16x16） - TileMCU */\n")
	cs.WriteString("#include \"oled_font.h\"\n#include <stddef.h>\n\n")
	for _, fk := range fontKeys {
		runes := make([]rune, 0, len(byFont[fmt.Sprint(fk)]))
		for r := range byFont[fmt.Sprint(fk)] {
			runes = append(runes, r)
		}
		sort.Slice(runes, func(i, j int) bool { return runes[i] < runes[j] })
		glyphs := make([]oledGlyph, 0, len(runes))
		for _, r := range runes {
			glyphs = append(glyphs, buildOLEDGlyph(fk, r))
		}
		for i, g := range glyphs {
			cs.WriteString(fmt.Sprintf("static const uint8_t %s_g%d[%d] = {", fmt.Sprintf("oled_font_%d", fk), i, len(g.Pix)))
			for j, b := range g.Pix {
				if j%16 == 0 {
					cs.WriteString("\n    ")
				}
				cs.WriteString(fmt.Sprintf("0x%02X,", b))
			}
			cs.WriteString("\n};\n")
		}
		cs.WriteString(fmt.Sprintf("const oled_glyph_t oled_font_%d[] = {\n", fk))
		for i, g := range glyphs {
			cs.WriteString(fmt.Sprintf("    {0x%04X, %d, %d, %d, %s_g%d},\n", g.R, g.W, g.H, g.BPR, fmt.Sprintf("oled_font_%d", fk), i))
		}
		cs.WriteString("};\n")
		cs.WriteString(fmt.Sprintf("const int oled_font_%d_count = %d;\n\n", fk, len(glyphs)))
	}
	cs.WriteString("const oled_glyph_t *oled_font_lookup(uint32_t codepoint, int font_size)\n{\n")
	cs.WriteString("    const oled_glyph_t *table = (font_size <= 8) ? oled_font_8 : oled_font_16;\n")
	cs.WriteString("    int count = (font_size <= 8) ? oled_font_8_count : oled_font_16_count;\n")
	cs.WriteString("    int lo = 0, hi = count - 1;\n")
	cs.WriteString("    while (lo <= hi) {\n        int mid = (lo + hi) / 2;\n")
	cs.WriteString("        if (table[mid].codepoint == codepoint) return &table[mid];\n")
	cs.WriteString("        if (table[mid].codepoint < codepoint) lo = mid + 1; else hi = mid - 1;\n    }\n")
	cs.WriteString("    return NULL;\n}\n")
	return ch.String(), cs.String()
}

const oledHeaderSource = `/* 自动生成的 OLED 显示驱动（SSD1306 / SH1106，I2C / SPI 通用） - TileMCU */
#ifndef OLED_H
#define OLED_H

#ifdef __cplusplus
extern "C" {
#endif

void oled_init(const char *interface, const char *bus, const char *address, int width, int height, const char *driver);
void oled_clear(void);
void oled_flush(void);
void oled_show_text(int line, const char *text, int font_size);
void oled_show_number(int line, int value);

#ifdef __cplusplus
}
#endif

#endif /* OLED_H */
`

const oledDriverSource = `/* 自动生成的 OLED 显示驱动：内置 8x8 / 8x16 / 16x16 点阵渲染与 SSD1306 初始化 */
#include "oled.h"
#include "oled_font.h"
#include "tile_hal.h"
#include <string.h>
#include <stdlib.h>
#include <stdio.h>

static const char *g_oled_bus = "I2C1";
static int g_oled_addr = 0x3C;
static int g_oled_spi = 0;
static int g_oled_width = 128;
static int g_oled_height = 64;
static unsigned char g_oled_fb[128 * 8];

static void oled_cmd(unsigned char c)
{
    if (g_oled_spi) {
        tile_spi_transfer(g_oled_bus, 0x00);
        tile_spi_transfer(g_oled_bus, c);
    } else {
        tile_i2c_write_reg(g_oled_bus, g_oled_addr, 0x00, c);
    }
}

static void oled_data(unsigned char d)
{
    if (g_oled_spi) {
        tile_spi_transfer(g_oled_bus, 0x40);
        tile_spi_transfer(g_oled_bus, d);
    } else {
        tile_i2c_write_reg(g_oled_bus, g_oled_addr, 0x40, d);
    }
}

void oled_clear(void)
{
    memset(g_oled_fb, 0, sizeof(g_oled_fb));
}

void oled_flush(void)
{
    int pages = g_oled_height / 8;
    int page, x;
    if (pages > 8) pages = 8;
    if (pages < 1) pages = 1;
    for (page = 0; page < pages; ++page) {
        oled_cmd((unsigned char)(0xB0 | page));
        oled_cmd(0x00);
        oled_cmd(0x10);
        for (x = 0; x < 128; ++x) oled_data(g_oled_fb[page * 128 + x]);
    }
}

void oled_init(const char *interface, const char *bus, const char *address, int width, int height, const char *driver)
{
    static const unsigned char seq[] = {
        0xAE, 0x20, 0x00, 0xB0, 0xC8, 0x00, 0x10, 0x40, 0x81, 0xCF,
        0xA1, 0xA6, 0xA8, 0x3F, 0xA4, 0xD3, 0x00, 0xD5, 0x80, 0xD9,
        0xF1, 0xDA, 0x12, 0xDB, 0x40, 0x8D, 0x14, 0xAF
    };
    size_t i;
    if (bus && bus[0]) g_oled_bus = bus;
    if (address && address[0]) g_oled_addr = (int)strtol(address, NULL, 0);
    if (address && address[0] == 0) g_oled_addr = 0x3C;
    g_oled_spi = 0;
    if ((interface && strstr(interface, "SPI")) || (bus && strstr(bus, "SPI"))) g_oled_spi = 1;
    if (width > 0) g_oled_width = width > 128 ? 128 : width;
    if (height > 0) g_oled_height = height > 64 ? 64 : height;
    if (g_oled_spi) tile_spi_init(g_oled_bus, "PA5", "PA7", "PA6", "PA4");
    else tile_i2c_init(g_oled_bus, 400000, "PB6", "PB7");
    if (driver && strstr(driver, "SH1106")) {
        oled_cmd(0xAF);
    } else {
        for (i = 0; i < sizeof(seq); ++i) oled_cmd(seq[i]);
    }
    oled_clear();
    oled_flush();
}

static void oled_set_pixel(int x, int y, int on)
{
    if (x < 0 || y < 0 || x >= g_oled_width || y >= g_oled_height) return;
    if (on) g_oled_fb[(y / 8) * 128 + x] |= (unsigned char)(1u << (y % 8));
    else g_oled_fb[(y / 8) * 128 + x] &= (unsigned char)~(1u << (y % 8));
}

static void oled_clear_band(int y, int h)
{
    int yy, xx;
    for (yy = y; yy < y + h; ++yy) {
        for (xx = 0; xx < g_oled_width; ++xx) oled_set_pixel(xx, yy, 0);
    }
}

static uint32_t oled_utf8_next(const unsigned char **pp)
{
    const unsigned char *p = *pp;
    uint32_t cp;
    if (!p || !*p) return 0;
    if (*p < 0x80) {
        cp = *p++;
    } else if ((*p & 0xE0) == 0xC0 && p[1]) {
        cp = ((uint32_t)(p[0] & 0x1F) << 6) | (uint32_t)(p[1] & 0x3F);
        p += 2;
    } else if ((*p & 0xF0) == 0xE0 && p[1] && p[2]) {
        cp = ((uint32_t)(p[0] & 0x0F) << 12) | ((uint32_t)(p[1] & 0x3F) << 6) | (uint32_t)(p[2] & 0x3F);
        p += 3;
    } else if ((*p & 0xF8) == 0xF0 && p[1] && p[2] && p[3]) {
        cp = ((uint32_t)(p[0] & 0x07) << 18) | ((uint32_t)(p[1] & 0x3F) << 12) | ((uint32_t)(p[2] & 0x3F) << 6) | (uint32_t)(p[3] & 0x3F);
        p += 4;
    } else {
        p++;
        cp = '?';
    }
    *pp = p;
    return cp;
}

void oled_show_text(int line, const char *text, int font_size)
{
    const unsigned char *p = (const unsigned char *)(text ? text : "");
    int rowH = (font_size >= 16) ? 16 : 8;
    int y = (line > 0 ? line - 1 : 0) * rowH;
    int x = 0;
    if (y + rowH > g_oled_height) y = g_oled_height - rowH;
    if (y < 0) y = 0;
    oled_clear_band(y, rowH);
    while (p && *p) {
        uint32_t cp = oled_utf8_next(&p);
        const oled_glyph_t *g = oled_font_lookup(cp, font_size >= 16 ? 16 : 8);
        int gy, gx;
        if (!g) g = oled_font_lookup('?', font_size >= 16 ? 16 : 8);
        if (!g) continue;
        if (x + g->width > g_oled_width) break;
        for (gy = 0; gy < g->height; ++gy) {
            for (gx = 0; gx < g->width; ++gx) {
                int bit = (g->data[gy * g->bytes_per_row + gx / 8] >> (7 - (gx % 8))) & 1;
                if (bit) oled_set_pixel(x + gx, y + gy, 1);
            }
        }
        x += g->width + 1;
    }
    oled_flush();
}

void oled_show_number(int line, int value)
{
    char buf[24];
    snprintf(buf, sizeof(buf), "%d", value);
    oled_show_text(line, buf, 16);
}
`

// oledRelativePath is used by tests to assert generated font/driver files.
func oledGeneratedFiles(p *Project) []GeneratedFile {
	fh, fc := buildOLEDFontTables(p)
	return []GeneratedFile{
		{Path: "Core/Inc/oled_font.h", Content: fh},
		{Path: "Core/Src/oled_font.c", Content: fc},
		{Path: "Core/Inc/oled.h", Content: oledHeaderSource},
		{Path: "Core/Src/oled.c", Content: oledDriverSource},
	}
}

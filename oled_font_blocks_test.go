package main

import (
	"strings"
	"testing"
)

func TestOLEDFontBlocks(t *testing.T) {
	for _, typ := range []string{"oled.font_ascii", "oled.font_chars"} {
		if BlockDefByType(typ) == nil {
			t.Fatalf("missing block definition: %s", typ)
		}
	}

	// 自定义字符块：输入 13579 只导入这 5 个数字
	p := NewProject("font_chars_test", "STM32F103C8T6")
	main := p.Main()
	p.AddBlock(main, "oled.init", 0, 0)
	chars := p.AddBlock(main, "oled.font_chars", 0, 0)
	chars.Params["chars"] = "13579"
	_, fc := buildOLEDFontTables(p)
	if !strings.Contains(fc, "oled_font_16_count = 5") {
		t.Fatalf("expected exactly 5 glyphs in 16px table:\n%s", fc)
	}
	if strings.Contains(fc, "oled_font_8_count") {
		t.Fatalf("8px table should not be generated when unused:\n%s", fc)
	}
	for _, cp := range []string{"0x0031", "0x0033", "0x0035", "0x0037", "0x0039"} {
		if !strings.Contains(fc, cp) {
			t.Fatalf("missing expected glyph %s", cp)
		}
	}
	for _, cp := range []string{"0x0030", "0x0032", "0x0034", "0x0036", "0x0038", "0x0041"} {
		if strings.Contains(fc, cp) {
			t.Fatalf("unexpected glyph %s was imported:\n%s", cp, fc)
		}
	}

	// 全部 ASCII 块：固定 95 个可打印字符
	pAll := NewProject("font_ascii_test", "STM32F103C8T6")
	mainAll := pAll.Main()
	pAll.AddBlock(mainAll, "oled.init", 0, 0)
	pAll.AddBlock(mainAll, "oled.font_ascii", 0, 0)
	_, fcAll := buildOLEDFontTables(pAll)
	if !strings.Contains(fcAll, "oled_font_16_count = 95") {
		t.Fatalf("expected 95 glyphs in full ASCII 16px table")
	}
	if strings.Contains(fcAll, "oled_font_8_count") {
		t.Fatalf("8px table should not be generated when unused")
	}
	if !strings.Contains(fcAll, "0x0020") || !strings.Contains(fcAll, "0x007E") {
		t.Fatalf("full ASCII table missing 0x20 or 0x7E")
	}

	// 未添加字库块时，只按 OLED 显示文本按需收集字符，不再自动塞入全部 ASCII
	pText := NewProject("font_text_test", "STM32F103C8T6")
	mainText := pText.Main()
	pText.AddBlock(mainText, "oled.init", 0, 0)
	show := pText.AddBlock(mainText, "oled.show", 0, 0)
	show.Params["text"] = "123"
	show.Params["mode"] = "文本"
	_, fcText := buildOLEDFontTables(pText)
	if !strings.Contains(fcText, "oled_font_16_count = 3") {
		t.Fatalf("expected only 3 glyphs for text 123")
	}
	if strings.Contains(fcText, "oled_font_8_count") {
		t.Fatalf("8px table should not be generated for 16px-only text")
	}
	if strings.Contains(fcText, "0x0034") || strings.Contains(fcText, "0x0041") {
		t.Fatalf("unexpected extra ASCII glyphs in text-only project")
	}

	// 字库块是有输入/输出口的普通流程块，代码生成不应报警告。
	pFlow := NewProject("font_flow_test", "STM32F103C8T6")
	mainFlow := pFlow.Main()
	i2c := pFlow.AddBlock(mainFlow, "i2c.init", 0, 0)
	oled := pFlow.AddBlock(mainFlow, "oled.init", 0, 0)
	fcBlock := pFlow.AddBlock(mainFlow, "oled.font_chars", 0, 0)
	fcBlock.Params["chars"] = "13579"
	showFlow := pFlow.AddBlock(mainFlow, "oled.show", 0, 0)
	showFlow.Params["text"] = "135"
	showFlow.Params["mode"] = "文本"
	pFlow.AddEdge(mainFlow, i2c.ID, "out", oled.ID, "in")
	pFlow.AddEdge(mainFlow, oled.ID, "out", fcBlock.ID, "in")
	pFlow.AddEdge(mainFlow, fcBlock.ID, "out", showFlow.ID, "in")
	gen := GenerateProjectForTarget(pFlow)
	for _, w := range gen.Warnings {
		if strings.Contains(w, "未知块类型") {
			t.Fatalf("codegen reported unknown block warning: %v", w)
		}
	}
	joined := ""
	for _, f := range gen.Files {
		if f.Path == "Core/Src/main.c" || f.Path == "Core/Src/blocks.c" {
			joined += f.Content
		}
	}
	if !strings.Contains(joined, "oled_show_text(") {
		t.Fatalf("flow after font block did not continue to oled.show")
	}
}

func TestOLEDOnDemandPerSizeAndHZK16Punctuation(t *testing.T) {
	p := NewProject("oled_on_demand_test", "STM32F103C8T6")
	main := p.Main()
	initB := p.AddBlock(main, "oled.init", 0, 0)
	show16 := p.AddBlock(main, "oled.show", 0, 0)
	show16.Params["text"] = "温度？！"
	show16.Params["mode"] = "文本"
	show16.Params["font"] = "16x16"
	show8 := p.AddBlock(main, "oled.show", 0, 0)
	show8.Params["text"] = "AB"
	show8.Params["mode"] = "文本"
	show8.Params["font"] = "8x8"
	p.AddEdge(main, initB.ID, "out", show16.ID, "in")
	p.AddEdge(main, show16.ID, "out", show8.ID, "in")

	byFont, sizes := oledGlyphRuneSet(p)
	if !sizes[8] || !sizes[16] {
		t.Fatalf("expected both sizes when project uses both, got %v", sizes)
	}
	if byFont["16"]['B'] {
		t.Fatalf("8px-only character B leaked into 16px table")
	}
	if byFont["8"]['温'] {
		t.Fatalf("16px-only character 温 leaked into 8px table")
	}
	fh, fc := buildOLEDFontTables(p)
	if !strings.Contains(fh, "OLED_FONT_HAS_8") || !strings.Contains(fh, "OLED_FONT_HAS_16") {
		t.Fatalf("font header missing per-size macros:\n%s", fh)
	}
	for _, cp := range []string{"0x6E29", "0x5EA6", "0xFF1F", "0xFF01"} {
		if !strings.Contains(fc, cp) {
			t.Fatalf("font C missing glyph %s for Chinese punctuation / text", cp)
		}
	}
	if !strings.Contains(fh, "oled_font_8[]") || !strings.Contains(fh, "oled_font_16[]") {
		t.Fatalf("font header missing expected table declarations:\n%s", fh)
	}
	for _, r := range []rune{'？', '！', '温', '度'} {
		if hzk, ok := oledHZKGlyph16(r); !ok || len(hzk) != 32 {
			t.Fatalf("HZK16 glyph missing for %q", r)
		}
		g := buildOLEDGlyph(16, r)
		if len(g.Pix) != 32 {
			t.Fatalf("16px glyph %q has %d bytes", r, len(g.Pix))
		}
		nonzero := false
		for _, b := range g.Pix {
			if b != 0 {
				nonzero = true
				break
			}
		}
		if !nonzero {
			t.Fatalf("16px glyph %q is blank", r)
		}
	}
	g8 := buildOLEDGlyph(8, '？')
	if len(g8.Pix) != 8 {
		t.Fatalf("8px HZK-downsampled glyph has %d bytes, want 8", len(g8.Pix))
	}
	nonzero8 := false
	for _, b := range g8.Pix {
		if b != 0 {
			nonzero8 = true
			break
		}
	}
	if !nonzero8 {
		t.Fatalf("8px HZK-downsampled glyph is blank")
	}
}

func TestOLEDInvertBlockCodegen(t *testing.T) {
	def := BlockDefByType("oled.invert")
	if def == nil {
		t.Fatalf("missing oled.invert block definition")
	}
	p := NewProject("oled_invert_test", "STM32F103C8T6")
	main := p.Main()
	initB := p.AddBlock(main, "oled.init", 0, 0)
	invOn := p.AddBlock(main, "oled.invert", 0, 0)
	invOn.Params["mode"] = "反色显示"
	invOff := p.AddBlock(main, "oled.invert", 0, 0)
	invOff.Params["mode"] = "正常显示"
	p.AddEdge(main, initB.ID, "out", invOn.ID, "in")
	p.AddEdge(main, invOn.ID, "out", invOff.ID, "in")
	gen := GenerateProject(p)
	byPath := map[string]string{}
	for _, f := range gen.Files {
		byPath[f.Path] = f.Content
	}
	allC := byPath["Core/Src/main.c"] + "\n" + byPath["Core/Src/blocks.c"]
	if !strings.Contains(allC, "oled_invert(1);") || !strings.Contains(allC, "oled_invert(0);") {
		t.Fatalf("generated C missing oled_invert on/off calls:\n%s", allC)
	}
	if !strings.Contains(byPath["Core/Inc/oled.h"], "void oled_invert(int invert);") {
		t.Fatalf("oled.h missing oled_invert declaration")
	}
	if !strings.Contains(byPath["Core/Src/oled.c"], "0xA7") || !strings.Contains(byPath["Core/Src/oled.c"], "0xA6") {
		t.Fatalf("oled.c missing hardware invert commands 0xA7/0xA6")
	}
}

func TestOLEDFontSelectionOverridesTextASCII(t *testing.T) {
	// 工程显式使用字库块时，显示文本不再偷偷把其他 ASCII 字符塞进字库。
	// 显示文本即使写了 0123456789，字库块选 13579 也只能生成 5 个字形。
	p := NewProject("font_override_test", "STM32F103C8T6")
	main := p.Main()
	p.AddBlock(main, "oled.init", 0, 0)
	show := p.AddBlock(main, "oled.show", 0, 0)
	show.Params["text"] = "0123456789"
	show.Params["mode"] = "文本"
	fcBlock := p.AddBlock(main, "oled.font_chars", 0, 0)
	fcBlock.Params["chars"] = "13579"
	_, fc := buildOLEDFontTables(p)
	if !strings.Contains(fc, "oled_font_16_count = 5") {
		t.Fatalf("font block should control ASCII exactly (want 5 glyphs):\n%s", fc)
	}
	for _, cp := range []string{"0x0030", "0x0032", "0x0034", "0x0036", "0x0038"} {
		if strings.Contains(fc, cp) {
			t.Fatalf("display text leaked ASCII %s despite font block selection", cp)
		}
	}
	// 中文仍按显示文本按需收集，不受 ASCII 字库块影响。
	p2 := NewProject("font_override_cn_test", "STM32F103C8T6")
	main2 := p2.Main()
	p2.AddBlock(main2, "oled.init", 0, 0)
	showCN := p2.AddBlock(main2, "oled.show", 0, 0)
	showCN.Params["text"] = "温度246"
	showCN.Params["mode"] = "文本"
	fc2 := p2.AddBlock(main2, "oled.font_chars", 0, 0)
	fc2.Params["chars"] = "13579"
	_, fcCN := buildOLEDFontTables(p2)
	for _, cp := range []string{"0x6E29", "0x5EA6", "0x0035", "0x0037", "0x0039"} {
		if !strings.Contains(fcCN, cp) {
			t.Fatalf("missing expected glyph %s:\n%s", cp, fcCN)
		}
	}
	for _, cp := range []string{"0x0032", "0x0034", "0x0036"} {
		if strings.Contains(fcCN, cp) {
			t.Fatalf("display text leaked ASCII %s despite font block selection", cp)
		}
	}
}

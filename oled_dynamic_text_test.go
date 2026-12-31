package main

import (
	"strings"
	"testing"
)

func oledDynamicTextCodegen(t *testing.T, text, layout string) string {
	t.Helper()
	p := NewProject("oled_dynamic_text", "STM32F103C8T6")
	main := p.Main()
	initB := p.AddBlock(main, "oled.init", 0, 0)
	show := p.AddBlock(main, "oled.show", 0, 0)
	show.Params["text"] = text
	show.Params["mode"] = "动态文本"
	show.Params["font"] = "16x16"
	show.Params["line"] = "1"
	if layout != "" {
		show.Params["layout"] = layout
	}
	p.AddEdge(main, initB.ID, "out", show.ID, "in")
	gen := GenerateProject(p)
	var code strings.Builder
	for _, f := range gen.Files {
		if f.Path == "Core/Src/main.c" || f.Path == "Core/Src/blocks.c" {
			code.WriteString(f.Content)
			code.WriteString("\n")
		}
	}
	return code.String()
}

func TestOLEDDynamicTextPlainTextGetsQuoted(t *testing.T) {
	cases := []struct {
		name    string
		text    string
		layout  string
		want    string
		wantNot string
	}{
		{
			name:    "中文和中文标点",
			text:    "苹果吃苹果？！",
			want:    `oled_show_text(1, "苹果吃苹果？！", 16);`,
			wantNot: `(const char *)(苹果吃苹果？！)`,
		},
		{
			name:    "英文句子",
			text:    "Hello World",
			want:    `oled_show_text(1, "Hello World", 16);`,
			wantNot: `(const char *)(Hello World)`,
		},
		{
			name:    "普通英文单词不加引号也按文本",
			text:    "Hello",
			want:    `oled_show_text(1, "Hello", 16);`,
			wantNot: `(const char *)(Hello)`,
		},
		{
			name: "已经带双引号保持字面量",
			text: `"苹果吃苹果？！"`,
			want: `oled_show_text(1, "苹果吃苹果？！", 16);`,
		},
		{
			name: "普通单引号文本去掉外层引号",
			text: `'苹果吃苹果？！'`,
			want: `oled_show_text(1, "苹果吃苹果？！", 16);`,
		},
		{
			name:   "多行中文按字面量输出",
			text:   "第一行\n第二行？！",
			layout: "多行",
			want:   `oled_show_text(1, "第一行\n第二行？！", 16);`,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			code := oledDynamicTextCodegen(t, tc.text, tc.layout)
			if !strings.Contains(code, tc.want) {
				t.Fatalf("generated code missing %q:\n%s", tc.want, code)
			}
			if tc.wantNot != "" && strings.Contains(code, tc.wantNot) {
				t.Fatalf("generated code still treats plain text as expression %q:\n%s", tc.wantNot, code)
			}
		})
	}
}

func TestOLEDDynamicTextExpressionsStillWork(t *testing.T) {
	cases := []struct {
		text string
		want string
	}{
		{"buf", `(const char *)(buf)`},
		{"temp_str", `(const char *)(temp_str)`},
		{"OLED_BUF", `(const char *)(OLED_BUF)`},
		{"TempStr", `(const char *)(TempStr)`},
		{"sprintf(buf, \"%d\", n)", `(const char *)(sprintf(buf, "%d", n))`},
		{"nums[i]", `(const char *)(nums[i])`},
	}
	for _, tc := range cases {
		t.Run(tc.text, func(t *testing.T) {
			code := oledDynamicTextCodegen(t, tc.text, "")
			if !strings.Contains(code, tc.want) {
				t.Fatalf("generated code missing dynamic expression %q:\n%s", tc.want, code)
			}
		})
	}
}

func TestOLEDDynamicTextGlyphCollectionAndPreview(t *testing.T) {
	// 动态文本里的普通中文按字面量显示，按需字库必须包含这些中文和标点。
	p := NewProject("oled_dynamic_glyphs_cn", "STM32F103C8T6")
	main := p.Main()
	p.AddBlock(main, "oled.init", 0, 0)
	show := p.AddBlock(main, "oled.show", 0, 0)
	show.Params["text"] = "苹果吃苹果？！"
	show.Params["mode"] = "动态文本"
	_, fc := buildOLEDFontTables(p)
	if !strings.Contains(fc, "oled_font_16_count = 5") {
		t.Fatalf("expected 5 unique glyphs (苹果吃？！) for dynamic Chinese literal:\n%s", fc)
	}
	for _, cp := range []string{"0x82F9", "0x679C", "0x5403", "0xFF1F", "0xFF01"} {
		if !strings.Contains(fc, cp) {
			t.Fatalf("font table missing glyph %s for dynamic Chinese literal", cp)
		}
	}

	// 动态文本里的普通英文文本也要按字面量收集字形，而不是只生成数字字库。
	pEn := NewProject("oled_dynamic_glyphs_en", "STM32F103C8T6")
	mainEn := pEn.Main()
	pEn.AddBlock(mainEn, "oled.init", 0, 0)
	showEn := pEn.AddBlock(mainEn, "oled.show", 0, 0)
	showEn.Params["text"] = "OK"
	showEn.Params["mode"] = "动态文本"
	_, fcEn := buildOLEDFontTables(pEn)
	if !strings.Contains(fcEn, "oled_font_16_count = 2") {
		t.Fatalf("expected exactly O and K glyphs for dynamic ASCII literal:\n%s", fcEn)
	}
	if !strings.Contains(fcEn, "0x004F") || !strings.Contains(fcEn, "0x004B") {
		t.Fatalf("font table missing O/K glyphs for dynamic ASCII literal")
	}
	if strings.Contains(fcEn, "0x0030") {
		t.Fatalf("dynamic ASCII literal must not fall back to importing all digits:\n%s", fcEn)
	}

	b := &Block{Type: "oled.show", Params: map[string]string{"text": "苹果吃苹果？！", "mode": "动态文本"}}
	if text, dynamic := oledTextPreviewContent(b); dynamic || text != "苹果吃苹果？！" {
		t.Fatalf("preview should show literal text (dynamic=false), got %q dynamic=%v", text, dynamic)
	}
	bExpr := &Block{Type: "oled.show", Params: map[string]string{"text": "buf", "mode": "动态文本"}}
	if _, dynamic := oledTextPreviewContent(bExpr); !dynamic {
		t.Fatalf("preview should keep real expression buf as dynamic")
	}
}

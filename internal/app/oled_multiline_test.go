package app

import (
	"image"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

func oledMultilineGeneratedFile(gen *GeneratedProject, path string) string {
	if gen == nil {
		return ""
	}
	for _, f := range gen.Files {
		if f.Path == path {
			return f.Content
		}
	}
	return ""
}

func oledPreviewLitCount(img image.Image, y0, y1 int) int {
	if img == nil {
		return 0
	}
	b := img.Bounds()
	lit := 0
	for y := y0; y < y1 && y < b.Dy(); y++ {
		for x := 0; x < b.Dx(); x++ {
			r, _, _, _ := img.At(x, y).RGBA()
			if r > 0x8000 {
				lit++
			}
		}
	}
	return lit
}

func TestOLEDShowMultilineBlockDefinitionAndInspectorParams(t *testing.T) {
	def := BlockDefByType("oled.show")
	if def == nil {
		t.Fatal("missing oled.show block definition")
	}
	var layout *ParamDef
	for i := range def.Params {
		if def.Params[i].Key == "layout" {
			layout = &def.Params[i]
			break
		}
	}
	if layout == nil {
		t.Fatal("oled.show missing layout parameter")
	}
	if layout.Default != "单行" || len(layout.Options) != 2 || layout.Options[0] != "单行" || layout.Options[1] != "多行" {
		t.Fatalf("layout parameter = %+v, want 单行/多行 select", *layout)
	}

	p := NewProject("oled_multiline_inspector", "STM32F103C8T6")
	b := p.AddBlock(p.Main(), "oled.show", 0, 0)
	a := &App{proj: p, paramBufs: map[string]*string{}}
	textParamMultiline := func() bool {
		for _, pd := range a.visibleParams(b) {
			if pd.Key == "text" {
				return pd.Multiline
			}
		}
		t.Fatal("missing text parameter")
		return false
	}
	if textParamMultiline() {
		t.Fatal("single-line oled.show should keep a single-line text input")
	}
	b.Params["layout"] = "多行"
	if !textParamMultiline() {
		t.Fatal("multi-line oled.show should expose a multi-line text input")
	}
}

func TestOLEDShowMultilineCodegenFontsAndDriver(t *testing.T) {
	p := NewProject("oled_multiline_codegen", "STM32F103C8T6")
	main := p.Main()
	initB := p.AddBlock(main, "oled.init", 0, 0)
	show := p.AddBlock(main, "oled.show", 0, 0)
	show.Params["layout"] = "多行"
	show.Params["text"] = "温度 25%\n湿度 60%"
	show.Params["mode"] = "自动"
	show.Params["font"] = "16x16"
	show.Params["line"] = "2"
	p.AddEdge(main, initB.ID, "out", show.ID, "in")

	gen := GenerateProject(p)
	mainC := oledMultilineGeneratedFile(gen, "Core/Src/main.c")
	if !strings.Contains(mainC, `oled_show_text(2, "温度 25%\n湿度 60%", 16);`) {
		t.Fatalf("multiline call not generated with newline escape and preserved text:\n%s", mainC)
	}
	if strings.Contains(mainC, "oled_show_number(") || strings.Contains(mainC, "oled_show_number_font(") {
		t.Fatalf("multiline text with %% must stay literal, got numeric expression call:\n%s", mainC)
	}

	driverC := oledMultilineGeneratedFile(gen, "Core/Src/oled.c")
	if !strings.Contains(driverC, "if (cp == '\\n')") {
		t.Fatalf("generated oled.c does not handle newline characters")
	}
	if !strings.Contains(driverC, "y += rowH;") || !strings.Contains(driverC, "oled_clear_band(y, rowH);") {
		t.Fatalf("generated oled.c does not advance and clear each OLED row")
	}

	fontC := oledMultilineGeneratedFile(gen, "Core/Src/oled_font.c")
	for _, cp := range []string{"0x6E29", "0x5EA6", "0x0032", "0x0035", "0x0025", "0x0030", "0x0036"} {
		if !strings.Contains(fontC, cp) {
			t.Fatalf("generated font table missing glyph %s for multiline text", cp)
		}
	}
}

func TestOLEDShowMultilinePreviewRows(t *testing.T) {
	p := NewProject("oled_multiline_preview", "STM32F103C8T6")
	main := p.Main()
	initB := p.AddBlock(main, "oled.init", 0, 0)
	initB.Params["width"] = "128"
	initB.Params["height"] = "64"
	show := p.AddBlock(main, "oled.show", 0, 0)
	show.Params["layout"] = "多行"
	show.Params["text"] = "A\nB"
	show.Params["mode"] = "文本"
	show.Params["font"] = "16x16"
	show.Params["line"] = "2"

	img := RenderOLEDTextPreview(p, show, 1)
	if img == nil {
		t.Fatal("multiline text preview is nil")
	}
	if b := img.Bounds(); b.Dx() != 128 || b.Dy() != 64 {
		t.Fatalf("preview bounds = %dx%d, want 128x64", b.Dx(), b.Dy())
	}
	if n := oledPreviewLitCount(img, 0, 16); n != 0 {
		t.Fatalf("row 1 should be blank when starting at line 2, got %d lit pixels", n)
	}
	if n := oledPreviewLitCount(img, 16, 32); n == 0 {
		t.Fatal("line 1 of multiline text was not rendered in row 2")
	}
	if n := oledPreviewLitCount(img, 32, 48); n == 0 {
		t.Fatal("line 2 of multiline text was not rendered in row 3")
	}
	if n := oledPreviewLitCount(img, 48, 64); n != 0 {
		t.Fatalf("unexpected pixels below the two multiline rows: %d", n)
	}

	// CRLF + blank line should advance rows exactly like the generated driver.
	show.Params["line"] = "1"
	show.Params["text"] = "A\r\n\r\nB"
	img = RenderOLEDTextPreview(p, show, 1)
	if oledPreviewLitCount(img, 0, 16) == 0 || oledPreviewLitCount(img, 16, 32) != 0 || oledPreviewLitCount(img, 32, 48) == 0 {
		t.Fatal("CRLF / blank line did not map to rows 1, blank row, row 3")
	}

	// Overflow below the screen is dropped, not clamped onto the last row.
	show.Params["line"] = "3"
	show.Params["text"] = "A\nB\nC"
	img = RenderOLEDTextPreview(p, show, 1)
	if oledPreviewLitCount(img, 32, 48) == 0 || oledPreviewLitCount(img, 48, 64) == 0 {
		t.Fatal("first two lines from row 3 should still render")
	}
}

func TestOLEDShowMultilinePreviewAndTextPreserveSpaces(t *testing.T) {
	p := NewProject("oled_multiline_text", "STM32F103C8T6")
	show := p.AddBlock(p.Main(), "oled.show", 0, 0)
	show.Params["layout"] = "多行"
	show.Params["text"] = "  温度 25%\n  湿度 60%"
	show.Params["mode"] = "自动"
	text, dynamic := oledTextPreviewContent(show)
	if dynamic {
		t.Fatal("multiline auto text should not be treated as a dynamic expression")
	}
	if text != "  温度 25%\n  湿度 60%" {
		t.Fatalf("multiline preview text trimmed or changed: %q", text)
	}
}

func TestOLEDShowMultilineGeneratedProjectCompiles(t *testing.T) {
	if findCompiler("gcc") == nil {
		t.Skip("host gcc not available")
	}
	p := NewProject("oled_multiline_compile", "STM32F103C8T6")
	main := p.Main()
	initB := p.AddBlock(main, "oled.init", 0, 0)
	show := p.AddBlock(main, "oled.show", 0, 0)
	show.Params["layout"] = "多行"
	show.Params["text"] = "温度 25%\n湿度 60%\nLine 3"
	show.Params["mode"] = "自动"
	show.Params["font"] = "16x16"
	show.Params["line"] = "1"
	p.AddEdge(main, initB.ID, "out", show.ID, "in")
	res := CompileProject(p, "gcc")
	if res == nil || !res.OK {
		t.Fatalf("generated multiline OLED project failed to compile: %+v", res)
	}
}

func TestOLEDShowMultilineInspectorRendersTextArea(t *testing.T) {
	a := newApp()
	a.dismissModeHint()
	p := NewProject("oled_multiline_ui", "STM32F103C8T6")
	b := p.AddBlock(p.Main(), "oled.show", 100, 100)
	b.Params["layout"] = "多行"
	b.Params["text"] = "第一行\n第二行"
	a.proj = p
	a.curRoutineID = p.MainRoutine
	a.syncEditors()
	a.selectedBlockID = b.ID
	a.applyAIChatResult(AIChatResult{ProjectChanged: true, Replaced: true, RoutineID: p.MainRoutine})
	defer func() {
		if r := recover(); r != nil {
			t.Fatalf("multiline oled.show inspector render panicked: %v", r)
		}
	}()
	tt := ui.NewTester(a.view, 1280, 800)
	tt.Move(500, 400)
	tt.Move(120, 400)
}

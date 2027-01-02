package app

import (
	"fmt"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestOLEDPixelArtPackResizeAndPreview(t *testing.T) {
	w, h := 8, 8
	pix := make([]bool, w*h)
	pix[0] = true
	pix[2*w+3] = true
	data := oledPixelDataFromBools(pix, w, h)
	if len(data) != 8 {
		t.Fatalf("unexpected data len: %d", len(data))
	}
	if data[0] != 0x80 {
		t.Fatalf("expected top-left pixel bit 0x80, got 0x%02X", data[0])
	}
	if data[2] != 1<<uint(7-3) {
		t.Fatalf("unexpected row 2 byte: 0x%02X", data[2])
	}
	round := oledPixelBoolsFromData(data, w, h)
	for i, want := range pix {
		if round[i] != want {
			t.Fatalf("round trip mismatch at %d", i)
		}
	}
	// Resizing preserves top-left pixels and clears the rest.
	big := oledPixelResize(pix, 8, 8, 16, 16)
	if len(big) != 256 || !big[0] || !big[2*16+3] || big[15] {
		t.Fatalf("resize did not preserve/clear pixels")
	}
	pngBytes, err := oledPixelPNG(pix, w, h)
	if err != nil || len(pngBytes) == 0 {
		t.Fatalf("pixel png encode failed: %v", err)
	}
	src, _, ow, oh, err := DecodeOLEDImageSource(pngBytes)
	if err != nil || src == nil || ow != 8 || oh != 8 {
		t.Fatalf("pixel png decode failed: %v (%dx%d)", err, ow, oh)
	}
	if src.RGBAAt(0, 0).R < 200 || src.RGBAAt(1, 0).R > 50 {
		t.Fatalf("pixel png colors not black/white")
	}
}

func TestOLEDPixelFontBlockCodegenAndPreview(t *testing.T) {
	p := NewProject("pixel_font_codegen", "STM32F103C8T6")
	r := p.Main()
	initB := p.AddBlock(r, "oled.init", 0, 0)
	initB.Params["interface"] = "I2C"
	initB.Params["bus"] = "I2C1"
	fontB := p.AddBlock(r, "oled.font_pixel", 0, 0)
	fontB.Params["char"] = "★"
	fontB.Params["size"] = "16x16"
	pix := make([]bool, 16*16)
	for y := 0; y < 16; y++ {
		pix[y*16] = true // a bright left column, unlike any built-in star glyph
	}
	data := oledPixelDataFromBools(pix, 16, 16)
	fontB.Params["data"] = FormatOLEDImageHex(data)
	showB := p.AddBlock(r, "oled.show", 0, 0)
	showB.Params["text"] = "★"
	showB.Params["mode"] = "文本"
	showB.Params["font"] = "16x16"
	showB.Params["line"] = "1"
	p.AddEdge(r, initB.ID, "out", fontB.ID, "in")
	p.AddEdge(r, fontB.ID, "out", showB.ID, "in")

	spec, ok := parseOLEDPixelFontBlock(fontB)
	if !ok || spec.R != '★' || spec.FontKey != 16 || spec.W != 16 || spec.H != 16 {
		t.Fatalf("parseOLEDPixelFontBlock failed: %+v ok=%v", spec, ok)
	}
	if g, ok := oledCustomGlyphFor(p, 16, '★'); !ok || len(g.Pix) != 32 || g.Pix[0] != 0x80 {
		t.Fatalf("custom glyph lookup failed: ok=%v glyph=%+v", ok, g)
	}
	gen := GenerateProjectForTarget(p)
	var fc string
	for _, f := range gen.Files {
		if f.Path == "Core/Src/oled_font.c" {
			fc = f.Content
		}
	}
	if fc == "" {
		t.Fatal("missing generated oled_font.c")
	}
	if !strings.Contains(fc, "0x2605") {
		t.Fatalf("generated font table missing custom rune U+2605")
	}
	seq := ""
	for i := 0; i < 4; i++ {
		seq += fmt.Sprintf("0x%02X,", data[i])
	}
	if !strings.Contains(fc, seq) {
		t.Fatalf("generated font table does not contain custom glyph bytes %q", seq)
	}
	if len(gen.Warnings) != 0 {
		// Only fail on genuinely unknown block warnings; other pin warnings may exist.
		for _, w := range gen.Warnings {
			if strings.Contains(w, "未知块类型") {
				t.Fatalf("unexpected unknown block warning: %v", w)
			}
		}
	}
	// Text preview must use the same custom glyph as codegen.
	img := RenderOLEDTextPreview(p, showB, 1)
	if img == nil {
		t.Fatal("text preview is nil")
	}
	lit := func(x, y int) bool {
		rr, _, _, _ := img.At(x, y).RGBA()
		return rr > 0x8000
	}
	if !lit(0, 10) || lit(15, 10) {
		t.Fatalf("preview did not use custom pixel glyph: left column lit=%v right=%v", lit(0, 10), lit(15, 10))
	}
}

func TestOLEDPixelFont8x8Codegen(t *testing.T) {
	p := NewProject("pixel_font_8", "STM32F103C8T6")
	r := p.Main()
	initB := p.AddBlock(r, "oled.init", 0, 0)
	fontB := p.AddBlock(r, "oled.font_pixel", 0, 0)
	fontB.Params["char"] = "A"
	fontB.Params["size"] = "8x8"
	pix := make([]bool, 8*8)
	pix[0] = true
	pix[63] = true
	fontB.Params["data"] = FormatOLEDImageHex(oledPixelDataFromBools(pix, 8, 8))
	showB := p.AddBlock(r, "oled.show", 0, 0)
	showB.Params["text"] = "A"
	showB.Params["mode"] = "文本"
	showB.Params["font"] = "8x8"
	showB.Params["line"] = "1"
	p.AddEdge(r, initB.ID, "out", fontB.ID, "in")
	p.AddEdge(r, fontB.ID, "out", showB.ID, "in")
	gen := GenerateProjectForTarget(p)
	var fc string
	for _, f := range gen.Files {
		if f.Path == "Core/Src/oled_font.c" {
			fc = f.Content
		}
	}
	if !strings.Contains(fc, "oled_font_8_count = 1") || !strings.Contains(fc, "0x0041") {
		t.Fatalf("8x8 custom glyph missing:\n%s", fc)
	}
	// 16 table must not be generated when the project only uses 8x8.
	if strings.Contains(fc, "oled_font_16_count") {
		t.Fatalf("unused 16px table generated for 8x8-only project")
	}
	if g, ok := oledCustomGlyphFor(p, 8, 'A'); !ok || g.W != 8 || g.H != 8 || g.Pix[0] != 0x80 || g.Pix[7] != 0x01 {
		t.Fatalf("8x8 custom glyph mismatch: %+v ok=%v", g, ok)
	}
}

func TestOLEDPixelArtApplyFontAndImage(t *testing.T) {
	p := NewProject("pixel_art_apply", "STM32F103C8T6")
	r := p.Main()
	fontB := p.AddBlock(r, "oled.font_pixel", 0, 0)
	imgB := p.AddBlock(r, "oled.image", 0, 0)
	a := newApp()
	a.dismissModeHint()
	a.proj = p
	a.curRoutineID = p.MainRoutine

	// Draw an 8x8 custom font glyph and save it.
	a.openPixelArtFont(fontB.ID)
	if !a.pixelArtOpen || a.pixelArtDraft.Mode != "font" {
		t.Fatal("pixel art font modal did not open")
	}
	a.pixelArtDraft.Char = "A"
	a.pixelArtDraft.Size = "8x8"
	a.pixelArtDraft.resizeTo(8, 8)
	a.pixelArtDraft.Pixels[3*8+2] = true
	a.applyPixelArtDraft()
	if a.pixelArtOpen {
		t.Fatal("pixel art modal should close after save")
	}
	spec, ok := parseOLEDPixelFontBlock(fontB)
	if !ok || spec.R != 'A' || spec.W != 8 || spec.H != 8 || len(spec.Data) != 8 {
		t.Fatalf("font block not saved correctly: %+v ok=%v params=%v", spec, ok, fontB.Params)
	}
	if spec.Data[3]&(1<<uint(7-2)) == 0 {
		t.Fatalf("saved glyph missing expected pixel: data=%v", spec.Data)
	}
	// Reopen: pixels must be restored from block data.
	a.openPixelArtFont(fontB.ID)
	if len(a.pixelArtDraft.Pixels) != 64 || !a.pixelArtDraft.Pixels[3*8+2] {
		t.Fatalf("reopened pixel art lost saved pixels")
	}
	a.pixelArtOpen = false

	// Draw a 16x8 image in the image block.
	a.openPixelArtImage(imgB.ID)
	if !a.pixelArtOpen || a.pixelArtDraft.Mode != "image" {
		t.Fatal("pixel art image modal did not open")
	}
	a.pixelArtDraft.resizeTo(16, 8)
	a.pixelArtDraft.Symbol = "pixel_logo"
	a.pixelArtDraft.Pixels[7*16+15] = true
	a.applyPixelArtDraft()
	if a.pixelArtOpen {
		t.Fatal("pixel art image modal should close after save")
	}
	data, w, h, err := oledImageBlockData(imgB)
	if err != nil || w != 16 || h != 8 || len(data) != 16 {
		t.Fatalf("image block data mismatch: w=%d h=%d len=%d err=%v", w, h, len(data), err)
	}
	if data[15]&0x01 == 0 {
		t.Fatalf("image block missing bottom-right pixel: %v", data)
	}
	if strings.TrimSpace(imgB.Params["src"]) == "" || imgB.Params["symbol"] != "pixel_logo" {
		t.Fatalf("image block source/symbol not saved: %v", imgB.Params)
	}
	if oledImageBlockPreview(imgB, 2) == nil {
		t.Fatal("image preview nil after pixel art save")
	}
}

func TestOLEDPixelArtPointerDrawing(t *testing.T) {
	p := NewProject("pixel_art_input", "STM32F103C8T6")
	fontB := p.AddBlock(p.Main(), "oled.font_pixel", 0, 0)
	a := newApp()
	a.dismissModeHint()
	a.proj = p
	a.curRoutineID = p.MainRoutine
	a.openPixelArtFont(fontB.ID)
	a.pixelArtDraft.resizeTo(16, 16)
	a.pixelArtDraft.Tool = "点亮"
	a.pixelArtRect = ui.Rect{X: 0, Y: 0, W: 160, H: 160}
	if !a.pixelArtInput(ui.InputEvent{Kind: ui.InputPointerDown, Button: 0, X: 5, Y: 5}) {
		t.Fatal("pointer down not handled")
	}
	if !a.pixelArtDraft.Pixels[0] {
		t.Fatal("click did not light pixel 0")
	}
	if !a.pixelArtInput(ui.InputEvent{Kind: ui.InputPointerMove, Button: 0, X: 35, Y: 5}) {
		t.Fatal("pointer drag not handled")
	}
	for x := 0; x <= 3; x++ {
		if !a.pixelArtDraft.Pixels[x] {
			t.Fatalf("drag line did not light pixel %d", x)
		}
	}
	a.pixelArtInput(ui.InputEvent{Kind: ui.InputPointerUp, Button: 0})
	// Right click erases even while the current tool is 画笔.
	if !a.pixelArtInput(ui.InputEvent{Kind: ui.InputPointerDown, Button: 1, X: 5, Y: 5}) {
		t.Fatal("right click not handled")
	}
	if a.pixelArtDraft.Pixels[0] {
		t.Fatal("right click did not erase pixel 0")
	}
	a.pixelArtInput(ui.InputEvent{Kind: ui.InputPointerUp, Button: 1})
}

func TestOLEDPixelArtInspectorAndDialogRender(t *testing.T) {
	p := NewProject("pixel_art_ui", "STM32F103C8T6")
	r := p.Main()
	initB := p.AddBlock(r, "oled.init", 0, 0)
	fontB := p.AddBlock(r, "oled.font_pixel", 0, 0)
	fontB.Params["char"] = "★"
	fontB.Params["size"] = "16x16"
	pix := make([]bool, 16*16)
	pix[0], pix[5*16+7], pix[15*16+15] = true, true, true
	fontB.Params["data"] = FormatOLEDImageHex(oledPixelDataFromBools(pix, 16, 16))
	showB := p.AddBlock(r, "oled.show", 0, 0)
	showB.Params["text"] = "★"
	showB.Params["mode"] = "文本"
	showB.Params["font"] = "16x16"
	p.AddEdge(r, initB.ID, "out", fontB.ID, "in")
	p.AddEdge(r, fontB.ID, "out", showB.ID, "in")
	imgB := p.AddBlock(r, "oled.image", 0, 0)

	a := newApp()
	a.dismissModeHint()
	a.proj = p
	a.curRoutineID = p.MainRoutine
	a.syncEditors()
	a.selectedBlockID = fontB.ID
	defer func() {
		if rec := recover(); rec != nil {
			t.Fatalf("pixel art UI render panic: %v", rec)
		}
	}()
	tt := ui.NewTester(a.view, 1440, 900)
	tt.Move(620, 420)
	tt.Move(120, 420)

	a.openPixelArtFont(fontB.ID)
	tt = ui.NewTester(a.view, 1440, 900)
	tt.Move(700, 420)
	tt.Move(120, 420)
	a.pixelArtOpen = false

	a.selectedBlockID = imgB.ID
	a.openPixelArtImage(imgB.ID)
	tt = ui.NewTester(a.view, 1440, 900)
	tt.Move(700, 420)
	tt.Move(120, 420)
}

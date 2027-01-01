package app

import (
	"strings"
	"testing"
)

func TestOLEDTextPreviewCustomDisplaySizes(t *testing.T) {
	cases := []struct {
		name      string
		width     string
		height    string
		text      string
		font      string
		line      string
		col       string
		wantW     int
		wantH     int
		checkRows [2]int
		checkCols [2]int
	}{
		{name: "128x80 tall", width: "128", height: "80", text: "A", font: "16x16", line: "5", col: "0", wantW: 128, wantH: 80, checkRows: [2]int{64, 80}, checkCols: [2]int{0, 128}},
		{name: "160x128 large", width: "160", height: "128", text: "A", font: "16x16", line: "5", col: "0", wantW: 160, wantH: 128, checkRows: [2]int{64, 128}, checkCols: [2]int{0, 160}},
		{name: "96x32 small", width: "96", height: "32", text: "123", font: "8x8", line: "3", col: "0", wantW: 96, wantH: 32, checkRows: [2]int{16, 32}, checkCols: [2]int{0, 96}},
		{name: "wide col", width: "160", height: "64", text: "A", font: "16x16", line: "1", col: "140", wantW: 160, wantH: 64, checkRows: [2]int{0, 64}, checkCols: [2]int{140, 160}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			p := NewProject("oled_custom_size", "STM32F103C8T6")
			main := p.Main()
			initB := p.AddBlock(main, "oled.init", 0, 0)
			initB.Params["width"] = tc.width
			initB.Params["height"] = tc.height
			showB := p.AddBlock(main, "oled.show", 0, 0)
			showB.Params["text"] = tc.text
			showB.Params["mode"] = "文本"
			showB.Params["font"] = tc.font
			showB.Params["line"] = tc.line
			showB.Params["col"] = tc.col
			w, h := oledDisplaySizeForBlock(p, showB)
			if w != tc.wantW || h != tc.wantH {
				t.Fatalf("display size = %dx%d, want %dx%d", w, h, tc.wantW, tc.wantH)
			}
			img := RenderOLEDTextPreview(p, showB, 1)
			if img == nil {
				t.Fatal("preview is nil")
			}
			b := img.Bounds()
			if b.Dx() != tc.wantW || b.Dy() != tc.wantH {
				t.Fatalf("preview bounds = %dx%d, want %dx%d", b.Dx(), b.Dy(), tc.wantW, tc.wantH)
			}
			lit := 0
			for y := tc.checkRows[0]; y < tc.checkRows[1]; y++ {
				for x := tc.checkCols[0]; x < tc.checkCols[1]; x++ {
					r, _, _, _ := img.At(x, y).RGBA()
					if r > 0x8000 {
						lit++
					}
				}
			}
			if lit == 0 {
				t.Fatalf("expected lit pixels in region rows %v cols %v", tc.checkRows, tc.checkCols)
			}
		})
	}
}

func TestOLEDPreviewScaleForCustomSizes(t *testing.T) {
	if s := oledPreviewScaleForSize(128, 64); s != 2 {
		t.Fatalf("128x64 scale = %d, want 2", s)
	}
	if s := oledPreviewScaleForSize(128, 80); s != 2 {
		t.Fatalf("128x80 scale = %d, want 2", s)
	}
	if s := oledPreviewScaleForSize(96, 32); s != 3 {
		t.Fatalf("96x32 scale = %d, want 3", s)
	}
	if s := oledPreviewScaleForSize(256, 128); s != 1 {
		t.Fatalf("256x128 scale = %d, want 1", s)
	}
	if s := oledPreviewScaleForSize(64, 32); s != 4 {
		t.Fatalf("64x32 scale = %d, want 4", s)
	}
}

func TestOLEDGeneratedDriverUsesCustomResolution(t *testing.T) {
	p := NewProject("oled_custom_driver", "STM32F103C8T6")
	main := p.Main()
	initB := p.AddBlock(main, "oled.init", 0, 0)
	initB.Params["width"] = "160"
	initB.Params["height"] = "128"
	showB := p.AddBlock(main, "oled.show", 0, 0)
	showB.Params["text"] = "A"
	showB.Params["mode"] = "文本"
	p.AddEdge(main, initB.ID, "out", showB.ID, "in")
	gen := GenerateProject(p)
	byPath := map[string]string{}
	for _, f := range gen.Files {
		byPath[f.Path] = f.Content
	}
	driver := byPath["Core/Src/oled.c"]
	for _, want := range []string{
		"#define OLED_FB_WIDTH 160",
		"#define OLED_FB_HEIGHT 128",
		"#define OLED_FB_PAGES ((OLED_FB_HEIGHT + 7) / 8)",
		"unsigned char fb[OLED_FB_PAGES * OLED_FB_WIDTH];",
		"width > OLED_FB_WIDTH ? OLED_FB_WIDTH : width",
		"height > OLED_FB_HEIGHT ? OLED_FB_HEIGHT : height",
		"oled_write_data(&g_oled_fb[page * OLED_FB_WIDTH], width);",
	} {
		if !strings.Contains(driver, want) {
			t.Fatalf("generated oled.c missing %q:\n%s", want, driver)
		}
	}
	if strings.Contains(driver, "unsigned char fb[128 * 8]") || strings.Contains(driver, "__OLED_FB_WIDTH__") || strings.Contains(driver, "__OLED_FB_HEIGHT__") {
		t.Fatalf("generated oled.c still contains fixed 128x64 or unresolved placeholder")
	}
	if w, h := oledFramebufferSizeForProject(p); w != 160 || h != 128 {
		t.Fatalf("framebuffer size = %dx%d, want 160x128", w, h)
	}
}

package app

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

func makeTestOLEDImage(w, h int) []byte {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			if x < w/2 {
				img.SetRGBA(x, y, color.RGBA{255, 255, 255, 255})
			} else {
				img.SetRGBA(x, y, color.RGBA{0, 0, 0, 255})
			}
		}
	}
	var buf bytes.Buffer
	_ = png.Encode(&buf, img)
	return buf.Bytes()
}

func TestOLEDImageDecodeProcessInvertAndDither(t *testing.T) {
	raw := makeTestOLEDImage(16, 8)
	src, pngBytes, ow, oh, err := DecodeOLEDImageSource(raw)
	if err != nil {
		t.Fatalf("decode source: %v", err)
	}
	if ow != 16 || oh != 8 || len(pngBytes) == 0 {
		t.Fatalf("unexpected source info: %dx%d png=%d", ow, oh, len(pngBytes))
	}
	opts := defaultOLEDImageOptions()
	opts.Width, opts.Height = 16, 8
	opts.Fit = "拉伸"
	data, w, h, err := ProcessOLEDImage(src, opts)
	if err != nil {
		t.Fatalf("process image: %v", err)
	}
	if w != 16 || h != 8 || len(data) != 16 {
		t.Fatalf("unexpected processed size %dx%d bytes=%d", w, h, len(data))
	}
	for row := 0; row < 8; row++ {
		if data[row*2] != 0xFF || data[row*2+1] != 0x00 {
			t.Fatalf("row %d = %02X %02X, want FF 00", row, data[row*2], data[row*2+1])
		}
	}
	// invert must flip every bit
	invOpts := opts
	invOpts.Invert = true
	inv, _, _, err := ProcessOLEDImage(src, invOpts)
	if err != nil {
		t.Fatalf("process inverted: %v", err)
	}
	for i := range data {
		if inv[i] != ^data[i] {
			t.Fatalf("invert byte %d = %02X, want %02X", i, inv[i], ^data[i])
		}
	}
	// dithering modes produce valid bitmap lengths
	for _, d := range []string{"有序抖动", "Floyd-Steinberg"} {
		o := opts
		o.Dither = d
		dst, _, _, err := ProcessOLEDImage(src, o)
		if err != nil {
			t.Fatalf("dither %s: %v", d, err)
		}
		if len(dst) != 16 {
			t.Fatalf("dither %s length = %d, want 16", d, len(dst))
		}
	}
	// fit/crop/stretch must all respect the requested dimensions
	for _, fit := range []string{"适应", "拉伸", "裁剪"} {
		o := opts
		o.Width, o.Height = 20, 12
		o.Fit = fit
		dst, w2, h2, err := ProcessOLEDImage(src, o)
		if err != nil {
			t.Fatalf("fit %s: %v", fit, err)
		}
		if w2 != 20 || h2 != 12 || len(dst) != ((20+7)/8)*12 {
			t.Fatalf("fit %s size = %dx%d bytes=%d", fit, w2, h2, len(dst))
		}
	}
}

func TestOLEDImageHexRoundTripAndRefreshFromSource(t *testing.T) {
	raw := makeTestOLEDImage(16, 8)
	src, pngBytes, ow, oh, err := DecodeOLEDImageSource(raw)
	if err != nil {
		t.Fatalf("decode source: %v", err)
	}
	opts := defaultOLEDImageOptions()
	opts.Width, opts.Height = 16, 8
	opts.Fit = "拉伸"
	data, _, _, err := ProcessOLEDImage(src, opts)
	if err != nil {
		t.Fatalf("process: %v", err)
	}
	hexStr := FormatOLEDImageHex(data)
	parsed, err := ParseOLEDImageHex(hexStr)
	if err != nil || len(parsed) != len(data) {
		t.Fatalf("hex roundtrip failed: %v len=%d", err, len(parsed))
	}
	for i := range data {
		if parsed[i] != data[i] {
			t.Fatalf("hex byte %d mismatch", i)
		}
	}
	p := NewProject("oled_img", "STM32F103C8T6")
	b := p.AddBlock(p.Main(), "oled.image", 0, 0)
	b.Params["symbol"] = "oled_img_test"
	ApplyOLEDImageToBlock(b, opts, pngBytes, ow, oh, data)
	before := append([]byte(nil), data...)
	if !RefreshOLEDImageBlock(b) {
		t.Fatal("refresh from source failed")
	}
	after, err := ParseOLEDImageHex(b.Params["data"])
	if err != nil {
		t.Fatalf("parse refreshed: %v", err)
	}
	if !bytes.Equal(before, after) {
		t.Fatal("refresh changed output without option changes")
	}
	b.Params["invert"] = "是"
	if !RefreshOLEDImageBlock(b) {
		t.Fatal("refresh inverted failed")
	}
	inv, _ := ParseOLEDImageHex(b.Params["data"])
	for i := range before {
		if inv[i] != ^before[i] {
			t.Fatalf("inverted byte %d = %02X, want %02X", i, inv[i], ^before[i])
		}
	}
}

func TestOLEDImageCodegenEmitsArrayAndDriverCall(t *testing.T) {
	raw := makeTestOLEDImage(16, 8)
	src, pngBytes, ow, oh, err := DecodeOLEDImageSource(raw)
	if err != nil {
		t.Fatalf("decode source: %v", err)
	}
	opts := defaultOLEDImageOptions()
	opts.Width, opts.Height = 16, 8
	opts.Fit = "拉伸"
	data, _, _, err := ProcessOLEDImage(src, opts)
	if err != nil {
		t.Fatalf("process: %v", err)
	}
	p := NewProject("oled_image_demo", "STM32F103C8T6")
	r := p.Main()
	initB := p.AddBlock(r, "oled.init", 0, 0)
	imgB := p.AddBlock(r, "oled.image", 0, 0)
	imgB.Params["symbol"] = "oled_img_logo"
	ApplyOLEDImageToBlock(imgB, opts, pngBytes, ow, oh, data)
	p.AddEdge(r, initB.ID, "out", imgB.ID, "in")
	gen := GenerateProject(p)
	byPath := map[string]string{}
	for _, f := range gen.Files {
		byPath[f.Path] = f.Content
	}
	for _, need := range []string{"Core/Inc/oled_image.h", "Core/Src/oled_image.c", "Core/Inc/oled.h", "Core/Src/oled.c"} {
		if strings.TrimSpace(byPath[need]) == "" {
			t.Fatalf("missing generated file %s", need)
		}
	}
	srcC := byPath["Core/Src/oled_image.c"]
	if !strings.Contains(srcC, "const unsigned char oled_img_logo[16]") || !strings.Contains(srcC, "0xFF") {
		t.Fatalf("oled_image.c missing array:\n%s", srcC)
	}
	hdr := byPath["Core/Inc/oled_image.h"]
	if !strings.Contains(hdr, "extern const unsigned char oled_img_logo[16];") {
		t.Fatalf("oled_image.h missing extern array:\n%s", hdr)
	}
	if !strings.Contains(byPath["Core/Inc/blocks.h"], `#include "oled_image.h"`) {
		t.Fatalf("blocks.h does not include oled_image.h")
	}
	mainC := byPath["Core/Src/main.c"] + "\n" + byPath["Core/Src/blocks.c"]
	if !strings.Contains(mainC, "oled_show_image(0, 0, 16, 8, oled_img_logo);") {
		t.Fatalf("generated main missing oled_show_image call:\n%s", mainC)
	}
	if !strings.Contains(byPath["Core/Src/oled.c"], "void oled_show_image(int x, int y, int w, int h, const unsigned char *") {
		t.Fatalf("oled.c missing oled_show_image implementation")
	}
	if !strings.Contains(byPath["Core/Inc/oled.h"], "void oled_show_image(") {
		t.Fatalf("oled.h missing oled_show_image declaration")
	}
}

func TestOLEDImageMissingSourceWarnsAndSkips(t *testing.T) {
	p := NewProject("oled_image_empty", "STM32F103C8T6")
	r := p.Main()
	initB := p.AddBlock(r, "oled.init", 0, 0)
	imgB := p.AddBlock(r, "oled.image", 0, 0)
	p.AddEdge(r, initB.ID, "out", imgB.ID, "in")
	gen := GenerateProject(p)
	for _, f := range gen.Files {
		if f.Path == "Core/Src/oled_image.c" {
			t.Fatalf("empty image block should not generate oled_image.c")
		}
	}
	foundWarn := false
	for _, w := range gen.Warnings {
		if strings.Contains(w, "OLED 图片块") {
			foundWarn = true
		}
	}
	if !foundWarn {
		t.Fatalf("missing warning for empty image block: %v", gen.Warnings)
	}
}

func TestOLEDTextPreviewRendersScreen(t *testing.T) {
	p := NewProject("oled_preview", "STM32F103C8T6")
	r := p.Main()
	initB := p.AddBlock(r, "oled.init", 0, 0)
	initB.Params["width"] = "128"
	initB.Params["height"] = "64"
	showB := p.AddBlock(r, "oled.show", 0, 0)
	showB.Params["text"] = "123"
	showB.Params["mode"] = "文本"
	showB.Params["font"] = "16x16"
	showB.Params["line"] = "2"
	img := RenderOLEDTextPreview(p, showB, 2)
	if img == nil {
		t.Fatal("text preview is nil")
	}
	if b := img.Bounds(); b.Dx() != 256 || b.Dy() != 128 {
		t.Fatalf("text preview bounds = %dx%d, want 256x128", b.Dx(), b.Dy())
	}
	// Ensure some pixels were lit by the rendered text.
	lit := 0
	for y := 0; y < img.Bounds().Dy(); y++ {
		for x := 0; x < img.Bounds().Dx(); x++ {
			r, _, _, _ := img.At(x, y).RGBA()
			if r > 0x8000 {
				lit++
			}
		}
	}
	if lit == 0 {
		t.Fatal("text preview has no lit pixels")
	}
}

func TestOLEDImageInspectorAndDialogRender(t *testing.T) {
	raw := makeTestOLEDImage(16, 8)
	src, pngBytes, ow, oh, err := DecodeOLEDImageSource(raw)
	if err != nil {
		t.Fatalf("decode source: %v", err)
	}
	opts := defaultOLEDImageOptions()
	opts.Width, opts.Height = 16, 8
	opts.Fit = "拉伸"
	data, _, _, err := ProcessOLEDImage(src, opts)
	if err != nil {
		t.Fatalf("process: %v", err)
	}
	p := NewProject("oled_img_ui", "STM32F103C8T6")
	initB := p.AddBlock(p.Main(), "oled.init", 0, 0)
	imgB := p.AddBlock(p.Main(), "oled.image", 0, 0)
	imgB.Params["symbol"] = "oled_img_logo"
	ApplyOLEDImageToBlock(imgB, opts, pngBytes, ow, oh, data)
	p.AddEdge(p.Main(), initB.ID, "out", imgB.ID, "in")
	a := newApp()
	a.dismissModeHint()
	a.proj = p
	a.curRoutineID = p.MainRoutine
	a.syncEditors()
	a.selectedBlockID = imgB.ID
	a.oledImgOpen = true
	a.oledImgDraft = oledImageDraft{
		BlockID: imgB.ID, Src: src, SrcPNG: pngBytes, OrigW: ow, OrigH: oh,
		Width: 16, Height: 8, X: 0, Y: 0, Threshold: 128,
		Dither: "阈值", Fit: "拉伸", Bg: "黑底", Invert: false, Symbol: "oled_img_logo",
	}
	defer func() {
		if r := recover(); r != nil {
			t.Fatalf("OLED image UI render panic: %v", r)
		}
	}()
	tt := ui.NewTester(a.view, 1440, 900)
	tt.Move(600, 400)
	tt.Move(120, 400)
}

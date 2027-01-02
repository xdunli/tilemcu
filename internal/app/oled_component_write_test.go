package app

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

func findOLEDWriteTextDef(t *testing.T) *BlockDef {
	t.Helper()
	var fallback *BlockDef
	for _, d := range ModelBlocksForFamily("oled") {
		if d.OpType != "component.write" || !strings.HasSuffix(d.Type, ".write_text") {
			continue
		}
		if strings.Contains(strings.ToLower(d.Name), "ssd1306") && strings.Contains(strings.ToUpper(d.Name), "I2C") {
			return d
		}
		if fallback == nil {
			fallback = d
		}
	}
	if fallback == nil {
		t.Fatal("missing OLED model write_text block")
	}
	return fallback
}

func TestOLEDComponentWritePreviewMatchesOLEDShow(t *testing.T) {
	p := NewProject("oled_write_preview", "STM32F103C8T6")
	r := p.Main()
	initB := p.AddBlock(r, "oled.init", 0, 0)
	initB.Params["width"] = "128"
	initB.Params["height"] = "64"
	def := findOLEDWriteTextDef(t)
	b := p.AddBlock(r, def.Type, 0, 0)
	if b.Type != "oled.show" {
		t.Fatalf("model OLED text shortcut materialized as %q, want unified oled.show", b.Type)
	}
	if b.Params["model"] != def.ModelName {
		t.Fatalf("model OLED text shortcut preset model = %q, want %q", b.Params["model"], def.ModelName)
	}
	p.AddEdge(r, initB.ID, "out", b.ID, "in")
	b.Params["text"] = "123"
	b.Params["line"] = "2"
	b.Params["font"] = "16x16"
	b.Params["mode"] = "文本"

	if got, dyn := oledTextPreviewContent(b); got != "123" || dyn {
		t.Fatalf("component.write preview text = %q dyn=%v, want 123/false", got, dyn)
	}
	img := RenderOLEDTextPreview(p, b, 2)
	if img == nil {
		t.Fatal("component.write OLED preview is nil")
	}
	if bb := img.Bounds(); bb.Dx() != 256 || bb.Dy() != 128 {
		t.Fatalf("preview bounds = %dx%d, want 256x128", bb.Dx(), bb.Dy())
	}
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
		t.Fatal("component.write OLED preview has no lit pixels")
	}

	a := newApp()
	a.dismissModeHint()
	a.proj = p
	a.curRoutineID = p.MainRoutine
	a.syncEditors()
	a.selectedBlockID = b.ID
	defer func() {
		if err := recover(); err != nil {
			t.Fatalf("component.write OLED inspector render panic: %v", err)
		}
	}()
	tt := ui.NewTester(a.view, 1440, 900)
	tt.Move(600, 400)
	tt.Move(120, 400)
	if !tt.HasText("显示预览") || !tt.HasText("模拟屏幕") {
		t.Fatalf("component.write OLED inspector missing preview UI")
	}
	if !strings.Contains(BlockLabel(b, p), "123") {
		t.Fatalf("component.write OLED block label = %q, want value", BlockLabel(b, p))
	}
}

func TestOLEDComponentWriteCodegenAndGlyphsUseBlockFontAndLine(t *testing.T) {
	p := NewProject("oled_write_codegen", "STM32F103C8T6")
	r := p.Main()
	initB := p.AddBlock(r, "oled.init", 0, 0)
	def := findOLEDWriteTextDef(t)
	b := p.AddBlock(r, def.Type, 0, 0)
	if b.Type != "oled.show" {
		t.Fatalf("model OLED text shortcut materialized as %q, want unified oled.show", b.Type)
	}
	p.AddEdge(r, initB.ID, "out", b.ID, "in")
	b.Params["text"] = "123"
	b.Params["line"] = "2"
	b.Params["font"] = "8x8"
	b.Params["mode"] = "自动"
	b.Params["align"] = "居中"

	gp := GenerateProject(p)
	all := ""
	for _, f := range gp.Files {
		if f.Path == "Core/Src/main.c" || f.Path == "Core/Src/blocks.c" {
			all += f.Content + "\n"
		}
	}
	if !strings.Contains(all, `oled_show_text_center(2, "123", 8);`) {
		t.Fatalf("component.write OLED codegen missing centered 8x8 call:\n%s", all)
	}
	byFont, sizes := oledGlyphRuneSet(p)
	if !sizes[8] {
		t.Fatal("component.write 8x8 text did not request 8x8 glyphs")
	}
	if !byFont["8"]['1'] || !byFont["8"]['2'] || !byFont["8"]['3'] {
		t.Fatalf("component.write 8x8 glyphs = %v, want 123", byFont["8"])
	}

	// Older projects that parked line/font in channel still keep working and
	// migrate to a unified oled.show block on load.
	old := &Block{
		ID:   p.NextBlockID(),
		Type: def.Type,
		Params: map[string]string{
			"component": "oled",
			"model":     def.ModelName,
			"channel":   "line:3 8x8",
			"value":     "456",
		},
	}
	r.Blocks = append(r.Blocks, old)
	NormalizeBlockParams(old, ChipByName(p.Chip), p, r)
	if old.Type != "oled.show" {
		t.Fatalf("legacy model text block normalized to %q, want oled.show", old.Type)
	}
	if old.Params["text"] != "456" || old.Params["line"] != "3" || old.Params["font"] != "8x8" {
		t.Fatalf("legacy migration params = %+v", old.Params)
	}
	if old.Params["model"] != def.ModelName {
		t.Fatalf("legacy migration model = %q, want %q", old.Params["model"], def.ModelName)
	}
	gp2 := GenerateProject(p)
	all2 := ""
	for _, f := range gp2.Files {
		if f.Path == "Core/Src/main.c" || f.Path == "Core/Src/blocks.c" {
			all2 += f.Content + "\n"
		}
	}
	if !strings.Contains(all2, `oled_show_text(3, "456", 8);`) {
		t.Fatalf("legacy channel line/font codegen regressed:\n%s", all2)
	}
}

func TestOLEDShowModelSelectorAndPaletteShortcut(t *testing.T) {
	showDef := BlockDefByType("oled.show")
	if showDef == nil {
		t.Fatal("missing oled.show definition")
	}
	var modelParam *ParamDef
	for i := range showDef.Params {
		if showDef.Params[i].Key == "model" {
			modelParam = &showDef.Params[i]
			break
		}
	}
	if modelParam == nil {
		t.Fatal("oled.show missing model selector param")
	}
	if modelParam.Default != "通用" {
		t.Fatalf("oled.show model default = %q, want 通用", modelParam.Default)
	}
	hasGeneric, hasSSD := false, false
	for _, opt := range modelParam.Options {
		if opt == "通用" {
			hasGeneric = true
		}
		if opt == "SSD1306I2C" {
			hasSSD = true
		}
	}
	if !hasGeneric || !hasSSD {
		t.Fatalf("oled.show model options missing 通用/SSD1306I2C: %v", modelParam.Options)
	}

	p := NewProject("oled_show_model", "STM32F103C8T6")
	r := p.Main()
	plain := p.AddBlock(r, "oled.show", 0, 0)
	if plain.Type != "oled.show" || plain.Params["model"] != "通用" {
		t.Fatalf("plain oled.show = type %q model %q", plain.Type, plain.Params["model"])
	}
	shortcutDef := findOLEDWriteTextDef(t)
	shortcut := p.AddBlock(r, shortcutDef.Type, 0, 0)
	if shortcut.Type != "oled.show" || shortcut.Params["model"] != shortcutDef.ModelName {
		t.Fatalf("palette shortcut = type %q model %q, want oled.show/%q", shortcut.Type, shortcut.Params["model"], shortcutDef.ModelName)
	}
	shortcut.Params["text"] = "Hi"
	if label := BlockLabel(shortcut, p); !strings.Contains(label, shortcutDef.ModelName) || !strings.Contains(label, "Hi") {
		t.Fatalf("shortcut label = %q, want model and text", label)
	}
	if summary := BlockSummary(shortcut, p); !strings.Contains(summary, shortcutDef.ModelName) {
		t.Fatalf("shortcut summary = %q, want model", summary)
	}
	initB := p.AddBlock(r, "oled.init", 0, 0)
	p.AddEdge(r, initB.ID, "out", shortcut.ID, "in")
	gp := GenerateProject(p)
	all := ""
	for _, f := range gp.Files {
		if f.Path == "Core/Src/main.c" || f.Path == "Core/Src/blocks.c" {
			all += f.Content + "\n"
		}
	}
	if !strings.Contains(all, `oled_show_text(1, "Hi", 16);`) {
		t.Fatalf("model-preset oled.show did not use native OLED codegen:\n%s", all)
	}
}

func TestOLEDShortcutCLIMaterializesAsOLEDShow(t *testing.T) {
	p := NewProject("oled_shortcut_cli", "STM32F103C8T6")
	r := p.Main()
	def := findOLEDWriteTextDef(t)
	b, err := cliCreateBlockInProject(p, r, def, "", "", nil, nil, map[string]string{
		"value":   "456",
		"channel": "line:2 8x8",
	})
	if err != nil {
		t.Fatalf("cliCreateBlockInProject(shortcut): %v", err)
	}
	if b.Type != "oled.show" || b.Params["model"] != def.ModelName {
		t.Fatalf("CLI shortcut = %s/%q, want oled.show/%q", b.Type, b.Params["model"], def.ModelName)
	}
	if b.Params["text"] != "456" || b.Params["line"] != "2" || b.Params["font"] != "8x8" {
		t.Fatalf("CLI shortcut params = %+v", b.Params)
	}
	if _, ok := b.Params["channel"]; ok {
		t.Fatalf("CLI shortcut left legacy channel param: %+v", b.Params)
	}
}

package main

import (
	"strings"
	"testing"
)

func TestTemplatesHaveCompleteFlowAndOLEDFonts(t *testing.T) {
	for _, tpl := range ListProjectTemplates() {
		p := buildPresetTemplateProject(tpl.ID)
		if p == nil || p.Main() == nil {
			t.Fatalf("template %s build returned empty project", tpl.ID)
		}
		main := p.Main()
		hasIn := map[string]bool{}
		for _, e := range main.Edges {
			if e.ToPort == "in" {
				hasIn[e.To] = true
			}
		}
		for i, b := range main.Blocks {
			def := BlockDefByType(b.Type)
			if def == nil || !hasPort(def, false, "in") {
				continue
			}
			if b.Type == "flow.loop" || b.Type == "code.global" || b.Type == "code.function" {
				continue
			}
			if i == 0 {
				continue
			}
			if !hasIn[b.ID] {
				t.Errorf("template %s: block %s (%s) input is not connected", tpl.ID, b.ID, b.Type)
			}
		}
		hasShow, hasFont := false, false
		for _, b := range main.Blocks {
			if oledEffectiveShowBlock(b) != nil {
				hasShow = true
			}
			if isOLEDFontConfigType(b.Type) {
				hasFont = true
			}
			if b.Type == "flow.loop" {
				foundBody := false
				for _, e := range main.Edges {
					if e.From == b.ID && e.FromPort == "body" {
						foundBody = true
						break
					}
				}
				if !foundBody {
					t.Errorf("template %s: loop %s has no body edge", tpl.ID, b.ID)
				}
			}
		}
		if !hasShow {
			continue
		}
		if !hasFont {
			t.Errorf("template %s: OLED display template has no font block (oled.font_ascii / oled.font_chars / oled.font_pixel)", tpl.ID)
			continue
		}
		// Font blocks must be on the main chain before the first display block.
		if anchor := oledInitAnchorBlock(main); anchor != nil {
			cur := anchor.ID
			seen := map[string]bool{}
			fontStep, showStep := -1, -1
			for step := 0; cur != "" && !seen[cur]; step++ {
				seen[cur] = true
				b := main.BlockByID(cur)
				if b == nil {
					break
				}
				if isOLEDFontConfigType(b.Type) && fontStep < 0 {
					fontStep = step
				}
				if oledEffectiveShowBlock(b) != nil && showStep < 0 {
					showStep = step
				}
				next := ""
				for _, e := range main.Edges {
					if e.From != cur {
						continue
					}
					if e.FromPort == "out" || (b.Type == "flow.loop" && e.FromPort == "body") {
						next = e.To
						break
					}
				}
				cur = next
			}
			if fontStep < 0 || (showStep >= 0 && fontStep > showStep) {
				t.Errorf("template %s: OLED font block is not before display block (fontStep=%d showStep=%d)", tpl.ID, fontStep, showStep)
			}
		}
	}
}

func TestParseAILayoutMovesOLEDFontBeforeDisplay(t *testing.T) {
	raw := `{"name":"ai_oled_font_order","chip":"STM32F103C8T6","blocks":[{"type":"oled.init","label":"OLED 初始化","params":{"interface":"I2C","bus":"I2C1","address":"0x3C","driver":"SSD1306","width":"128","height":"64"}},{"type":"oled.show","label":"OLED 显示 123","params":{"text":"123","mode":"文本","font":"16x16","line":"1","col":"0"}},{"type":"oled.font_chars","label":"按字符导入内置字库","params":{"chars":"0123456789"}}],"edges":[[0,1,"out","in"],[1,2,"out","in"]]}`
	res, err := parseAILayout(raw, ChipByName("STM32F103C8T6"), nil)
	if err != nil {
		t.Fatalf("parseAILayout failed: %v", err)
	}
	if res == nil || res.Project == nil || res.Project.Main() == nil {
		t.Fatal("parseAILayout returned empty project")
	}
	main := res.Project.Main()
	var initB, fontB, showB *Block
	for _, b := range main.Blocks {
		switch {
		case b.Type == "oled.init":
			initB = b
		case isOLEDFontConfigType(b.Type):
			fontB = b
		case b.Type == "oled.show":
			showB = b
		}
	}
	if initB == nil || fontB == nil || showB == nil {
		t.Fatalf("parsed project missing OLED blocks: init=%v font=%v show=%v", initB != nil, fontB != nil, showB != nil)
	}
	if nextEdgeTarget(main, initB.ID) != fontB.ID || nextEdgeTarget(main, fontB.ID) != showB.ID {
		t.Fatalf("AI plan should normalize to init -> font -> show, edges=%+v", main.Edges)
	}
}

func TestNormalizeOLEDFontBlockOrderMovesFontBeforeDisplay(t *testing.T) {
	p := NewProject("ai_oled_order", "STM32F103C8T6")
	r := p.Main()
	initB := p.AddBlock(r, "oled.init", 0, 0)
	showB := p.AddBlock(r, "oled.show", 0, 0)
	fontB := p.AddBlock(r, "oled.font_ascii", 0, 0)
	delayB := p.AddBlock(r, "flow.delay", 0, 0)
	p.AddEdge(r, initB.ID, "out", showB.ID, "in")
	p.AddEdge(r, showB.ID, "out", fontB.ID, "in")
	p.AddEdge(r, fontB.ID, "out", delayB.ID, "in")

	if !normalizeOLEDFontBlockOrder(p, r) {
		t.Fatal("expected font block after display to be normalized")
	}
	if got := nextEdgeTarget(r, initB.ID); got != fontB.ID {
		t.Fatalf("after normalization init should connect to font block, got %q", got)
	}
	if got := nextEdgeTarget(r, fontB.ID); got != showB.ID {
		t.Fatalf("after normalization font block should connect to display, got %q", got)
	}
	if got := nextEdgeTarget(r, showB.ID); got != delayB.ID {
		t.Fatalf("after normalization display should connect to delay, got %q", got)
	}
	if normalizeOLEDFontBlockOrder(p, r) {
		t.Fatal("normalization must be idempotent")
	}
}

func nextEdgeTarget(r *Routine, from string) string {
	for _, e := range r.Edges {
		if e.From == from && e.FromPort == "out" {
			return e.To
		}
	}
	return ""
}

func TestAIOLEDFlowAddsFontBeforeDisplay(t *testing.T) {
	flow := &AIChatFlow{Chip: "STM32F103C8T6", Peripheral: "OLED", Interface: "I2C", Font: "16x16", Line: "1", Content: "123"}
	p := aiBuildProjectFromFlow(nil, flow, true)
	if p == nil || p.Main() == nil {
		t.Fatal("aiBuildProjectFromFlow returned nil project")
	}
	main := p.Main()
	var initB, fontB, showB *Block
	for _, b := range main.Blocks {
		switch b.Type {
		case "oled.init":
			initB = b
		case "oled.font_ascii", "oled.font_chars", "oled.font_pixel":
			fontB = b
		case "oled.show":
			showB = b
		}
	}
	if initB == nil || fontB == nil || showB == nil {
		t.Fatalf("AI OLED flow missing blocks: init=%v font=%v show=%v", initB != nil, fontB != nil, showB != nil)
	}
	if nextEdgeTarget(main, initB.ID) != fontB.ID || nextEdgeTarget(main, fontB.ID) != showB.ID {
		t.Fatalf("AI OLED flow must connect init -> font -> show, edges=%+v", main.Edges)
	}
}

func TestOLEDModelControlShortcutsMaterializeAsNativeBlocks(t *testing.T) {
	p := NewProject("oled_control_alias", "STM32F103C8T6")
	r := p.Main()
	cases := []struct {
		suffix string
		native string
	}{
		{".write_clear", "oled.clear"},
		{".write_invert", "oled.invert"},
		{".write_power", "oled.power"},
		{".write_brightness", "oled.contrast"},
	}
	for _, tc := range cases {
		def := findOLEDModelOp(t, tc.suffix)
		b := p.AddBlock(r, def.Type, 0, 0)
		if b == nil {
			t.Fatalf("AddBlock(%s) returned nil", def.Type)
		}
		if b.Type != tc.native {
			t.Errorf("shortcut %s materialized as %s, want %s", def.Type, b.Type, tc.native)
		}
	}
	if BlockDefByType("oled.contrast") == nil {
		t.Fatal("oled.contrast native block definition missing")
	}
	// Old saved projects using the model shortcut type must migrate as well.
	legacy := &Block{ID: p.NextBlockID(), Type: findOLEDModelOp(t, ".write_power").Type, Params: map[string]string{"value": "0", "instance": "oled_a"}}
	r.Blocks = append(r.Blocks, legacy)
	p.NormalizeForChip()
	if legacy.Type != "oled.power" || legacy.Params["mode"] != "关闭显示" || legacy.Params["instance"] != "oled_a" {
		t.Fatalf("legacy OLED power shortcut did not migrate: type=%s params=%+v", legacy.Type, legacy.Params)
	}
	all := generatedOLEDCode(p)
	for _, want := range []string{"oled_power(0);", "oled_clear();", "oled_flush();"} {
		if !strings.Contains(all, want) {
			t.Fatalf("migrated OLED controls missing %q", want)
		}
	}
}

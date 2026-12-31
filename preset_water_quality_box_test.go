package main

import (
	"strings"
	"testing"
)

func TestWaterQualityBoxTemplatePagesSixValuesAt16x16(t *testing.T) {
	p := buildPresetTemplateProject("water-quality-box")
	if p == nil || p.Main() == nil {
		t.Fatal("water-quality-box template missing or failed to build")
	}
	main := p.Main()

	// Values refresh every 500ms; 6 refresh periods make roughly 3 seconds.
	hasDelay500 := false
	for _, b := range main.Blocks {
		if b.Type == "flow.delay" && strings.TrimSpace(b.Params["ms"]) == "500" {
			hasDelay500 = true
		}
	}
	if !hasDelay500 {
		t.Fatal("water-quality-box should keep the 500ms sample/refresh period")
	}
	vars := map[string]bool{}
	for _, v := range p.Variables {
		vars[v.Name] = true
	}
	if !vars["page_tick"] || !vars["display_page"] {
		t.Fatalf("missing page state variables: %+v", p.Variables)
	}
	hasTickAdd, hasTickCheck, hasTickReset, hasPageToggle := false, false, false, false
	for _, b := range main.Blocks {
		switch b.Type {
		case "flow.add":
			if b.Params["variable"] == "page_tick" && strings.TrimSpace(b.Params["value"]) == "1" {
				hasTickAdd = true
			}
		case "flow.if":
			if strings.TrimSpace(b.Params["condition"]) == "page_tick >= 6" {
				hasTickCheck = true
			}
		case "flow.set":
			if b.Params["variable"] == "page_tick" && strings.TrimSpace(b.Params["value"]) == "0" {
				hasTickReset = true
			}
			if b.Params["variable"] == "display_page" && strings.Contains(strings.ReplaceAll(b.Params["value"], " ", ""), "1-display_page") {
				hasPageToggle = true
			}
		}
	}
	if !hasTickAdd || !hasTickCheck || !hasTickReset || !hasPageToggle {
		t.Fatalf("page timer logic incomplete: add=%v check=%v reset=%v toggle=%v", hasTickAdd, hasTickCheck, hasTickReset, hasPageToggle)
	}

	display := p.RoutineByID("display_data")
	if display == nil {
		t.Fatal("display_data routine missing")
	}
	var showBlocks []*Block
	for _, b := range display.Blocks {
		if eff := oledEffectiveShowBlock(b); eff != nil {
			showBlocks = append(showBlocks, eff)
		}
	}
	if len(showBlocks) != 6 {
		t.Fatalf("expected 6 value lines across two pages, got %d", len(showBlocks))
	}
	pageRows := map[string]map[string]bool{}
	for _, b := range showBlocks {
		if strings.TrimSpace(b.Params["font"]) != "16x16" {
			t.Fatalf("display block %s uses font %q, want 16x16", b.Label, b.Params["font"])
		}
		line := strings.TrimSpace(b.Params["line"])
		if line != "1" && line != "2" && line != "3" {
			t.Fatalf("display block %s uses line %q; each page must fit 3 rows at 16x16", b.Label, line)
		}
		if strings.TrimSpace(b.Params["align"]) != "居中" {
			t.Fatalf("display block %s should be centered", b.Label)
		}
		page := "1"
		if strings.HasPrefix(b.Label, "第2页") {
			page = "2"
		}
		if pageRows[page] == nil {
			pageRows[page] = map[string]bool{}
		}
		pageRows[page][line] = true
	}
	for _, page := range []string{"1", "2"} {
		if len(pageRows[page]) != 3 {
			t.Fatalf("page %s should contain exactly rows 1-3, got %+v", page, pageRows[page])
		}
	}
	// The display routine must branch on display_page so only 3 rows are drawn per refresh.
	branch := false
	for _, b := range display.Blocks {
		if b.Type == "flow.if" && strings.Contains(strings.ReplaceAll(b.Params["condition"], " ", ""), "display_page==0") {
			branch = true
		}
	}
	if !branch {
		t.Fatal("display_data must branch on display_page")
	}

	gp := GenerateProject(p)
	mainC := generatedFileContent(gp, "Core/Src/main.c")
	if !strings.Contains(mainC, "page_tick") || !strings.Contains(mainC, "display_page") {
		t.Fatal("generated C missing page timer state")
	}
	for _, w := range gp.Warnings {
		if strings.Contains(w, "8x8 字库显示中文") {
			t.Fatalf("16x16 template should not trigger 8x8 Chinese readability warning: %s", w)
		}
	}
}

func TestOLED8x8ChineseReadabilityWarning(t *testing.T) {
	p := NewProject("oled-font-hint", "STM32F103C8T6")
	r := p.Main()
	initB := p.AddBlock(r, "oled.init", 0, 0)
	showB := p.AddBlock(r, "oled.show", 200, 0)
	showB.Params["font"] = "8x8"
	showB.Params["text"] = "水温 25.3C"
	p.AddEdge(r, initB.ID, "out", showB.ID, "in")

	msg := oled8x8ChineseWarning(showB)
	if msg == "" || !strings.Contains(msg, "8x8") || !strings.Contains(msg, "看不清") || !strings.Contains(msg, "16x16") {
		t.Fatalf("unexpected 8x8 Chinese hint: %q", msg)
	}
	issues := ValidateProject(p)
	found := false
	for _, is := range issues {
		if is.Tag == "OLED 字库" && is.Severity == "warn" && strings.Contains(is.Message, "看不清") {
			found = true
		}
	}
	if !found {
		t.Fatalf("ValidateProject should expose the 8x8 Chinese readability warning, got %+v", issues)
	}
	gp := GenerateProject(p)
	found = false
	for _, w := range gp.Warnings {
		if strings.Contains(w, "8x8") && strings.Contains(w, "看不清") {
			found = true
		}
	}
	if !found {
		t.Fatalf("GenerateProject should expose the 8x8 Chinese readability warning, got %+v", gp.Warnings)
	}

	// Pure ASCII text at 8x8 is readable; Chinese at 16x16 is readable.
	showB.Params["text"] = "Temp:25.3C"
	if got := oled8x8ChineseWarning(showB); got != "" {
		t.Fatalf("ASCII text at 8x8 should not warn: %q", got)
	}
	showB.Params["text"] = "水温"
	showB.Params["font"] = "16x16"
	if got := oled8x8ChineseWarning(showB); got != "" {
		t.Fatalf("Chinese text at 16x16 should not warn: %q", got)
	}
	// Chinese supplied through formatted args must warn as well.
	showB.Params["font"] = "8x8"
	showB.Params["text"] = "Mode:%s"
	showB.Params["args"] = `(mode == 1 ? "制热" : "制冷")`
	if got := oled8x8ChineseWarning(showB); got == "" {
		t.Fatal("Chinese in args should trigger the 8x8 readability warning")
	}
}

package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func aiLastCard(p *Project) *AIChatCard {
	for i := len(p.AIChat) - 1; i >= 0; i-- {
		if p.AIChat[i].Card != nil {
			return p.AIChat[i].Card
		}
		if p.AIChat[i].Role == "assistant" && p.AIChat[i].Card == nil {
			return nil
		}
	}
	return nil
}

func aiCardValues(card *AIChatCard) []string {
	if card == nil {
		return nil
	}
	out := []string{}
	for _, o := range card.Options {
		out = append(out, o.Value)
	}
	return out
}

func aiCardHas(card *AIChatCard, val string) bool {
	for _, v := range aiCardValues(card) {
		if v == val {
			return true
		}
	}
	return false
}

func TestDetect8051ChipNotSTM32(t *testing.T) {
	c := DetectChipFromPrompt("用8051做OLED显示XXX")
	if c == nil {
		t.Fatal("8051 prompt returned nil chip")
	}
	if c.Name != "STC89C52RC" {
		t.Fatalf("8051 detected as %s, want STC89C52RC", c.Name)
	}
	resolved := ResolveAIChip("用8051做OLED显示XXX", "STM32F103C8T6")
	if resolved == nil || resolved.Name != "STC89C52RC" {
		t.Fatalf("ResolveAIChip 8051 = %+v, want STC89C52RC", resolved)
	}
	// Generic STM32 must not silently resolve to the current STM32F103C8T6 in
	// the conversational parser.
	fam, partial, exact := aiParseChipFromText("用STM32做OLED显示123")
	if fam != "STM32" || partial != "" || exact != "" {
		t.Fatalf("generic STM32 parsed as family=%q partial=%q exact=%q", fam, partial, exact)
	}
}

func TestAIChat8051OLEDFlow(t *testing.T) {
	p := NewDemoProject()
	oldChip := p.Chip
	AIChatSend(p, "用8051做OLED显示XXX")
	if p.Chip != oldChip {
		t.Fatalf("chip changed before confirmation: %s", p.Chip)
	}
	card := aiLastCard(p)
	if card == nil || !aiCardHas(card, "STC89C52RC") {
		t.Fatalf("expected 8051 chip choices, got %+v (msgs=%d)", card, len(p.AIChat))
	}
	if strings.Contains(strings.ToLower(card.Title), "stm32") {
		t.Fatalf("8051 prompt showed STM32 chip card: %s", card.Title)
	}
	res := AIChatChoose(p, "STC89C52RC")
	if p.AIChatFlow == nil || p.AIChatFlow.Stage != "interface" {
		t.Fatalf("after chip selection stage=%v res=%+v card=%+v", p.AIChatFlow, res, aiLastCard(p))
	}
	AIChatChoose(p, "I2C")
	card = aiLastCard(p)
	if card == nil || !aiCardHas(card, "XXX") || !card.AllowInput {
		t.Fatalf("expected content card with suggestion XXX, got %+v", card)
	}
	AIChatChoose(p, "XXX")
	card = aiLastCard(p)
	if card == nil || !aiCardHas(card, "16x16") || !aiCardHas(card, "8x8") {
		t.Fatalf("expected font card, got %+v", card)
	}
	AIChatChoose(p, "16x16")
	card = aiLastCard(p)
	if card == nil || !aiCardHas(card, "1") {
		t.Fatalf("expected line card, got %+v", card)
	}
	AIChatChoose(p, "1")
	card = aiLastCard(p)
	if card == nil || !aiCardHas(card, "__confirm__") || !aiCardHas(card, "__save__") {
		t.Fatalf("expected confirm card with save/confirm, got %+v", card)
	}
	// Typing "确认" must NOT execute the high-risk operation.
	beforeMsgs := len(p.AIChat)
	res = AIChatSend(p, "确认")
	if p.Chip != oldChip {
		t.Fatalf("typed confirm executed high-risk operation without card click")
	}
	if len(p.AIChat) <= beforeMsgs || p.AIChatFlow == nil || p.AIChatFlow.Pending == nil {
		t.Fatalf("typed confirm did not re-prompt; flow=%+v", p.AIChatFlow)
	}
	// Save option does not execute the operation either.
	res = AIChatChoose(p, "__save__")
	if p.Chip != oldChip || !res.RequestSave {
		t.Fatalf("save option should request save and not generate: chip=%s res=%+v", p.Chip, res)
	}
	// Manual card click executes.
	res = AIChatChoose(p, "__confirm__")
	if !res.ProjectChanged || p.Chip != "STC89C52RC" {
		t.Fatalf("confirm failed: chip=%s res=%+v", p.Chip, res)
	}
	main := p.Main()
	var initB, showB *Block
	for _, b := range main.Blocks {
		switch b.Type {
		case "oled.init":
			initB = b
		case "oled.show":
			showB = b
		}
	}
	if initB == nil || showB == nil {
		t.Fatalf("generated project missing OLED blocks: %+v", main.Blocks)
	}
	if showB.Params["text"] != "XXX" || showB.Params["font"] != "16x16" || showB.Params["line"] != "1" {
		t.Fatalf("unexpected OLED params: %+v", showB.Params)
	}
	if initB.Params["interface"] != "I2C" || !strings.Contains(initB.Params["bus"], "I2C") {
		t.Fatalf("unexpected init params: %+v", initB.Params)
	}
	// No "time display" was invented.
	gen := GenerateProject(p)
	for _, f := range gen.Files {
		if f.Path != "Core/Src/main.c" && f.Path != "Core/Src/blocks.c" {
			continue
		}
		if strings.Contains(f.Content, "RTC") || strings.Contains(f.Content, "时间") || strings.Contains(f.Content, "oled_show_time") {
			t.Fatalf("unexpected time/RTC display in generated file %s", f.Path)
		}
	}
	if p.History == nil || len(p.History.Nodes) < 2 {
		t.Fatalf("AI generation did not leave a history node: %+v", p.History)
	}
	last := p.History.Nodes[len(p.History.Nodes)-1]
	if last.Kind != "ai" {
		t.Fatalf("last history kind=%s want ai", last.Kind)
	}

	// Chat + flow + history survive project file round-trip.
	p.AIChatFlow = &AIChatFlow{Stage: "line"}
	raw, err := EncodeProjectFile(p)
	if err != nil {
		t.Fatalf("encode: %v", err)
	}
	got, err := DecodeProjectFile(raw)
	if err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(got.AIChat) != len(p.AIChat) {
		t.Fatalf("chat not persisted: %d vs %d", len(got.AIChat), len(p.AIChat))
	}
	if got.AIChatFlow == nil || got.AIChatFlow.Stage != "line" {
		t.Fatalf("flow state not persisted: %+v", got.AIChatFlow)
	}
	if got.History == nil || len(got.History.Nodes) < 2 || got.History.Current == "" {
		t.Fatalf("history not persisted: %+v", got.History)
	}
}

func TestAIChatSTM32ClarifiesAndUsesRequestedContent(t *testing.T) {
	p := NewProject("old", "STM32F103C8T6")
	AIChatSend(p, "用STM32显示XXX")
	card := aiLastCard(p)
	if card == nil || !aiCardHas(card, "F103C") {
		t.Fatalf("expected STM32 series choices, got %+v", card)
	}
	if p.AIChatFlow == nil || p.AIChatFlow.Stage != "chip_family" {
		t.Fatalf("expected chip_family stage, got %+v", p.AIChatFlow)
	}
	AIChatChoose(p, "F103C")
	card = aiLastCard(p)
	if card == nil || !aiCardHas(card, "STM32F103C8T6") || !aiCardHas(card, "STM32F103C6T6") {
		t.Fatalf("expected full part choices C8T6/C6T6, got %+v", card)
	}
	AIChatChoose(p, "STM32F103C6T6")
	card = aiLastCard(p)
	if card == nil || !aiCardHas(card, "OLED") || !aiCardHas(card, "UART") || !aiCardHas(card, "LCD") {
		t.Fatalf("expected peripheral choices after chip, got %+v", card)
	}
	AIChatChoose(p, "OLED")
	AIChatChoose(p, "I2C")
	AIChatChoose(p, "XXX")
	AIChatChoose(p, "8x8")
	AIChatChoose(p, "2")
	AIChatChoose(p, "__confirm__")
	if p.Chip != "STM32F103C6T6" {
		t.Fatalf("chip=%s want STM32F103C6T6", p.Chip)
	}
	show := p.Main().Blocks[len(p.Main().Blocks)-1]
	for _, b := range p.Main().Blocks {
		if b.Type == "oled.show" {
			show = b
		}
	}
	if show.Params["text"] != "XXX" || show.Params["font"] != "8x8" || show.Params["line"] != "2" {
		t.Fatalf("show params=%+v", show.Params)
	}
}

func TestOLEDCodegenCustomContentAndFonts(t *testing.T) {
	p := NewProject("oled_test", "STC89C52RC")
	r := p.Main()
	initB := p.AddBlock(r, "oled.init", 0, 0)
	initB.Params["interface"] = "I2C"
	show1 := p.AddBlock(r, "oled.show", 0, 0)
	show1.Params["text"] = "你好A1"
	show1.Params["mode"] = "文本"
	show1.Params["font"] = "16x16"
	show1.Params["line"] = "2"
	show2 := p.AddBlock(r, "oled.show", 0, 0)
	show2.Params["text"] = "8x8OK"
	show2.Params["mode"] = "文本"
	show2.Params["font"] = "8x8"
	show2.Params["line"] = "1"
	p.AddEdge(r, initB.ID, "out", show1.ID, "in")
	p.AddEdge(r, show1.ID, "out", show2.ID, "in")
	gen := GenerateProject(p)
	byPath := map[string]string{}
	for _, f := range gen.Files {
		byPath[f.Path] = f.Content
	}
	for _, need := range []string{"Core/Inc/oled.h", "Core/Src/oled.c", "Core/Inc/oled_font.h", "Core/Src/oled_font.c"} {
		if strings.TrimSpace(byPath[need]) == "" {
			t.Fatalf("missing generated OLED file %s", need)
		}
	}
	fontC := byPath["Core/Src/oled_font.c"]
	for _, cp := range []string{"0x4F60", "0x597D", "0x0041", "0x0038"} {
		if !strings.Contains(fontC, cp) {
			t.Fatalf("font C missing glyph %s", cp)
		}
	}
	if !strings.Contains(fontC, "oled_font_16") || !strings.Contains(fontC, "oled_font_8") {
		t.Fatalf("font C missing 16/8 font tables")
	}
	allC := byPath["Core/Src/blocks.c"] + "\n" + byPath["Core/Src/main.c"]
	if !strings.Contains(allC, `oled_init("I2C", "I2C1", "0x3C", 128, 64, "SSD1306")`) {
		t.Fatalf("generated C missing oled_init call:\n%s", allC)
	}
	if !strings.Contains(allC, `oled_show_text(2, "你好A1", 16)`) {
		t.Fatalf("generated C missing 16x16 custom text call:\n%s", allC)
	}
	if !strings.Contains(allC, `oled_show_text(1, "8x8OK", 8)`) {
		t.Fatalf("generated C missing 8x8 custom text call:\n%s", allC)
	}
	for _, hdr := range []string{"Core/Src/main.c", "Core/Inc/blocks.h"} {
		if !strings.Contains(byPath[hdr], `#include "oled.h"`) {
			t.Fatalf("%s does not include oled.h", hdr)
		}
	}
}

func TestOLEDGlyphRasterization(t *testing.T) {
	for _, tc := range []struct {
		font int
		r    rune
	}{
		{16, 'A'}, {16, '1'}, {8, 'A'}, {16, '你'}, {16, '好'},
	} {
		g := buildOLEDGlyph(tc.font, tc.r)
		if g.W != 8 && g.W != 16 {
			t.Fatalf("glyph %q width=%d", tc.r, g.W)
		}
		// Check row stride wiring.
		if g.W != 8 && g.W != 16 {
			t.Fatalf("unexpected glyph width %d", g.W)
		}
		nonZero := 0
		for _, b := range g.Pix {
			if b != 0 {
				nonZero++
			}
		}
		if nonZero == 0 {
			t.Fatalf("glyph %q (%dx%d) rasterized blank; missing system CJK/ASCII font?", tc.r, g.W, g.H)
		}
	}
}

func TestGeneratedOLEDProjectCompiles(t *testing.T) {
	gcc, err := exec.LookPath("gcc")
	if err != nil {
		t.Skip("gcc not found")
	}
	p := NewProject("oled_compile", "STC89C52RC")
	main := p.Main()
	initB := p.AddBlock(main, "oled.init", 0, 0)
	initB.Params["interface"] = "I2C"
	showB := p.AddBlock(main, "oled.show", 0, 0)
	showB.Params["text"] = "你好A1"
	showB.Params["mode"] = "文本"
	showB.Params["font"] = "16x16"
	showB.Params["line"] = "2"
	p.AddEdge(main, initB.ID, "out", showB.ID, "in")
	AIChatSend(p, "我要轮播，创建数组{123,456,789}，显示123，延时5秒，显示789，延时5秒，显示456")
	gen := GenerateProject(p)
	dir := t.TempDir()
	for _, f := range gen.Files {
		full := filepath.Join(dir, filepath.FromSlash(f.Path))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatalf("mkdir: %v", err)
		}
		if err := os.WriteFile(full, []byte(f.Content), 0o644); err != nil {
			t.Fatalf("write %s: %v", f.Path, err)
		}
	}
	srcs := []string{
		"Core/Src/main.c", "Core/Src/blocks.c", "Core/Src/tile_platform.c",
		"Core/Src/oled.c", "Core/Src/oled_font.c",
	}
	for i := range srcs {
		srcs[i] = filepath.Join(dir, filepath.FromSlash(srcs[i]))
	}
	args := []string{"-std=c11", "-Wall", "-Wextra", "-I" + filepath.Join(dir, "Core", "Inc"), "-I" + filepath.Join(dir, "drivers"), "-I" + filepath.Join(dir, "extra")}
	args = append(args, srcs...)
	args = append(args, "-o", filepath.Join(dir, "app"))
	cmd := exec.Command(gcc, args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("generated OLED project failed to compile: %v\n%s", err, string(out))
	}
	if strings.Contains(string(out), "warning:") {
		// Warnings in generated driver code are worth surfacing during tests.
		t.Logf("generated OLED project warnings:\n%s", string(out))
	}
}

func TestAIChatCarouselSubroutineAndAutoWiring(t *testing.T) {
	// Start with an existing OLED project.
	p := NewProject("oled", "STM32F103C8T6")
	main := p.Main()
	initB := p.AddBlock(main, "oled.init", 0, 0)
	showB := p.AddBlock(main, "oled.show", 0, 0)
	showB.Params["text"] = "123"
	showB.Params["font"] = "16x16"
	showB.Params["line"] = "1"
	p.AddEdge(main, initB.ID, "out", showB.ID, "in")

	msg := "我要轮播，创建数组{123,456,789}，显示123，延时5秒，显示789，延时5秒，显示456"
	res := AIChatSend(p, msg)
	if !res.ProjectChanged || res.RoutineID != "loop_display_numbers" {
		t.Fatalf("carousel result=%+v", res)
	}
	if !strings.Contains(res.Reply, "123 → 789 → 456") {
		t.Fatalf("carousel reply describes wrong display order: %s", res.Reply)
	}
	r := p.RoutineByID("loop_display_numbers")
	if r == nil {
		t.Fatalf("loop_display_numbers subroutine was not created")
	}
	need := map[string]bool{"var.array": false, "flow.set": false, "flow.loop": false, "oled.show": false, "flow.delay": false, "flow.if": false}
	custom := []string{}
	var arr, setI, show, delay, cond *Block
	var step, fix *Block
	for _, b := range r.Blocks {
		if _, ok := need[b.Type]; ok {
			need[b.Type] = true
		}
		switch b.Type {
		case "var.array":
			arr = b
		case "flow.set":
			setI = b
		case "oled.show":
			show = b
		case "flow.delay":
			delay = b
		case "code.custom":
			custom = append(custom, b.Params["code"])
			if strings.Contains(b.Params["code"], "i += 2") {
				step = b
			}
			if strings.Contains(b.Params["code"], "i -= 3") {
				fix = b
			}
		case "flow.if":
			cond = b
		}
	}
	for k, ok := range need {
		if !ok {
			t.Fatalf("subroutine missing %s block; blocks=%+v", k, r.Blocks)
		}
	}
	if arr == nil || arr.Params["name"] != "nums" || !strings.Contains(arr.Params["values"], "123") || !strings.Contains(arr.Params["values"], "789") {
		t.Fatalf("array block=%+v", arr)
	}
	if setI == nil || setI.Params["variable"] != "i" || setI.Params["value"] != "0" {
		t.Fatalf("index init block=%+v", setI)
	}
	if show == nil || show.Params["text"] != "nums[i]" || show.Params["mode"] != "数字" {
		t.Fatalf("loop display block=%+v", show)
	}
	if delay == nil || delay.Params["ms"] != "5000" {
		t.Fatalf("delay block=%+v", delay)
	}
	if cond == nil || strings.TrimSpace(cond.Params["condition"]) != "i > 2" {
		t.Fatalf("if block=%+v", cond)
	}
	if step == nil || fix == nil {
		t.Fatalf("missing custom C loop blocks: %v", custom)
	}
	// Verify wiring: loop body -> show -> delay -> step -> if -> true -> fix.
	hasEdge := func(from, port, to string) bool {
		for _, e := range r.Edges {
			if e.From == from && e.FromPort == port && e.To == to {
				return true
			}
		}
		return false
	}
	if !hasEdge(show.ID, "out", delay.ID) || !hasEdge(delay.ID, "out", step.ID) || !hasEdge(step.ID, "out", cond.ID) || !hasEdge(cond.ID, "true", fix.ID) {
		t.Fatalf("loop wiring wrong: %+v", r.Edges)
	}
	// Main: OLED show -> call.routine(loop_display_numbers).
	var call *Block
	for _, b := range main.Blocks {
		if b.Type == "call.routine" {
			call = b
		}
	}
	if call == nil || call.Params["routine"] != r.ID {
		t.Fatalf("main call block=%+v", call)
	}
	mainHasEdge := false
	for _, e := range main.Edges {
		if e.From == showB.ID && e.FromPort == "out" && e.To == call.ID {
			mainHasEdge = true
		}
	}
	if !mainHasEdge {
		t.Fatalf("call not wired after OLED show: %+v", main.Edges)
	}
	// Carousel subroutine must be auto-laid-out as a ring with a straight
	// initialization prefix before the loop head, not a single long line.
	prefixRotations := map[int]bool{}
	prefixYs := map[float32]bool{}
	for _, b := range r.Blocks {
		prefixRotations[normalizeRotation(b.Rotation)] = true
		prefixYs[b.Y] = true
	}
	if len(prefixRotations) < 2 || len(prefixYs) < 2 {
		t.Fatalf("carousel routine layout is not a rotated ring: rotations=%v ys=%v", prefixRotations, prefixYs)
	}
	var loopBlock *Block
	for _, b := range r.Blocks {
		if b.Type == "flow.loop" {
			loopBlock = b
		}
	}
	if arr == nil || setI == nil || loopBlock == nil {
		t.Fatalf("missing prefix/loop blocks")
	}
	if !(arr.X < setI.X && setI.X < loopBlock.X) {
		t.Fatalf("prefix chain should lead into loop head: arr.X=%.0f set.X=%.0f loop.X=%.0f", arr.X, setI.X, loopBlock.X)
	}
	for i := 0; i < len(r.Blocks); i++ {
		for j := i + 1; j < len(r.Blocks); j++ {
			if rectsOverlap(r.Blocks[i], r.Blocks[j]) {
				t.Fatalf("carousel layout overlaps: %s / %s", r.Blocks[i].Label, r.Blocks[j].Label)
			}
		}
	}

	// Codegen must produce real array, loop, if and OLED number display.
	gen := GenerateProject(p)
	all := ""
	for _, f := range gen.Files {
		all += f.Path + "\n" + f.Content + "\n"
	}
	for _, want := range []string{"int nums[] = {123, 456, 789};", "loop_display_numbers", "i += 2;", "if (i > 2)", "i -= 3;", "oled_show_number(1, (int)(nums[i]));", "oled_show_text(1, \"123\", 16);"} {
		if !strings.Contains(all, want) {
			// Only print the generated C sources that are relevant.
			rel := ""
			for _, f := range gen.Files {
				if f.Path == "Core/Src/main.c" || f.Path == "Core/Src/blocks.c" {
					rel += "--- " + f.Path + " ---\n" + f.Content + "\n"
				}
			}
			t.Fatalf("generated code missing %q\n%s", want, rel)
		}
	}
}

func TestAIChatModifyDeleteAndSwitchConfirm(t *testing.T) {
	p := NewProject("oled", "STM32F103C8T6")
	main := p.Main()
	initB := p.AddBlock(main, "oled.init", 0, 0)
	showB := p.AddBlock(main, "oled.show", 0, 0)
	showB.Params["text"] = "123"
	showB.Params["font"] = "16x16"
	showB.Params["line"] = "1"
	p.AddEdge(main, initB.ID, "out", showB.ID, "in")

	// Modify content without changing font when asked.
	AIChatSend(p, "修改显示内容改为 456")
	if showB.Params["text"] != "456" {
		t.Fatalf("content modify failed: %+v", showB.Params)
	}
	AIChatSend(p, "字库改为8x8")
	if showB.Params["font"] != "8x8" {
		t.Fatalf("font modify failed: %+v", showB.Params)
	}
	if showB.Params["text"] != "456" {
		t.Fatalf("font modify clobbered content: %+v", showB.Params)
	}

	// Delete requires manual confirm click.
	before := len(main.Blocks)
	AIChatSend(p, "删除 OLED 显示块")
	if len(main.Blocks) != before {
		t.Fatalf("delete executed without confirmation")
	}
	if p.AIChatFlow == nil || p.AIChatFlow.Pending == nil || p.AIChatFlow.Pending.Kind != "delete_blocks" {
		t.Fatalf("expected delete pending op, got %+v", p.AIChatFlow)
	}
	AIChatChoose(p, "__confirm__")
	if len(main.Blocks) != before-1 {
		t.Fatalf("delete after confirm blocks=%d want %d", len(main.Blocks), before-1)
	}
	// Roll back the delete from history.
	found := false
	for _, n := range p.History.Nodes {
		if strings.Contains(n.Label, "删除") {
			if RestoreHistoryNode(p, n.Parent) {
				found = true
			}
			break
		}
	}
	if !found {
		t.Fatalf("delete node not recorded in history: %+v", p.History.Nodes)
	}
	if len(p.Main().Blocks) != before {
		t.Fatalf("history rollback did not restore deleted block")
	}

	// Switch chip requires confirmation and parses ESP8266.
	AIChatSend(p, "切换芯片为 ESP8266")
	if p.Chip != "STM32F103C8T6" {
		t.Fatalf("switch executed without confirmation")
	}
	if p.AIChatFlow == nil || p.AIChatFlow.Pending == nil || p.AIChatFlow.Pending.Kind != "switch_chip" {
		t.Fatalf("expected switch pending op, got %+v", p.AIChatFlow)
	}
	AIChatChoose(p, "__confirm__")
	if p.Chip != "ESP8266EX" {
		t.Fatalf("chip=%s want ESP8266EX", p.Chip)
	}
}

func TestHistoryBranchRollbackForwardAndFork(t *testing.T) {
	p := NewProject("hist", "STM32F103C8T6")
	EnsureProjectHistory(p)
	h := p.History
	rootID := h.Current
	if len(h.Nodes) != 1 {
		t.Fatalf("initial nodes=%d", len(h.Nodes))
	}
	// Manual edit 1.
	BeginHistoryEdit(p, "手动编辑 1")
	main := p.Main()
	b1 := p.AddBlock(main, "flow.delay", 10, 10)
	SyncProjectHistory(p)
	id1 := h.Current
	// AI operation.
	RecordHistoryNode(p, "ai", "AI 操作 2", "detail")
	p.AddBlock(main, "flow.delay", 200, 10)
	SyncProjectHistory(p)
	id2 := h.Current
	if len(h.Nodes) != 3 {
		t.Fatalf("nodes=%d want 3", len(h.Nodes))
	}
	if !HistoryCanForward(p) {
		// currently at latest
	}
	if !RestoreHistoryNode(p, id1) {
		t.Fatal("rollback failed")
	}
	if len(p.Main().Blocks) != 1 || p.Main().Blocks[0].ID != b1.ID {
		t.Fatalf("after rollback blocks=%+v", p.Main().Blocks)
	}
	if !HistoryCanForward(p) {
		t.Fatalf("forward branch should be available after rollback")
	}
	if !HistoryForward(p) {
		t.Fatal("forward failed")
	}
	if len(p.Main().Blocks) != 2 {
		t.Fatalf("after forward blocks=%d want 2", len(p.Main().Blocks))
	}
	if p.History.Current != id2 {
		t.Fatalf("current=%s want %s", p.History.Current, id2)
	}
	// Roll back again then make a new edit: old forward branch is discarded.
	if !RestoreHistoryNode(p, id1) {
		t.Fatal("second rollback failed")
	}
	BeginHistoryEdit(p, "分支编辑 3")
	b3 := p.AddBlock(p.Main(), "flow.delay", 400, 10)
	SyncProjectHistory(p)
	newID := p.History.Current
	if HistoryCanForward(p) {
		t.Fatalf("forward branch should be pruned after new edit; nodes=%+v", p.History.Nodes)
	}
	for _, n := range p.History.Nodes {
		if n.ID == id2 {
			t.Fatalf("old forward node %s was not discarded", id2)
		}
	}
	if p.History.Current == newID && HistoryNodeByID(p, id1).Parent != rootID && HistoryNodeByID(p, id1).ID == id1 {
		// id1 remains as parent of the new branch
		foundNew := false
		for _, n := range p.History.Nodes {
			if n.ID == newID && n.Parent == id1 && n.Label == "分支编辑 3" {
				foundNew = true
			}
		}
		if !foundNew {
			t.Fatalf("new branch node parent wrong: %+v", HistoryNodeByID(p, newID))
		}
	}
	if len(p.Main().Blocks) != 2 || p.Main().Blocks[1].ID != b3.ID {
		t.Fatalf("new branch blocks=%+v", p.Main().Blocks)
	}
	// HistoryJSON excludes chat/history to avoid recursive snapshots.
	p.AIChat = []AIChatMessage{{Role: "user", Content: "hi"}}
	raw := p.HistoryJSON()
	if strings.Contains(raw, `"history"`) || strings.Contains(raw, `"aiChat"`) {
		t.Fatalf("HistoryJSON should omit history/chat: %s", raw)
	}
}

func TestAutoLayoutLoopRingClosesAndRotates(t *testing.T) {
	p := NewProject("ring", "STM32F103C8T6")
	r := p.Main()
	loop := p.AddBlock(r, "flow.loop", 0, 0)
	loop.Label = "主循环"
	prev := loop
	prevPort := "body"
	bodies := []*Block{}
	for i := 0; i < 3; i++ {
		b := p.AddBlock(r, "flow.delay", 0, 0)
		b.Label = fmt.Sprintf("步骤 %d", i+1)
		p.AddEdge(r, prev.ID, prevPort, b.ID, "in")
		prev = b
		prevPort = "out"
		bodies = append(bodies, b)
	}
	// Close the loop back to the head.
	p.AddEdge(r, prev.ID, "out", loop.ID, "in")
	p.AutoLayout(r)
	rots := map[int]bool{}
	ys := map[float32]bool{}
	for _, b := range r.Blocks {
		rots[normalizeRotation(b.Rotation)] = true
		ys[b.Y] = true
	}
	if len(rots) < 2 {
		t.Fatalf("expected loop ring to rotate cards by side, got rotations=%v", rots)
	}
	if len(ys) < 2 {
		t.Fatalf("expected loop ring to use more than one row, got y=%v", ys)
	}
	if normalizeRotation(loop.Rotation) != 0 {
		t.Fatalf("first loop head rotation=%d want 0", loop.Rotation)
	}
	for i := 0; i < len(r.Blocks); i++ {
		for j := i + 1; j < len(r.Blocks); j++ {
			if rectsOverlap(r.Blocks[i], r.Blocks[j]) {
				t.Fatalf("ring blocks overlap: %s / %s", r.Blocks[i].Label, r.Blocks[j].Label)
			}
		}
	}
}

func TestAIChipSearchF103COptions(t *testing.T) {
	chips := aiChipSearch("STM32", "F103C", 10)
	if len(chips) < 2 {
		t.Fatalf("too few STM32F103C options: %d", len(chips))
	}
	names := map[string]bool{}
	for _, c := range chips {
		names[c.Name] = true
	}
	if !names["STM32F103C8T6"] || !names["STM32F103C6T6"] {
		t.Fatalf("missing classic F103C parts: %v", names)
	}
	// 8051 options should include concrete catalog parts.
	chips8051 := aiChipSearch("8051", "", 8)
	if len(chips8051) < 3 {
		t.Fatalf("too few 8051 options: %+v", chips8051)
	}
	found := false
	for _, c := range chips8051 {
		if c.Name == "STC89C52RC" {
			found = true
		}
	}
	if !found {
		t.Fatalf("8051 options missing STC89C52RC")
	}
}

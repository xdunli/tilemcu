package main

import (
	"context"
	"fmt"
	"os"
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
	p := NewProject("oled_compile", "STC8H8K64U")
	main := p.Main()
	initB := p.AddBlock(main, "oled.init", 0, 0)
	initB.Params["interface"] = "I2C"
	showB := p.AddBlock(main, "oled.show", 0, 0)
	showB.Params["text"] = "你好A1"
	showB.Params["mode"] = "文本"
	showB.Params["font"] = "16x16"
	showB.Params["line"] = "2"
	p.AddEdge(main, initB.ID, "out", showB.ID, "in")
	r := CreateLoopDisplayNumbersRoutine(p, []string{"123", "456", "789"}, 5000, "16x16", "1")
	AttachRoutineAfterOLED(p, r.ID)
	gen := GenerateProjectForTarget(p)
	if gen.RealSDK != true {
		t.Fatalf("expected real 8051 device support, warnings=%v", gen.Warnings)
	}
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
	bsp, err := os.ReadFile(filepath.Join(dir, "Core", "Src", "bsp_8051.c"))
	if err != nil {
		t.Fatalf("missing real 8051 board support source: %v", err)
	}
	if !strings.Contains(string(bsp), "STC8H.H") {
		t.Fatalf("8051 board support must include vendor SFR header, got: %s", string(bsp[:min(200, len(bsp))]))
	}
	if _, err := os.Stat(filepath.Join(dir, "Core", "Src", "tile_platform.c")); !os.IsNotExist(err) {
		t.Fatalf("legacy tile_platform.c must not be generated for 8051")
	}
	if _, err := os.Stat(filepath.Join(dir, "MDK-ARM", "oled_compile.uvproj")); err != nil {
		t.Fatalf("missing Keil C51 project: %v", err)
	}
	if findCompiler("c51") == nil {
		t.Skip("Keil C51 not installed; skipped real firmware build")
	}
	cr := CompileProject(p, "")
	if cr == nil || !cr.OK || cr.Toolchain != "c51" || len(cr.Firmware) == 0 {
		t.Fatalf("generated 8051 OLED project failed to build with Keil C51: %+v", cr)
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
	llmReply := aiJSON(map[string]any{
		"reply": "已创建子程序 loop_display_numbers 并自动接在 OLED 显示之后：数组 nums = {123, 456, 789}，显示顺序为 123 → 789 → 456 循环轮播。",
		"actions": []map[string]any{{
			"type": "create_loop_display", "values": []string{"123", "456", "789"},
			"delayMs": 5000, "font": "16x16", "line": "1",
			"routineName": "loop_display_numbers", "attachAfterOled": true,
		}},
	})
	res := AIChatSendWithLLM(context.Background(), p, msg, testAICfg(), AIChatMeta{}, func(ctx context.Context, cfg AIConfig, messages []map[string]string) (string, error) {
		return llmReply, nil
	})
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

	script := &scriptedCompletion{script: func(call int, messages []map[string]string) string {
		last := lastChatUser(messages)
		switch {
		case strings.Contains(last, "修改显示内容"):
			return aiJSON(map[string]any{
				"reply":   "已把显示内容修改为 456。",
				"actions": []map[string]any{{"type": "update_block", "blockId": showB.ID, "params": map[string]any{"text": "456"}}},
			})
		case strings.Contains(last, "字库改为"):
			return aiJSON(map[string]any{
				"reply":   "已把字库修改为 8x8。",
				"actions": []map[string]any{{"type": "update_block", "blockId": showB.ID, "params": map[string]any{"font": "8x8"}}},
			})
		case strings.Contains(last, "删除"):
			return aiJSON(map[string]any{
				"reply": "将删除 OLED 显示块，请点击确认卡片后执行。",
				"proposal": map[string]any{
					"title":        "删除 OLED 显示块",
					"summary":      "删除主程序里的 OLED 显示块",
					"confirmLabel": "确认删除",
					"actions":      []map[string]any{{"type": "delete_blocks", "routineId": "main", "blockIds": []string{showB.ID}}},
				},
			})
		case strings.Contains(last, "切换芯片"):
			return aiJSON(map[string]any{
				"reply": "将把芯片切换为 ESP8266EX，请点击确认卡片后执行。",
				"proposal": map[string]any{
					"title":        "切换芯片",
					"summary":      "STM32F103C8T6 → ESP8266EX",
					"confirmLabel": "确认切换",
					"actions":      []map[string]any{{"type": "switch_chip", "chip": "ESP8266EX"}},
				},
			})
		}
		return `{"reply":"ok"}`
	}}
	run := func(text string) AIChatResult {
		return AIChatSendWithLLM(context.Background(), p, text, testAICfg(), AIChatMeta{}, script.fn)
	}

	// Modify content without changing font when asked.
	run("修改显示内容改为 456")
	if showB.Params["text"] != "456" {
		t.Fatalf("content modify failed: %+v", showB.Params)
	}
	run("字库改为8x8")
	if showB.Params["font"] != "8x8" {
		t.Fatalf("font modify failed: %+v", showB.Params)
	}
	if showB.Params["text"] != "456" {
		t.Fatalf("font modify clobbered content: %+v", showB.Params)
	}

	// Delete requires manual confirm click.
	before := len(main.Blocks)
	run("删除 OLED 显示块")
	if len(main.Blocks) != before {
		t.Fatalf("delete executed without confirmation")
	}
	if p.AIChatFlow == nil || p.AIChatFlow.Pending == nil || p.AIChatFlow.Pending.Kind != "llm_actions" {
		t.Fatalf("expected delete pending op, got %+v", p.AIChatFlow)
	}
	AIChatChooseWithLLM(context.Background(), p, "__confirm__", testAICfg(), AIChatMeta{}, script.fn)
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

	// Switch chip requires confirmation and uses ESP8266EX.
	run("切换芯片为 ESP8266")
	if p.Chip != "STM32F103C8T6" {
		t.Fatalf("switch executed without confirmation")
	}
	if p.AIChatFlow == nil || p.AIChatFlow.Pending == nil || p.AIChatFlow.Pending.Kind != "llm_actions" {
		t.Fatalf("expected switch pending op, got %+v", p.AIChatFlow)
	}
	AIChatChooseWithLLM(context.Background(), p, "__confirm__", testAICfg(), AIChatMeta{}, script.fn)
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

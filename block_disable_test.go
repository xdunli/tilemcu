package main

import (
	"strings"
	"testing"
)

func disabledTestGeneratedBlocks(t *testing.T, p *Project) map[string]string {
	t.Helper()
	gp := GenerateProject(p)
	files := map[string]string{}
	for _, f := range gp.Files {
		files[f.Path] = f.Content
	}
	return files
}

func TestDisabledStatementBlockBypassedInCodegen(t *testing.T) {
	p := NewProject("disabled_chain", "STM32F103C8T6")
	r := p.Main()
	first := p.AddBlock(r, "flow.delay", 0, 0)
	first.Params["ms"] = "1111"
	mid := p.AddBlock(r, "flow.delay", 0, 140)
	mid.Params["ms"] = "2222"
	last := p.AddBlock(r, "flow.delay", 0, 280)
	last.Params["ms"] = "3333"
	if p.AddEdge(r, first.ID, "out", mid.ID, "in") == nil || p.AddEdge(r, mid.ID, "out", last.ID, "in") == nil {
		t.Fatal("failed to wire test chain")
	}

	mid.Disabled = true
	files := disabledTestGeneratedBlocks(t, p)
	blocksC := files["Core/Src/main.c"]
	if !strings.Contains(blocksC, "tile_delay_ms(1111U);") || !strings.Contains(blocksC, "tile_delay_ms(3333U);") {
		t.Fatalf("enabled neighbours were not generated:\n%s", blocksC)
	}
	if strings.Contains(blocksC, "tile_delay_ms(2222U);") {
		t.Fatalf("disabled block statement should not be generated:\n%s", blocksC)
	}
	if !strings.Contains(blocksC, "已禁用积木") {
		t.Fatalf("generated code should document the muted block:\n%s", blocksC)
	}

	mid.Disabled = false
	files = disabledTestGeneratedBlocks(t, p)
	if !strings.Contains(files["Core/Src/main.c"], "tile_delay_ms(2222U);") {
		t.Fatalf("re-enabled block should be generated again:\n%s", files["Core/Src/main.c"])
	}
}

func TestDisabledIfBlockMutesBranchesAndContinuesWithNext(t *testing.T) {
	p := NewProject("disabled_if", "STM32F103C8T6")
	r := p.Main()
	first := p.AddBlock(r, "flow.delay", 0, 0)
	first.Params["ms"] = "111"
	cond := p.AddBlock(r, "flow.if", 0, 140)
	cond.Params["condition"] = "1"
	branch := p.AddBlock(r, "gpio.write", 260, 140)
	branch.Params["pin"] = "PB13"
	branch.Params["level"] = "高电平"
	after := p.AddBlock(r, "flow.delay", 0, 280)
	after.Params["ms"] = "222"
	if p.AddEdge(r, first.ID, "out", cond.ID, "in") == nil ||
		p.AddEdge(r, cond.ID, "true", branch.ID, "in") == nil ||
		p.AddEdge(r, cond.ID, "next", after.ID, "in") == nil {
		t.Fatal("failed to wire if test graph")
	}

	cond.Disabled = true
	files := disabledTestGeneratedBlocks(t, p)
	blocksC := files["Core/Src/main.c"]
	if strings.Contains(blocksC, "if (") {
		t.Fatalf("disabled if block should not emit an if statement:\n%s", blocksC)
	}
	if strings.Contains(blocksC, `tile_gpio_write("PB13"`) {
		t.Fatalf("branch body of disabled if must not leak into generated code:\n%s", blocksC)
	}
	if !strings.Contains(blocksC, "tile_delay_ms(222U);") || !strings.Contains(blocksC, "tile_delay_ms(111U);") {
		t.Fatalf("chain around disabled if should remain intact:\n%s", blocksC)
	}
}

func TestDisabledLoopBlockBypassesToExitWithoutLeakingBody(t *testing.T) {
	p := NewProject("disabled_loop", "STM32F103C8T6")
	r := p.Main()
	loop := p.AddBlock(r, "flow.loop", 0, 0)
	loop.Params["condition"] = "1"
	body := p.AddBlock(r, "flow.delay", 260, 0)
	body.Params["ms"] = "4444"
	after := p.AddBlock(r, "flow.delay", 0, 140)
	after.Params["ms"] = "5555"
	if p.AddEdge(r, loop.ID, "body", body.ID, "in") == nil || p.AddEdge(r, loop.ID, "exit", after.ID, "in") == nil {
		t.Fatal("failed to wire loop test graph")
	}

	loop.Disabled = true
	files := disabledTestGeneratedBlocks(t, p)
	blocksC := files["Core/Src/main.c"]
	if strings.Contains(blocksC, "while (") {
		t.Fatalf("disabled loop should not emit while:\n%s", blocksC)
	}
	if strings.Contains(blocksC, "tile_delay_ms(4444U);") {
		t.Fatalf("loop body of disabled loop must stay muted:\n%s", blocksC)
	}
	if !strings.Contains(blocksC, "tile_delay_ms(5555U);") {
		t.Fatalf("exit continuation should still be generated:\n%s", blocksC)
	}
}

func TestDisabledBlockIgnoredByPinValidation(t *testing.T) {
	p := NewProject("disabled_pin", "STM32F103C8T6")
	r := p.Main()
	oled := p.AddBlock(r, "oled.init", 0, 0)
	oled.Params["interface"] = "I2C"
	oled.Params["scl"] = "PB6"
	oled.Params["sda"] = "PB7"
	gpio := p.AddBlock(r, "gpio.write", 0, 140)
	gpio.Params["pin"] = "PB6"
	gpio.Params["level"] = "高电平"

	hasConflict := func() bool {
		for _, issue := range ValidateProject(p) {
			if issue.Tag == "引脚冲突" && strings.Contains(issue.Message, "PB6") {
				return true
			}
		}
		return false
	}
	if !hasConflict() {
		t.Fatal("expected PB6 pin conflict when both blocks are enabled")
	}
	gpio.Disabled = true
	if hasConflict() {
		t.Fatal("disabled block should not trigger a pin conflict")
	}
}

func TestDuplicateBlockKeepsDisabledState(t *testing.T) {
	p := NewProject("disabled_dup", "STM32F103C8T6")
	r := p.Main()
	b := p.AddBlock(r, "flow.delay", 10, 20)
	b.Disabled = true
	cp := p.DuplicateBlock(r, b.ID)
	if cp == nil || !cp.Disabled {
		t.Fatalf("duplicate should keep disabled state: %+v", cp)
	}
}
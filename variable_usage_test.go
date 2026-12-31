package main

import (
	"strings"
	"testing"
)

func TestVariableReferencesAndLocate(t *testing.T) {
	p := NewProject("var-usage", "STM32F103C8T6")
	p.AddVariable("temp", "int", "0", "")
	p.AddVariable("unused", "int", "0", "")
	r := p.Main()
	b1 := p.AddBlock(r, "gpio.init", 10, 10)
	b1.Params["value"] = "temp + 1"
	b2 := p.AddBlock(r, "flow.delay", 10, 100)
	b2.Params["value"] = "temp1 + temp"
	b3 := p.AddBlock(r, "flow.delay", 10, 200)
	b3.Params["value"] = "temp1"
	sub := p.AddRoutine("采样")
	sb := p.AddBlock(sub, "flow.if", 10, 10)
	sb.Params["condition"] = "temp >= 10"

	if stringHasCIdentToken("temp1 + my_temp", "temp") {
		t.Fatal("substring matching should not count as variable reference")
	}
	refs := variableReferences(p, "temp")
	if len(refs) != 3 {
		t.Fatalf("want 3 references, got %d: %+v", len(refs), refs)
	}
	if got := variableReferences(p, "unused"); len(got) != 0 {
		t.Fatalf("unused variable should have no refs, got %+v", got)
	}

	// Locate prefers the current routine and selects all blocks referencing the variable.
	a := &App{proj: p, curRoutineID: r.ID, zoom: 1, canvasW: 800, canvasH: 600, paramBufs: map[string]*string{}}
	if n := a.locateVariableReferences("temp"); n != 2 {
		t.Fatalf("locate in current routine = %d, want 2", n)
	}
	if a.curRoutineID != r.ID || !a.selectedBlockIDs[b1.ID] || !a.selectedBlockIDs[b2.ID] || a.selectedBlockIDs[b3.ID] {
		t.Fatalf("unexpected selection after locate: routine=%s ids=%+v", a.curRoutineID, a.selectedBlockIDs)
	}

	// When the current routine has no references, locate jumps to the first
	// routine containing references (project order starts with main) and selects them.
	rNoRef := p.AddRoutine("空画布")
	a.curRoutineID = rNoRef.ID
	if n := a.locateVariableReferences("temp"); n != 2 {
		t.Fatalf("cross-routine locate = %d, want 2", n)
	}
	if a.curRoutineID != r.ID || !a.selectedBlockIDs[b1.ID] || !a.selectedBlockIDs[b2.ID] {
		t.Fatalf("expected jump to main and selection of temp refs, got routine=%s ids=%+v", a.curRoutineID, a.selectedBlockIDs)
	}
	if !strings.Contains(a.status, "已选中引用变量 temp") {
		t.Fatalf("unexpected status: %q", a.status)
	}

	// A variable without block references reports clearly instead of moving selection.
	a.clearSelection()
	if n := a.locateVariableReferences("unused"); n != 0 {
		t.Fatalf("unused locate = %d, want 0", n)
	}
	if !strings.Contains(a.status, "暂未被积木引用") {
		t.Fatalf("unexpected unused status: %q", a.status)
	}
}

func TestVariableReferencesMatchRenameCount(t *testing.T) {
	p := NewProject("var-rename-count", "STM32F103C8T6")
	p.AddVariable("count", "int", "0", "")
	r := p.Main()
	b := p.AddBlock(r, "flow.set", 0, 0)
	b.Params["value"] = "count + 1"
	sub := p.AddRoutine("helper")
	sb := p.AddBlock(sub, "flow.set", 0, 0)
	sb.Params["value"] = "count = count + 1"
	refs := variableReferences(p, "count")
	if len(refs) != 2 {
		t.Fatalf("want 2 referencing blocks, got %d", len(refs))
	}
	_, err := renameProjectVariable(p, "count", "count_val")
	if err != nil {
		t.Fatal(err)
	}
	if got := variableReferences(p, "count_val"); len(got) != 2 {
		t.Fatalf("renamed variable should still have 2 refs, got %d", len(got))
	}
	if got := variableReferences(p, "count"); len(got) != 0 {
		t.Fatalf("old variable name should have 0 refs, got %d", len(got))
	}
}

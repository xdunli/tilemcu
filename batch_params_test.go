package main

import (
	"strings"
	"testing"
)

func batchParamTestApp() (*App, []*Block) {
	p := NewProject("batch-params", "STM32F103C8T6")
	r := p.Main()
	b1 := p.AddBlock(r, "flow.delay", 0, 0)
	b1.Params["ms"] = "500"
	b2 := p.AddBlock(r, "flow.delay", 0, 100)
	b2.Params["ms"] = "500"
	b3 := p.AddBlock(r, "flow.delay", 0, 200)
	b3.Params["ms"] = "800"
	a := &App{
		proj:             p,
		curRoutineID:     r.ID,
		paramBufs:        map[string]*string{},
		varPickBufs:      map[string]*string{},
		selectedBlockID:  b1.ID,
		selectedBlockIDs: map[string]bool{b1.ID: true, b2.ID: true, b3.ID: true},
	}
	return a, []*Block{b1, b2, b3}
}

func TestBatchParamsCommonFieldsAndMixed(t *testing.T) {
	a, _ := batchParamTestApp()
	r := a.currentRoutine()
	fields := a.batchCommonParamFields(r, a.selectedBlockIDsInOrder())
	if len(fields) == 0 {
		t.Fatal("expected common ms parameter")
	}
	var ms *BatchParamField
	for i := range fields {
		if fields[i].Key == "ms" {
			ms = &fields[i]
		}
	}
	if ms == nil {
		t.Fatalf("ms field missing: %+v", fields)
	}
	if !ms.Mixed || ms.Label != "毫秒" {
		t.Fatalf("expected mixed ms field, got %+v", *ms)
	}

	// Applying a unified value writes every selected block and records one undo step.
	a.openBatchParamDialog()
	if !a.batchParamOpen {
		t.Fatal("batch param dialog should open")
	}
	checked := false
	for i := range a.batchParamFields {
		if a.batchParamFields[i].Key == "ms" {
			a.batchParamChecked[i] = true
			a.batchParamBuffers["ms"] = strPtr("250")
			checked = true
		}
	}
	if !checked {
		t.Fatal("ms field not loaded into dialog")
	}
	if !a.confirmBatchParams() {
		t.Fatalf("confirm failed: %s", a.batchParamError)
	}
	if a.batchParamOpen {
		t.Fatal("dialog should close after apply")
	}
	r = a.proj.Main()
	for _, b := range r.Blocks {
		if b.Params["ms"] != "250" {
			t.Fatalf("block %s ms=%q, want 250", b.ID, b.Params["ms"])
		}
	}
	if len(a.undo) == 0 {
		t.Fatal("batch apply should push undo")
	}
	if !strings.Contains(a.status, "已批量修改 3 个积木") {
		t.Fatalf("unexpected status: %q", a.status)
	}
}

func TestBatchParamsRequiresCheckAndMultipleSelection(t *testing.T) {
	a, _ := batchParamTestApp()
	a.selectedBlockIDs = map[string]bool{a.selectedBlockID: true}
	a.openBatchParamDialog()
	if a.batchParamOpen {
		t.Fatal("single selection should not open batch editor")
	}
	if !strings.Contains(a.status, "至少两个积木") {
		t.Fatalf("unexpected single-selection status: %q", a.status)
	}

	a, _ = batchParamTestApp()
	a.openBatchParamDialog()
	if !a.confirmBatchParams() {
		if !strings.Contains(a.batchParamError, "至少一个") {
			t.Fatalf("unexpected empty-check error: %q", a.batchParamError)
		}
	} else {
		t.Fatal("apply without checking any parameter should fail")
	}
	if !a.batchParamOpen {
		t.Fatal("dialog should stay open on validation error")
	}
}

func strPtr(s string) *string { return &s }

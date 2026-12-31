package main

import (
	"strings"
	"testing"
)

func batchPinTestProject() (*Project, *Routine, []*Block) {
	p := NewProject("batch-pins", "STM32F103C8T6")
	r := p.Main()
	blocks := make([]*Block, 0, 4)
	for i, pin := range []string{"PA0", "PA1", "PA2"} {
		b := p.AddBlock(r, "gpio.write", float32(i*260+40), 80)
		b.Params["pin"] = pin
		blocks = append(blocks, b)
	}
	return p, r, blocks
}

func TestSelectSimilarBlockIDsMatchesTypeAndPreservesOrder(t *testing.T) {
	p, r, selected := batchPinTestProject()
	delay := p.AddBlock(r, "flow.delay", 900, 80)
	delay.Params["ms"] = "100"
	init := p.AddBlock(r, "gpio.init", 40, 300)
	init.Params["pin"] = "PA5"

	ids := SelectSimilarBlockIDs(r, selected[1].ID)
	if len(ids) != 3 {
		t.Fatalf("expected 3 similar gpio.write blocks, got %v", ids)
	}
	if ids[0] != selected[0].ID || ids[1] != selected[1].ID || ids[2] != selected[2].ID {
		t.Fatalf("similar selection order mismatch: %v", ids)
	}
	if got := SelectSimilarBlockIDs(r, delay.ID); len(got) != 1 || got[0] != delay.ID {
		t.Fatalf("unique flow.delay should only match itself, got %v", got)
	}
}

func TestSelectSimilarBlockIDsSeparatesGenericComponentModels(t *testing.T) {
	p := NewProject("batch-similar-component", "STM32F103C8T6")
	r := p.Main()
	// Generic component blocks share Type but differ by component/model params.
	r.Blocks = append(r.Blocks,
		&Block{ID: "d1", Type: "component.read", Params: map[string]string{"component": "dht11", "model": "DHT11"}},
		&Block{ID: "d2", Type: "component.read", Params: map[string]string{"component": "dht11", "model": "DHT11"}},
		&Block{ID: "d3", Type: "component.read", Params: map[string]string{"component": "dht22", "model": "DHT22"}},
	)
	ids := SelectSimilarBlockIDs(r, "d1")
	if len(ids) != 2 || ids[0] != "d1" || ids[1] != "d2" {
		t.Fatalf("expected only the two DHT11 reads, got %v", ids)
	}
	if got := SelectSimilarBlockIDs(r, "d3"); len(got) != 1 || got[0] != "d3" {
		t.Fatalf("DHT22 should be grouped separately, got %v", got)
	}
}

func TestBatchAssignFreePinsAllocatesDistinctFreePinsAndUpdatesLabels(t *testing.T) {
	p, r, blocks := batchPinTestProject()
	// Force a duplicate pin so re-packing visibly changes at least one block.
	blocks[1].Params["pin"] = "PA0"
	for i, b := range blocks {
		b.Label = []string{"LED 红灯 PA0", "LED 绿灯 PA0", "LED 蓝灯 PA2"}[i]
	}
	occupied := p.AddBlock(r, "gpio.init", 40, 400)
	occupied.Params["pin"] = "PA3"
	ids := []string{blocks[0].ID, blocks[1].ID, blocks[2].ID}
	assignments, err := BatchAssignFreePins(p, r, ids, "pin")
	if err != nil {
		t.Fatalf("BatchAssignFreePins failed: %v", err)
	}
	if len(assignments) != 3 {
		t.Fatalf("expected 3 assignments, got %d", len(assignments))
	}
	seen := map[string]bool{}
	for i, assign := range assignments {
		pin := pinNorm(assign.After)
		if pin == "" {
			t.Fatalf("empty pin assigned: %+v", assign)
		}
		if pin == "PA3" {
			t.Fatalf("allocated pin PA3 which is occupied by another block: %+v", assign)
		}
		if seen[pin] {
			t.Fatalf("duplicate pin assigned: %s (%+v)", pin, assignments)
		}
		seen[pin] = true
		if got := pinNorm(blocks[i].Params["pin"]); got != pin {
			t.Fatalf("block %s pin=%q, want %q", blocks[i].ID, got, pin)
		}
		if assign.Before != "" && blocks[i].Label != "" && !strings.Contains(blocks[i].Label, assign.After) {
			t.Fatalf("label %q did not update old pin %s to %s", blocks[i].Label, assign.Before, assign.After)
		}
	}
	if !seen["PA0"] && !seen["PA1"] && !seen["PA2"] {
		t.Fatalf("expected allocated pins to come from available chip pins: %+v", assignments)
	}
}

func TestBatchAssignFreePinsRollsBackWhenPinsRunOut(t *testing.T) {
	p := NewProject("batch-pins-full", "STM32F103C8T6")
	r := p.Main()
	blocks := make([]*Block, 0, 60)
	ids := make([]string, 0, 60)
	before := map[string]string{}
	for i := 0; i < 60; i++ {
		b := p.AddBlock(r, "gpio.write", float32(i), 0)
		b.Params["pin"] = "PA5"
		blocks = append(blocks, b)
		ids = append(ids, b.ID)
		before[b.ID] = b.Params["pin"]
	}
	assignments, err := BatchAssignFreePins(p, r, ids, "pin")
	if err == nil {
		t.Fatalf("expected out-of-pins error, got %d assignments", len(assignments))
	}
	if !strings.Contains(err.Error(), "空闲引脚") {
		t.Fatalf("unexpected error: %v", err)
	}
	for _, b := range blocks {
		if b.Params["pin"] != before[b.ID] {
			t.Fatalf("failed allocation must not mutate block %s: %q != %q", b.ID, b.Params["pin"], before[b.ID])
		}
	}
}

func TestBatchAssignFreePinsRejectsNonPinParamAndMissingKey(t *testing.T) {
	p, r, blocks := batchPinTestProject()
	ids := []string{blocks[0].ID, blocks[1].ID}
	if _, err := BatchAssignFreePins(p, r, ids, "ms"); err == nil {
		t.Fatal("expected non-pin parameter to be rejected")
	}
	if _, err := BatchAssignFreePins(p, r, ids, "does_not_exist"); err == nil {
		t.Fatal("expected missing parameter to be rejected")
	}
	if N := len(blocks[0].Params["pin"]); N == 0 {
		t.Fatal("rejected calls should leave params untouched")
	}
}

func TestSelectSimilarAndBatchPinDialogFlow(t *testing.T) {
	p, r, blocks := batchPinTestProject()
	// Start with a real conflict so automatic packing must change pins.
	blocks[1].Params["pin"] = "PA5"
	blocks[2].Params["pin"] = "PA5"
	a := &App{
		proj:             p,
		curRoutineID:     r.ID,
		paramBufs:        map[string]*string{},
		varPickBufs:      map[string]*string{},
		selectedBlockID:  blocks[0].ID,
		selectedBlockIDs: map[string]bool{blocks[0].ID: true},
	}
	a.selectSimilarBlocksAction()
	if len(a.selectedBlockSet()) != 3 {
		t.Fatalf("select similar should select 3 blocks, got %d", len(a.selectedBlockSet()))
	}
	if !a.openBatchPinDialog() {
		t.Fatalf("batch pin dialog should open: %s", a.status)
	}
	if !a.batchPinOpen || a.batchPinKey != "pin" {
		t.Fatalf("unexpected dialog state: open=%v key=%q", a.batchPinOpen, a.batchPinKey)
	}
	if !a.confirmBatchAssignPins() {
		t.Fatalf("confirmBatchAssignPins failed: %s", a.batchPinError)
	}
	if a.batchPinError != "" || a.batchPinNotice == "" || len(a.batchPinResult) != 3 {
		t.Fatalf("unexpected apply result: err=%q notice=%q result=%d", a.batchPinError, a.batchPinNotice, len(a.batchPinResult))
	}
	if len(a.undo) == 0 {
		t.Fatal("batch pin allocation should push one undo entry")
	}
	seen := map[string]bool{}
	for _, b := range blocks {
		pin := pinNorm(b.Params["pin"])
		if pin == "" || seen[pin] {
			t.Fatalf("pins not unique after batch allocation: %v", []string{blocks[0].Params["pin"], blocks[1].Params["pin"], blocks[2].Params["pin"]})
		}
		seen[pin] = true
	}
	a.cancelBatchPinDialog()
	if a.batchPinOpen || a.batchPinResult != nil {
		t.Fatal("cancel should clear dialog state")
	}
}

func TestBatchPinDialogRequiresMultipleSelection(t *testing.T) {
	p, r, blocks := batchPinTestProject()
	a := &App{
		proj:             p,
		curRoutineID:     r.ID,
		paramBufs:        map[string]*string{},
		varPickBufs:      map[string]*string{},
		selectedBlockID:  blocks[0].ID,
		selectedBlockIDs: map[string]bool{blocks[0].ID: true},
	}
	if a.openBatchPinDialog() {
		t.Fatal("single selection must not open batch pin dialog")
	}
	if !strings.Contains(a.status, "至少两个") {
		t.Fatalf("unexpected status: %q", a.status)
	}
}

func TestSelectSimilarAndBatchPinsCommandsRegistered(t *testing.T) {
	p := NewProject("batch-commands", "STM32F103C8T6")
	r := p.Main()
	b1 := p.AddBlock(r, "gpio.write", 0, 0)
	b2 := p.AddBlock(r, "gpio.write", 0, 80)
	a := &App{
		proj: p, curRoutineID: r.ID, paramBufs: map[string]*string{}, varPickBufs: map[string]*string{},
		selectedBlockID: b1.ID, selectedBlockIDs: map[string]bool{b1.ID: true},
	}
	foundSimilar, foundPins := false, false
	for _, cmd := range a.quickCommandList() {
		switch cmd.ID {
		case "select-similar":
			foundSimilar = cmd.Shortcut == "Ctrl+Shift+K"
		case "batch-pins":
			foundPins = true
		}
	}
	if !foundSimilar || !foundPins {
		t.Fatalf("missing quick commands: select-similar=%v batch-pins=%v", foundSimilar, foundPins)
	}
	if !a.runQuickCommand("select-similar") || !a.selectedBlockSet()[b2.ID] {
		t.Fatalf("command dispatch did not select similar block %s", b2.ID)
	}
	if !a.runQuickCommand("batch-pins") || !a.batchPinOpen {
		t.Fatalf("command dispatch did not open batch pin dialog: %s", a.status)
	}
	a.cancelBatchPinDialog()
}

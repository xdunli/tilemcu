package app

import "testing"

func smartWireTestRoutine(t *testing.T) (*Project, *Routine, []*Block) {
	t.Helper()
	p := NewProject("smart-wire-test", "STM32F103C8T6")
	r := p.Main()
	init := p.AddBlock(r, "gpio.init", 60, 80)
	init.Params["pin"] = "PA5"
	toggle := p.AddBlock(r, "gpio.toggle", 360, 80)
	toggle.Params["pin"] = "PA5"
	delay := p.AddBlock(r, "flow.delay", 660, 80)
	delay.Params["ms"] = "500"
	loop := p.AddBlock(r, "flow.loop", 960, 80)
	if init == nil || toggle == nil || delay == nil || loop == nil {
		t.Fatalf("failed to create test blocks")
	}
	if e := p.AddEdge(r, init.ID, "out", toggle.ID, "in"); e == nil {
		t.Fatalf("failed to connect init -> toggle")
	}
	if e := p.AddEdge(r, toggle.ID, "out", delay.ID, "in"); e == nil {
		t.Fatalf("failed to connect toggle -> delay")
	}
	return p, r, []*Block{init, toggle, delay, loop}
}

func TestSpliceBlockIntoEdgeRewiresChain(t *testing.T) {
	p, r, blocks := smartWireTestRoutine(t)
	init, toggle, delay, loop := blocks[0], blocks[1], blocks[2], blocks[3]
	if e := p.AddEdge(r, delay.ID, "out", loop.ID, "in"); e == nil {
		t.Fatalf("failed to connect delay -> loop")
	}
	midEdge := ""
	for _, e := range r.Edges {
		if e.From == toggle.ID && e.To == delay.ID {
			midEdge = e.ID
		}
	}
	if midEdge == "" {
		t.Fatalf("missing toggle -> delay edge")
	}
	extra := p.AddBlock(r, "flow.delay", 500, 300)
	extra.Params["ms"] = "50"
	if !spliceBlockIntoEdge(p, r, extra, midEdge) {
		t.Fatalf("spliceBlockIntoEdge returned false")
	}
	has := func(from, to string) bool {
		for _, e := range r.Edges {
			if e.From == from && e.To == to && e.FromPort == "out" && e.ToPort == "in" {
				return true
			}
		}
		return false
	}
	if !has(toggle.ID, extra.ID) || !has(extra.ID, delay.ID) {
		t.Fatalf("expected toggle -> new -> delay, got edges: %+v", r.Edges)
	}
	if has(toggle.ID, delay.ID) {
		t.Fatalf("old toggle -> delay edge should be removed")
	}
	if len(r.Edges) != 4 {
		t.Fatalf("expected 4 edges after splice, got %d: %+v", len(r.Edges), r.Edges)
	}
	if init == nil {
		t.Fatal("unreachable")
	}
}

func TestSpliceRejectsBranchAndLoopBlocks(t *testing.T) {
	p, r, blocks := smartWireTestRoutine(t)
	toggle := blocks[1]
	edgeID := r.Edges[0].ID
	branch := p.AddBlock(r, "flow.if", 500, 300)
	if branch == nil {
		t.Fatalf("flow.if block missing")
	}
	if blockIsWireable(branch) {
		t.Fatalf("flow.if must not be treated as a plain spliceable statement")
	}
	if spliceBlockIntoEdge(p, r, branch, edgeID) {
		t.Fatalf("spliceBlockIntoEdge must reject a branch block")
	}
	if len(r.Edges) < 2 {
		t.Fatalf("failed splice must keep original edges intact")
	}
	_ = toggle
}

func TestAttachBlockAfterBlockAppendsAtTail(t *testing.T) {
	p, r, blocks := smartWireTestRoutine(t)
	delay := blocks[2]
	// delay's out port is free in this fixture.
	if _, ok := blockExitEdge(r, delay.ID); !ok {
		t.Fatalf("delay should report no exit edge")
	}
	next := p.AddBlock(r, "flow.delay", 900, 260)
	next.Params["ms"] = "10"
	if !attachBlockAfterBlock(p, r, delay.ID, next.ID) {
		t.Fatalf("attachBlockAfterBlock returned false")
	}
	found := false
	for _, e := range r.Edges {
		if e.From == delay.ID && e.To == next.ID && e.FromPort == "out" && e.ToPort == "in" {
			found = true
		}
	}
	if !found {
		t.Fatalf("expected delay -> next edge, got %+v", r.Edges)
	}
}

func TestAttachBlockAfterBlockSplicesExistingDownstream(t *testing.T) {
	p, r, blocks := smartWireTestRoutine(t)
	toggle := blocks[1]
	delay := blocks[2]
	mid := p.AddBlock(r, "flow.delay", 500, 260)
	mid.Params["ms"] = "20"
	if !attachBlockAfterBlock(p, r, toggle.ID, mid.ID) {
		t.Fatalf("attachBlockAfterBlock returned false")
	}
	connected := func(from, to string) bool {
		for _, e := range r.Edges {
			if e.From == from && e.To == to {
				return true
			}
		}
		return false
	}
	if !connected(toggle.ID, mid.ID) || !connected(mid.ID, delay.ID) {
		t.Fatalf("expected toggle -> mid -> delay, got %+v", r.Edges)
	}
	if connected(toggle.ID, delay.ID) {
		t.Fatalf("direct edge toggle -> delay should be replaced by splice")
	}
}

func TestDeleteBlockWithBridgeReconnectsNeighbors(t *testing.T) {
	p, r, blocks := smartWireTestRoutine(t)
	init, toggle, delay := blocks[0], blocks[1], blocks[2]
	if !blockIsBridgeable(r, toggle.ID) {
		t.Fatalf("middle simple statement should be bridgeable")
	}
	if !deleteBlockWithBridge(p, r, toggle.ID) {
		t.Fatalf("deleteBlockWithBridge returned false")
	}
	if r.BlockByID(toggle.ID) != nil {
		t.Fatalf("toggle block should be removed")
	}
	bridged := false
	for _, e := range r.Edges {
		if e.From == init.ID && e.To == delay.ID && e.FromPort == "out" && e.ToPort == "in" {
			bridged = true
		}
		if e.From == init.ID && e.To == toggle.ID {
			t.Fatalf("dangling incoming edge remains: %+v", e)
		}
		if e.From == toggle.ID && e.To == delay.ID {
			t.Fatalf("dangling outgoing edge remains: %+v", e)
		}
	}
	if !bridged {
		t.Fatalf("expected init -> delay bridge edge, got %+v", r.Edges)
	}
}

func TestDeleteBlockWithBridgeRejectsUnsafeShapes(t *testing.T) {
	p, r, blocks := smartWireTestRoutine(t)
	loop := blocks[3]
	if blockIsBridgeable(r, loop.ID) {
		t.Fatalf("flow.loop must not be bridgeable")
	}
	if deleteBlockWithBridge(p, r, loop.ID) {
		t.Fatalf("deleteBlockWithBridge must reject flow.loop")
	}
	// First block has no incoming wire, so it cannot be bridged.
	if blockIsBridgeable(r, blocks[0].ID) {
		t.Fatalf("block without incoming wire must not be bridgeable")
	}
}

func TestSmartWireInsertTargetsOpenCorrectly(t *testing.T) {
	p, r, blocks := smartWireTestRoutine(t)
	a := &App{proj: p, curRoutineID: r.ID}
	edge := r.Edges[0]
	if !a.openQuickInsertPaletteForEdge(edge.ID) {
		t.Fatalf("openQuickInsertPaletteForEdge returned false")
	}
	if !a.commandOpen || a.wireInsertEdgeID != edge.ID || a.wireInsertAfterID != "" || !a.commandInsertUsePos {
		t.Fatalf("unexpected edge target state: open=%v edge=%q after=%q usePos=%v", a.commandOpen, a.wireInsertEdgeID, a.wireInsertAfterID, a.commandInsertUsePos)
	}
	fb, tb := r.BlockByID(edge.From), r.BlockByID(edge.To)
	fx, fy := blockCenter(fb)
	tx, ty := blockCenter(tb)
	if a.commandInsertWX != (fx+tx)/2 || a.commandInsertWY != (fy+ty)/2 {
		t.Fatalf("insertion point should be wire midpoint, got (%.1f, %.1f)", a.commandInsertWX, a.commandInsertWY)
	}
	// Smart-wiring searches only offer plain statement blocks and no snippets.
	a.snippets = []BlockSnippet{{ID: "s1", Name: "delay snippet", Blocks: []*Block{{ID: "b1", Type: "flow.delay"}}}}
	filtered := a.smartWireFilterEntries([]QuickInsertEntry{
		{SnippetID: "s1", Label: "片段"},
		{Type: "flow.loop", Label: "循环"},
		{Type: "flow.if", Label: "条件"},
		{Type: "flow.delay", Label: "延时"},
	})
	if len(filtered) != 1 || filtered[0].Type != "flow.delay" {
		t.Fatalf("smart-wire filter should keep only plain statement blocks, got %+v", filtered)
	}
	for _, e := range a.quickInsertEntries("delay") {
		if e.SnippetID != "" {
			t.Fatalf("snippets must be hidden while smart-wiring")
		}
		if _, _, ok := wireableBlockPorts(BlockDefByType(e.Type)); !ok {
			t.Fatalf("non-wireable entry leaked into smart-wire results: %+v", e)
		}
	}
	// Selecting the selected block's downstream wire midpoint when attaching after
	// a block that already drives a wire.
	a.resetSmartWireInsertTarget()
	if !a.openQuickInsertPaletteAfterBlock(blocks[1].ID) {
		t.Fatalf("openQuickInsertPaletteAfterBlock returned false")
	}
	if a.wireInsertAfterID != blocks[1].ID || a.wireInsertEdgeID != "" || !a.commandInsertUsePos {
		t.Fatalf("unexpected after target state: edge=%q after=%q usePos=%v", a.wireInsertEdgeID, a.wireInsertAfterID, a.commandInsertUsePos)
	}
	outEdge, _ := blockExitEdge(r, blocks[1].ID)
	ox, oy, _ := insertionPointForEdge(r, outEdge.ID)
	if a.commandInsertWX != ox || a.commandInsertWY != oy {
		t.Fatalf("after-with-downstream should position on outgoing wire midpoint")
	}
	// Normal quick insert clears any stale target.
	a.commandOpen = false
	a.openQuickInsertPalette()
	if a.smartWireInsertActive() {
		t.Fatalf("normal quick insert should clear smart-wire target")
	}
}

func TestFinishQuickInsertSmartWireSplicesAndAppends(t *testing.T) {
	p, r, blocks := smartWireTestRoutine(t)
	a := &App{proj: p, curRoutineID: r.ID}
	toggle, delay := blocks[1], blocks[2]

	// Splice into toggle -> delay.
	midEdge := ""
	for _, e := range r.Edges {
		if e.From == toggle.ID && e.To == delay.ID {
			midEdge = e.ID
		}
	}
	extra := p.AddBlock(r, "flow.delay", 500, 300)
	extra.Params["ms"] = "25"
	if !a.finishQuickInsertSmartWire(r, extra, midEdge, "") {
		t.Fatalf("finishQuickInsertSmartWire splice failed")
	}
	connected := func(from, to string) bool {
		for _, e := range r.Edges {
			if e.From == from && e.To == to {
				return true
			}
		}
		return false
	}
	if !connected(toggle.ID, extra.ID) || !connected(extra.ID, delay.ID) || connected(toggle.ID, delay.ID) {
		t.Fatalf("splice result incorrect: %+v", r.Edges)
	}
	if a.status == "" || len(a.status) < 4 {
		t.Fatalf("expected descriptive status after splice")
	}

	// Append after the chain tail (delay has no outgoing wire in fixture).
	tail := p.AddBlock(r, "flow.delay", 800, 300)
	tail.Params["ms"] = "5"
	if !a.finishQuickInsertSmartWire(r, tail, "", delay.ID) {
		t.Fatalf("finishQuickInsertSmartWire append failed")
	}
	if !connected(delay.ID, tail.ID) {
		t.Fatalf("expected delay -> tail after append, got %+v", r.Edges)
	}
}

func TestDeleteSelectedWithBridgeSupportsUndo(t *testing.T) {
	p, r, blocks := smartWireTestRoutine(t)
	toggle := blocks[1]
	a := &App{
		proj:             p,
		curRoutineID:     r.ID,
		selectedBlockID:  toggle.ID,
		selectedBlockIDs: map[string]bool{toggle.ID: true},
		selectedEdgeIDs:  map[string]bool{},
	}
	if !a.deleteSelectedWithBridge() {
		t.Fatalf("deleteSelectedWithBridge failed: %s", a.status)
	}
	if a.currentRoutine().BlockByID(toggle.ID) != nil {
		t.Fatalf("block should be removed from live project")
	}
	if len(a.undo) == 0 {
		t.Fatalf("expected one undo snapshot")
	}
	a.undoAction()
	restored := a.currentRoutine()
	if restored == nil || restored.BlockByID(toggle.ID) == nil {
		t.Fatalf("undo should restore the removed block")
	}
	hasToggleEdges := false
	for _, e := range restored.Edges {
		if e.From == blocks[0].ID && e.To == toggle.ID {
			hasToggleEdges = true
		}
	}
	if !hasToggleEdges {
		t.Fatalf("undo should restore original incoming edge, got %+v", restored.Edges)
	}
}

func TestSmartWireRejectsNonWireableInsertion(t *testing.T) {
	p, r, blocks := smartWireTestRoutine(t)
	a := &App{proj: p, curRoutineID: r.ID}
	if a.openQuickInsertPaletteAfterBlock(blocks[3].ID) {
		t.Fatalf("flow.loop must be rejected as an attach target")
	}
	if a.openQuickInsertPaletteAfterBlock("missing") {
		t.Fatalf("missing block must be rejected")
	}
	if a.openQuickInsertPaletteForEdge("missing-edge") {
		t.Fatalf("missing edge must be rejected")
	}
}

func TestSpliceTargetFromSelection(t *testing.T) {
	p, r, blocks := smartWireTestRoutine(t)
	a := &App{proj: p, curRoutineID: r.ID}
	// Single selected simple block -> after.
	a.selectedBlockID = blocks[1].ID
	a.selectedBlockIDs = map[string]bool{blocks[1].ID: true}
	if kind, id := a.spliceTargetFromSelection(); kind != "after" || id != blocks[1].ID {
		t.Fatalf("expected after/toggle, got %s/%s", kind, id)
	}
	// Single selected edge (no blocks) -> edge.
	a.clearSelection()
	edgeID := r.Edges[0].ID
	a.selectedEdgeID = edgeID
	a.selectedEdgeIDs = map[string]bool{edgeID: true}
	if kind, id := a.spliceTargetFromSelection(); kind != "edge" || id != edgeID {
		t.Fatalf("expected edge/%s, got %s/%s", edgeID, kind, id)
	}
	// A loop block has no single flow output, so it cannot be a target.
	a.clearSelection()
	a.selectedBlockID = blocks[3].ID
	a.selectedBlockIDs = map[string]bool{blocks[3].ID: true}
	if kind, _ := a.spliceTargetFromSelection(); kind != "" {
		t.Fatalf("flow.loop should not be a splice target, got %s", kind)
	}
}

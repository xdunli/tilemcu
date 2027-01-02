package app

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

func chainSelectionApp(t *testing.T, blocks int) (*App, *Routine, []*Block, []*Edge) {
	t.Helper()
	a := newApp()
	a.dismissModeHint()
	r := a.currentRoutine()
	r.Blocks = nil
	r.Edges = nil
	bs := make([]*Block, 0, blocks)
	for i := 0; i < blocks; i++ {
		b := a.proj.AddBlock(r, "flow.delay", float32(i*500), 0)
		if b == nil {
			t.Fatalf("add block %d failed", i)
		}
		bs = append(bs, b)
	}
	es := make([]*Edge, 0, blocks-1)
	for i := 0; i+1 < blocks; i++ {
		e := a.proj.AddEdge(r, bs[i].ID, "out", bs[i+1].ID, "in")
		if e == nil {
			t.Fatalf("add edge %d failed", i)
		}
		es = append(es, e)
	}
	a.zoom = 1
	a.panX, a.panY = 0, 0
	a.canvasW, a.canvasH = 1800, 600
	a.clearSelection()
	return a, r, bs, es
}

func edgeClick(a *App, x, y float32, mods int) {
	a.canvasInput(ui.InputEvent{Kind: ui.InputPointerDown, Button: 0, X: x, Y: y, Mods: ui.Modifiers(mods)})
}

func TestCtrlClickTogglesEdgeSelectionAndDeletesOnlyEdges(t *testing.T) {
	a, r, bs, es := chainSelectionApp(t, 3)
	// Wire 1 runs between x=212..500, wire 2 between x=712..1000 at y=48.
	edgeClick(a, 350, 48, int(ui.Ctrl))
	if len(a.selectedEdgeSet()) != 1 || !a.isEdgeSelected(es[0].ID) {
		t.Fatalf("first Ctrl+click should select edge 1, got %v", a.selectedEdgeSet())
	}
	edgeClick(a, 850, 48, int(ui.Ctrl))
	if len(a.selectedEdgeSet()) != 2 || !a.isEdgeSelected(es[0].ID) || !a.isEdgeSelected(es[1].ID) {
		t.Fatalf("second Ctrl+click should add edge 2, got %v", a.selectedEdgeSet())
	}
	// Ctrl+click on an already selected edge removes only that edge.
	edgeClick(a, 350, 48, int(ui.Ctrl))
	if len(a.selectedEdgeSet()) != 1 || a.isEdgeSelected(es[0].ID) || !a.isEdgeSelected(es[1].ID) {
		t.Fatalf("Ctrl+click on selected edge should toggle it off, got %v", a.selectedEdgeSet())
	}
	a.deleteSelectionAction()
	if len(r.Edges) != 1 || r.Edges[0].ID != es[0].ID {
		t.Fatalf("Del should remove only the selected wire, edges=%v", r.Edges)
	}
	if len(r.Blocks) != 3 || len(bs) != 3 {
		t.Fatalf("wire deletion must keep all blocks, got %d", len(r.Blocks))
	}
}

func TestShiftClickSelectsWholeEdgeChain(t *testing.T) {
	a, r, _, es := chainSelectionApp(t, 4)
	// Shift+click the middle wire: whole chain from head to tail is selected.
	edgeClick(a, 850, 48, int(ui.Shift))
	set := a.selectedEdgeSet()
	if len(set) != 3 {
		t.Fatalf("Shift+click should select all 3 wires in chain, got %v", set)
	}
	for _, e := range es {
		if !set[e.ID] {
			t.Fatalf("chain selection missing edge %s: %v", e.ID, set)
		}
	}
	if len(a.selectedBlockSet()) != 0 {
		t.Fatalf("Shift+click wire should not select blocks, got %v", a.selectedBlockSet())
	}
	a.deleteSelectionAction()
	if len(r.Edges) != 0 {
		t.Fatalf("Del should remove all selected chain wires, got %d", len(r.Edges))
	}
	if len(r.Blocks) != 4 {
		t.Fatalf("chain wire deletion must keep all 4 blocks, got %d", len(r.Blocks))
	}
}

func TestCtrlEdgeSelectionCombinesWithBlocksAndRightClickKeepsGroup(t *testing.T) {
	a, r, bs, _ := chainSelectionApp(t, 3)
	// Shift+click wire selects chain, then Ctrl+click a block keeps both sets.
	edgeClick(a, 350, 48, int(ui.Shift))
	if len(a.selectedEdgeSet()) != 2 {
		t.Fatalf("expected both chain wires, got %v", a.selectedEdgeSet())
	}
	a.toggleBlockSelection(bs[0].ID)
	if len(a.selectedEdgeSet()) != 2 || len(a.selectedBlockSet()) != 1 {
		t.Fatalf("block+wire additive selection lost data: edges=%v blocks=%v", a.selectedEdgeSet(), a.selectedBlockSet())
	}
	// Right-clicking an already selected wire in a multi-selection must keep it.
	a.selectCanvasAtLocal(350, 48)
	if len(a.selectedEdgeSet()) != 2 {
		t.Fatalf("right-click on selected wire collapsed multi selection: %v", a.selectedEdgeSet())
	}
	a.deleteSelectedEdges()
	if len(r.Edges) != 0 {
		t.Fatalf("deleteSelectedEdges should remove both wires, got %d", len(r.Edges))
	}
	if len(bs) != 3 || len(r.Blocks) != 3 {
		t.Fatalf("deleteSelectedEdges must keep all blocks, got %d", len(r.Blocks))
	}
}

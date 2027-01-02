package app

import "testing"

func TestMarqueeSelectsEdgesAndDeletesOnlyEdges(t *testing.T) {
	a := newApp()
	a.dismissModeHint()
	r := a.currentRoutine()
	r.Blocks = nil
	r.Edges = nil
	b1 := a.proj.AddBlock(r, "flow.delay", 0, 0)
	b2 := a.proj.AddBlock(r, "flow.delay", 500, 0)
	if b1 == nil || b2 == nil {
		t.Fatal("failed to add blocks")
	}
	e := a.proj.AddEdge(r, b1.ID, "out", b2.ID, "in")
	if e == nil {
		t.Fatal("failed to add edge")
	}

	// Marquee covers only the wire between the two blocks (x 280..420), not
	// either block card (x 0..212 and 500..712).
	a.clearSelection()
	a.marqueeAdd = false
	a.marqueeBase = map[string]bool{}
	a.marqueeBaseEdges = map[string]bool{}
	a.marqueeStartWX, a.marqueeStartWY = 280, 20
	a.marqueeCurWX, a.marqueeCurWY = 420, 80
	a.applyMarqueeSelection()

	if len(a.selectedBlockSet()) != 0 {
		t.Fatalf("edge-only marquee should not select blocks, got %v", a.selectedBlockSet())
	}
	if !a.isEdgeSelected(e.ID) || len(a.selectedEdgeSet()) != 1 {
		t.Fatalf("marquee should select the wire, selected edges=%v", a.selectedEdgeSet())
	}

	a.deleteSelectionAction()
	if len(r.Edges) != 0 {
		t.Fatalf("Del should remove marquee-selected edge, remaining=%d", len(r.Edges))
	}
	if r.BlockByID(b1.ID) == nil || r.BlockByID(b2.ID) == nil {
		t.Fatal("deleting marquee-selected edge must keep both blocks")
	}
	if len(r.Blocks) != 2 {
		t.Fatalf("blocks changed after deleting edge: %d", len(r.Blocks))
	}
}

func TestMarqueeDeletesMultipleEdgesWithoutBlocks(t *testing.T) {
	a := newApp()
	a.dismissModeHint()
	r := a.currentRoutine()
	r.Blocks = nil
	r.Edges = nil
	b1 := a.proj.AddBlock(r, "flow.delay", 0, 0)
	b2 := a.proj.AddBlock(r, "flow.delay", 500, 0)
	b3 := a.proj.AddBlock(r, "flow.delay", 1000, 0)
	if b1 == nil || b2 == nil || b3 == nil {
		t.Fatal("failed to add blocks")
	}
	e1 := a.proj.AddEdge(r, b1.ID, "out", b2.ID, "in")
	e2 := a.proj.AddEdge(r, b2.ID, "out", b3.ID, "in")
	if e1 == nil || e2 == nil {
		t.Fatal("failed to add edges")
	}
	// Explicit multi-edge selection: deletion must remove only edges.
	a.clearSelection()
	a.selectedEdgeIDs = map[string]bool{e1.ID: true, e2.ID: true}
	a.selectedEdgeID = e1.ID
	a.deleteSelectedEdges()
	if len(r.Edges) != 0 {
		t.Fatalf("multi-edge delete left %d edges", len(r.Edges))
	}
	if len(r.Blocks) != 3 {
		t.Fatalf("multi-edge delete changed blocks: %d", len(r.Blocks))
	}
}

func TestSegmentHitsRect(t *testing.T) {
	if !segmentHitsRect(0, 50, 100, 50, 40, 20, 60, 80) {
		t.Fatal("segment crossing rectangle should hit")
	}
	if !segmentHitsRect(0, 50, 100, 50, 50, 50, 50, 50) {
		t.Fatal("segment crossing zero-size marquee point should hit")
	}
	if segmentHitsRect(0, 0, 100, 0, 0, 20, 100, 80) {
		t.Fatal("segment outside rectangle should not hit")
	}
}

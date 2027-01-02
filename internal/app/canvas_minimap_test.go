package app

import (
	"math"
	"testing"
)

func minimapTestApp() *App {
	r := &Routine{
		ID:   "main",
		Name: "主程序",
		Blocks: []*Block{
			{ID: "b1", Type: "flow.delay", X: 0, Y: 0},
			{ID: "b2", Type: "flow.delay", X: 600, Y: 400},
		},
	}
	p := &Project{Name: "minimap-test", Routines: []*Routine{r}}
	return &App{
		proj:         p,
		curRoutineID: "main",
		zoom:         1,
		canvasW:      1000,
		canvasH:      700,
		panX:         80,
		panY:         60,
	}
}

func TestCanvasMinimapGeometryAndHit(t *testing.T) {
	a := minimapTestApp()
	route := a.currentRoutine()
	if !canvasMinimapShown(a.canvasW, a.canvasH, route) {
		t.Fatal("minimap should be shown for 2 blocks on a large canvas")
	}
	if canvasMinimapShown(300, 300, route) {
		t.Fatal("minimap should hide on a small canvas")
	}
	g := a.canvasMinimapGeometry(a.canvasW, a.canvasH, route)
	if !g.OK {
		t.Fatal("expected valid minimap geometry")
	}
	if g.Outer.X+g.Outer.W > a.canvasW || g.Outer.Y+g.Outer.H > a.canvasH {
		t.Fatalf("minimap outside canvas: %+v", g.Outer)
	}
	if !a.canvasMinimapHit(g.Outer.X+g.Outer.W/2, g.Outer.Y+g.Outer.H/2) {
		t.Fatal("center of minimap should hit")
	}
	if a.canvasMinimapHit(0, 0) {
		t.Fatal("canvas corner should not hit minimap")
	}
}

func TestCanvasMinimapPanCentersViewport(t *testing.T) {
	a := minimapTestApp()
	g := a.canvasMinimapGeometry(a.canvasW, a.canvasH, a.currentRoutine())
	if !g.OK {
		t.Fatal("expected valid minimap geometry")
	}
	// Click the center of the map: the viewport center should land on the
	// world point represented by that position.
	cx, cy := g.Inner.X+g.Inner.W/2, g.Inner.Y+g.Inner.H/2
	if !a.canvasMinimapPanTo(cx, cy) {
		t.Fatal("panTo should succeed")
	}
	wx, wy := a.screenToWorld(a.canvasW/2, a.canvasH/2)
	wantX := g.WorldX + g.WorldW/2
	wantY := g.WorldY + g.WorldH/2
	if math.Abs(float64(wx-wantX)) > 0.5 || math.Abs(float64(wy-wantY)) > 0.5 {
		t.Fatalf("viewport center = (%v,%v), want (%v,%v)", wx, wy, wantX, wantY)
	}
	// Clicking outside the map is clamped rather than jumping unpredictably.
	if !a.canvasMinimapPanTo(g.Outer.X-500, g.Outer.Y-500) {
		t.Fatal("clamped panTo should succeed")
	}
	wx2, wy2 := a.screenToWorld(a.canvasW/2, a.canvasH/2)
	if wx2 < g.WorldX-1 || wy2 < g.WorldY-1 {
		t.Fatalf("clamped viewport center escaped world bounds: (%v,%v)", wx2, wy2)
	}
}

func TestCanvasMinimapDragPreservesGrabOffsetAndDoesNotRunAway(t *testing.T) {
	a := minimapTestApp()
	g := a.canvasMinimapGeometry(a.canvasW, a.canvasH, a.currentRoutine())
	if !g.OK {
		t.Fatal("expected valid minimap geometry")
	}
	// Press inside the viewport rectangle off-center: must NOT jump.
	vr := a.canvasMinimapViewportRect(g, a.canvasW, a.canvasH)
	startPanX, startPanY := a.panX, a.panY
	grabX, grabY := vr.X+vr.W*0.25, vr.Y+vr.H*0.25
	if !a.canvasMinimapBeginDrag(grabX, grabY) {
		t.Fatal("beginDrag inside viewport should succeed")
	}
	if a.panX != startPanX || a.panY != startPanY {
		t.Fatalf("pressing inside viewport jumped pan from (%v,%v) to (%v,%v)", startPanX, startPanY, a.panX, a.panY)
	}
	// Repeatedly dragging at the right edge must stay bounded (no runaway loop).
	edgeX := g.Inner.X + g.Inner.W
	for i := 0; i < 20; i++ {
		a.canvasMinimapDragTo(edgeX, grabY)
	}
	wx1, _ := a.screenToWorld(a.canvasW/2, a.canvasH/2)
	a.canvasMinimapDragTo(edgeX, grabY)
	wx2, _ := a.screenToWorld(a.canvasW/2, a.canvasH/2)
	if math.Abs(float64(wx2-wx1)) > 0.01 {
		t.Fatalf("repeated edge drag drifted from %v to %v (runaway feedback)", wx1, wx2)
	}
	a.canvasMinimapEndDrag()
}

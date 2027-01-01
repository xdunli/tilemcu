package main

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// TestCanvasContextMenuHoverAndWheelKeepSelection 复现右键菜单打开后，
// 指针移到菜单项/滚动菜单时误选菜单下方代码块、带动画布滚动的问题。
func TestCanvasContextMenuHoverAndWheelKeepSelection(t *testing.T) {
	a := newApp()
	a.dismissModeHint()
	r := a.currentRoutine()
	if r == nil {
		t.Fatal("no routine")
	}
	r.Blocks = nil
	r.Edges = nil
	b1 := a.proj.AddBlock(r, "flow.delay", 60, 40)
	b2 := a.proj.AddBlock(r, "flow.delay", 60, 240)
	if b1 == nil || b2 == nil {
		t.Fatal("add blocks failed")
	}
	bw, _ := blockSize(b1)
	a.zoom = 1
	a.panX, a.panY = 20, 20
	a.pendingFit = false
	a.clearSelection()

	tt := ui.NewTester(a.view, 1280, 620)
	tt.Frame()
	if a.canvasW <= 0 || a.canvasH <= 0 {
		t.Fatalf("canvas has no size: %vx%v", a.canvasW, a.canvasH)
	}
	x1, y1 := a.worldToScreen(b1.X+bw/2, b1.Y+10)
	clickX, clickY := a.canvasWinX+x1, a.canvasWinY+y1
	tt.RightClickAt(clickX, clickY)
	tt.Frame()
	menu := tt.Menu()
	if len(menu) == 0 {
		t.Fatal("context menu did not open")
	}
	if a.selectedBlockID != b1.ID {
		t.Fatalf("right-click selected %q, want %q", a.selectedBlockID, b1.ID)
	}

	// Move down through menu items that sit on top of b2.
	x2, y2 := a.worldToScreen(b2.X+bw/2, b2.Y+10)
	hoverX, hoverY := a.canvasWinX+x2, a.canvasWinY+y2
	tt.Move(hoverX, hoverY)
	tt.Frame()
	if a.selectedBlockID != b1.ID {
		t.Fatalf("hovering menu over another block changed selection to %q, want %q", a.selectedBlockID, b1.ID)
	}

	// Move over blank canvas underneath the menu.
	blankX, blankY := a.canvasWinX+16, a.canvasWinY+a.canvasH-16
	tt.Move(blankX, blankY)
	tt.Frame()
	if a.selectedBlockID != b1.ID {
		t.Fatalf("hovering menu over blank canvas cleared/changed selection: %q", a.selectedBlockID)
	}

	// Wheel over the menu must not pan the canvas underneath.
	panX, panY := a.panX, a.panY
	wheelX, wheelY := a.canvasWinX+x1+40, a.canvasWinY+y1+60
	tt.Wheel(wheelX, wheelY, 0, 120)
	tt.Frame()
	if a.panX != panX || a.panY != panY {
		t.Fatalf("wheel over open menu panned canvas: (%v,%v) -> (%v,%v)", panX, panY, a.panX, a.panY)
	}
	if a.selectedBlockID != b1.ID {
		t.Fatalf("wheel over menu changed selection to %q", a.selectedBlockID)
	}
}

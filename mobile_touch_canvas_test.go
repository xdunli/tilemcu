package main

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

func touchCanvasEvent(kind ui.InputKind, button int, x, y float32) ui.InputEvent {
	return ui.InputEvent{Kind: kind, Button: button, Pointer: ui.PointerTouch, X: x, Y: y}
}

func TestCanvasTapConnectsPortsWithoutDraggingWire(t *testing.T) {
	a, r, bs, _ := chainSelectionApp(t, 2)
	r.Edges = nil
	a.zoom, a.panX, a.panY = 1, 0, 0

	outX, outY, ok := portWorldPos(bs[0], BlockDefByType(bs[0].Type), true, "out")
	if !ok {
		t.Fatal("missing output port")
	}
	inX, inY, ok := portWorldPos(bs[1], BlockDefByType(bs[1].Type), false, "in")
	if !ok {
		t.Fatal("missing input port")
	}

	// First tap arms the source port, release keeps it armed.
	if !a.canvasInput(touchCanvasEvent(ui.InputPointerDown, 0, outX, outY)) {
		t.Fatal("tap on output port was not handled")
	}
	if a.linkFromID != bs[0].ID || !a.linkClickArmed || a.linkMoved {
		t.Fatalf("output tap should arm source: id=%q armed=%v moved=%v", a.linkFromID, a.linkClickArmed, a.linkMoved)
	}
	a.canvasInput(touchCanvasEvent(ui.InputPointerUp, 0, outX, outY))
	if len(r.Edges) != 0 || a.linkFromID != bs[0].ID || !a.linkClickArmed {
		t.Fatalf("releasing first tap must keep source armed without wiring: edges=%d armed=%v", len(r.Edges), a.linkClickArmed)
	}

	// Second tap on the opposite port completes the connection.
	a.canvasInput(touchCanvasEvent(ui.InputPointerDown, 0, inX, inY))
	if len(r.Edges) != 1 || r.Edges[0].From != bs[0].ID || r.Edges[0].To != bs[1].ID {
		t.Fatalf("tap target port should create one wire, edges=%v", r.Edges)
	}
	if a.linkFromID != "" || a.linkClickArmed {
		t.Fatalf("linking state should clear after completing wire: id=%q armed=%v", a.linkFromID, a.linkClickArmed)
	}
}

func TestCanvasTouchDragFromPortDoesNotWire(t *testing.T) {
	a, r, bs, _ := chainSelectionApp(t, 2)
	r.Edges = nil
	a.zoom, a.panX, a.panY = 1, 0, 0

	outX, outY, _ := portWorldPos(bs[0], BlockDefByType(bs[0].Type), true, "out")
	inX, inY, _ := portWorldPos(bs[1], BlockDefByType(bs[1].Type), false, "in")

	a.canvasInput(touchCanvasEvent(ui.InputPointerDown, 0, outX, outY))
	moved := touchCanvasEvent(ui.InputPointerMove, 0, inX, inY)
	a.canvasInput(moved)
	a.canvasInput(touchCanvasEvent(ui.InputPointerUp, 0, inX, inY))

	if len(r.Edges) != 0 {
		t.Fatalf("drag from port must not create wires, edges=%v", r.Edges)
	}
	if a.linkFromID != "" || a.linkClickArmed || a.linkMoved {
		t.Fatalf("drag from port should cancel link state: id=%q armed=%v moved=%v", a.linkFromID, a.linkClickArmed, a.linkMoved)
	}
}

func TestCanvasMouseDragFromPortConnects(t *testing.T) {
	a, r, bs, _ := chainSelectionApp(t, 2)
	r.Edges = nil
	a.zoom, a.panX, a.panY = 1, 0, 0

	outX, outY, _ := portWorldPos(bs[0], BlockDefByType(bs[0].Type), true, "out")
	inX, inY, _ := portWorldPos(bs[1], BlockDefByType(bs[1].Type), false, "in")
	mouse := func(kind ui.InputKind, x, y float32) ui.InputEvent {
		return ui.InputEvent{Kind: kind, Button: 0, Pointer: ui.PointerMouse, X: x, Y: y}
	}

	a.canvasInput(mouse(ui.InputPointerDown, outX, outY))
	if a.linkFromID != bs[0].ID || a.linkClickArmed {
		t.Fatalf("desktop press on output port should start drag anchor: id=%q armed=%v", a.linkFromID, a.linkClickArmed)
	}
	a.canvasInput(mouse(ui.InputPointerMove, inX, inY))
	if !a.linkMoved || len(r.Edges) != 0 {
		t.Fatalf("desktop drag should update preview before release: moved=%v edges=%d", a.linkMoved, len(r.Edges))
	}
	a.canvasInput(mouse(ui.InputPointerUp, inX, inY))
	if len(r.Edges) != 1 || r.Edges[0].From != bs[0].ID || r.Edges[0].To != bs[1].ID {
		t.Fatalf("desktop drag from output to input should create wire, edges=%v", r.Edges)
	}
	if a.linkFromID != "" || a.linkClickArmed {
		t.Fatalf("link state should clear after desktop drag wire: id=%q armed=%v", a.linkFromID, a.linkClickArmed)
	}
}

func TestCanvasTouchDragMovesBlockBody(t *testing.T) {
	a, _, bs, _ := chainSelectionApp(t, 1)
	a.zoom, a.panX, a.panY = 1, 0, 0
	b := bs[0]
	startX, startY := b.X, b.Y
	// Press the center of the block body, away from ports.
	px, py := startX+blockWidth*0.5, startY+blockHeight*0.5

	a.canvasInput(touchCanvasEvent(ui.InputPointerDown, 0, px, py))
	a.canvasInput(touchCanvasEvent(ui.InputPointerMove, 0, px+80, py+30))
	a.canvasInput(touchCanvasEvent(ui.InputPointerUp, 0, px+80, py+30))

	if b.X == startX && b.Y == startY {
		t.Fatalf("touch drag on block body did not move block: (%v,%v)", b.X, b.Y)
	}
	if len(a.selectedBlockSet()) != 1 || !a.isBlockSelected(b.ID) {
		t.Fatalf("dragged block should be selected, got %v", a.selectedBlockSet())
	}
}

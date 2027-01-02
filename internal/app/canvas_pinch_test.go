package app

import (
	"math"
	"testing"

	"github.com/egoist/mygo/ui"
)

func pinchTouch(id uint64, x, y float32, phase ui.TouchPhase) ui.Touch {
	return ui.Touch{ID: id, X: x, Y: y, StartX: x, StartY: y, Phase: phase}
}

func TestCanvasTouchPinchThroughMyGoTouchFrames(t *testing.T) {
	a := newApp()
	a.dismissModeHint()
	tt := ui.NewTester(a.view, 390, 844)
	tt.Frame()
	if a.canvasW <= 0 || a.canvasH <= 0 {
		t.Fatalf("canvas has no size in mobile layout: %vx%v", a.canvasW, a.canvasH)
	}
	a.zoom, a.panX, a.panY = 1, 0, 0
	tt.Frame()

	cx := a.canvasWinX + a.canvasW/2
	cy := a.canvasWinY + a.canvasH/2
	// Two fingers land 80 DIPs apart, then spread to 160 DIPs apart.
	tt.TouchDown(1, cx-40, cy)
	tt.Frame()
	tt.TouchDown(2, cx+40, cy)
	tt.Frame()
	if !a.pinchActive {
		t.Fatal("two fingers on the canvas should start a pinch through MyGo touch frames")
	}
	tt.TouchMove(1, cx-80, cy)
	tt.TouchMove(2, cx+80, cy)
	tt.Frame()
	if math.Abs(float64(a.zoom-2)) > 0.02 {
		t.Fatalf("spreading fingers on the phone canvas should zoom 1x -> 2x, got %v", a.zoom)
	}
	tt.TouchUp(1, cx-80, cy)
	tt.TouchUp(2, cx+80, cy)
	tt.Frame()
	if a.pinchActive || a.pinchLatch {
		t.Fatalf("lifting both fingers should end pinch: active=%v latch=%v", a.pinchActive, a.pinchLatch)
	}
}

func TestCanvasTouchPinchZoomsAroundMidpointAndPans(t *testing.T) {
	a, _, _, _ := chainSelectionApp(t, 1)
	a.zoom, a.panX, a.panY = 1, 10, 20

	// Two fingers land 100 DIPs apart around (150, 100).
	a.updateCanvasPinch([]ui.Touch{
		pinchTouch(1, 100, 100, ui.TouchBegan),
		pinchTouch(2, 200, 100, ui.TouchBegan),
	})
	if !a.pinchActive || !a.pinchLatch {
		t.Fatalf("two fingers should start a pinch: active=%v latch=%v", a.pinchActive, a.pinchLatch)
	}
	if math.Abs(float64(a.zoom-1)) > 1e-5 {
		t.Fatalf("starting a pinch must not jump the zoom, got %v", a.zoom)
	}

	// Spread to 200 DIPs apart while the midpoint stays put: zoom doubles and
	// the world point under the midpoint stays under it.
	wx, wy := a.screenToWorld(150, 100)
	a.updateCanvasPinch([]ui.Touch{
		pinchTouch(1, 50, 100, ui.TouchMoved),
		pinchTouch(2, 250, 100, ui.TouchMoved),
	})
	if math.Abs(float64(a.zoom-2)) > 1e-4 {
		t.Fatalf("spreading fingers to 2x distance should zoom to 2x, got %v", a.zoom)
	}
	nwx, nwy := a.screenToWorld(150, 100)
	if math.Abs(float64(nwx-wx)) > 1e-3 || math.Abs(float64(nwy-wy)) > 1e-3 {
		t.Fatalf("pinch midpoint anchor drifted: before=(%v,%v) after=(%v,%v)", wx, wy, nwx, nwy)
	}

	// Slide both fingers +20,+20 DIPs at the same distance: pan with midpoint.
	a.updateCanvasPinch([]ui.Touch{
		pinchTouch(1, 70, 120, ui.TouchMoved),
		pinchTouch(2, 270, 120, ui.TouchMoved),
	})
	if math.Abs(float64(a.zoom-2)) > 1e-4 {
		t.Fatalf("sliding both fingers must keep zoom at 2, got %v", a.zoom)
	}
	px, py := a.screenToWorld(170, 120)
	if math.Abs(float64(px-wx)) > 1e-3 || math.Abs(float64(py-wy)) > 1e-3 {
		t.Fatalf("two-finger pan should carry the world point to the new midpoint: got=(%v,%v) want=(%v,%v)", px, py, wx, wy)
	}

	// Lifting both fingers ends the gesture and releases the touch latch.
	a.updateCanvasPinch([]ui.Touch{
		pinchTouch(1, 70, 120, ui.TouchEnded),
		pinchTouch(2, 270, 120, ui.TouchEnded),
	})
	if a.pinchActive || a.pinchLatch {
		t.Fatalf("ended touches must clear pinch state: active=%v latch=%v", a.pinchActive, a.pinchLatch)
	}
}

func TestCanvasTouchPinchZoomLimitsAndSpikeClamp(t *testing.T) {
	a, _, _, _ := chainSelectionApp(t, 1)
	a.zoom, a.panX, a.panY = 1, 0, 0

	a.updateCanvasPinch([]ui.Touch{
		pinchTouch(1, 100, 100, ui.TouchBegan),
		pinchTouch(2, 200, 100, ui.TouchBegan),
	})
	// A sudden jump in distance must be limited by the per-frame clamp (2x).
	a.updateCanvasPinch([]ui.Touch{
		pinchTouch(1, -400, 100, ui.TouchMoved),
		pinchTouch(2, 700, 100, ui.TouchMoved),
	})
	if math.Abs(float64(a.zoom-2)) > 1e-3 {
		t.Fatalf("single-frame pinch spike should be clamped to 2x, got %v", a.zoom)
	}
	a.updateCanvasPinch([]ui.Touch{
		pinchTouch(1, -400, 100, ui.TouchMoved),
		pinchTouch(2, 1600, 100, ui.TouchMoved),
	})
	if math.Abs(float64(a.zoom-pinchMaxZoom)) > 1e-3 {
		t.Fatalf("spreading further should settle at max zoom %v, got %v", pinchMaxZoom, a.zoom)
	}

	// Halve the finger distance frame after frame around the same midpoint:
	// zoom must shrink and stop exactly at the minimum.
	half := float32(400)
	for i := 0; i < 10; i++ {
		half /= 2
		a.updateCanvasPinch([]ui.Touch{
			pinchTouch(1, 600-half, 100, ui.TouchMoved),
			pinchTouch(2, 600+half, 100, ui.TouchMoved),
		})
	}
	if math.Abs(float64(a.zoom-pinchMinZoom)) > 1e-3 {
		t.Fatalf("repeated pinching should settle at min zoom %v, got %v", pinchMinZoom, a.zoom)
	}
}

func TestCanvasPinchCancelsBlockDragAndSwallowsFingerPointerEvents(t *testing.T) {
	a, _, bs, _ := chainSelectionApp(t, 1)
	a.zoom, a.panX, a.panY = 1, 0, 0
	b := bs[0]
	startX, startY := b.X, b.Y
	px, py := startX+blockWidth*0.5, startY+blockHeight*0.5

	// First finger starts dragging the block body.
	if !a.canvasInput(touchCanvasEvent(ui.InputPointerDown, 0, px, py)) {
		t.Fatal("first finger down on block was not handled")
	}
	a.canvasInput(touchCanvasEvent(ui.InputPointerMove, 0, px+90, py+30))
	if b.X == startX && b.Y == startY {
		t.Fatal("precondition: block should have moved before pinch started")
	}

	// Second finger lands: the in-progress block drag is cancelled and the
	// block returns to where it was.
	a.updateCanvasPinch([]ui.Touch{
		pinchTouch(1, px, py, ui.TouchMoved),
		pinchTouch(2, px+120, py, ui.TouchBegan),
	})
	if b.X != startX || b.Y != startY {
		t.Fatalf("pinch start should restore dragged block: got (%v,%v) want (%v,%v)", b.X, b.Y, startX, startY)
	}
	if a.dragBlockID != "" || a.panning || a.marqueeArmed {
		t.Fatalf("pinch start should clear single-finger gesture state: drag=%q pan=%v marquee=%v",
			a.dragBlockID, a.panning, a.marqueeArmed)
	}

	// Individual finger pointer moves/ups while pinching must not move blocks
	// or click through.
	beforePanX, beforePanY := a.panX, a.panY
	if !a.canvasInput(touchCanvasEvent(ui.InputPointerMove, 0, px+300, py+200)) {
		t.Fatal("pinch should swallow finger pointer move")
	}
	if b.X != startX || b.Y != startY || a.panX != beforePanX || a.panY != beforePanY {
		t.Fatalf("finger move while pinching changed canvas/block: block=(%v,%v) pan=(%v,%v)", b.X, b.Y, a.panX, a.panY)
	}
	if !a.canvasInput(touchCanvasEvent(ui.InputPointerUp, 0, px+300, py+200)) {
		t.Fatal("pinch should swallow finger pointer up")
	}
	if a.selectedBlockSet() == nil {
		t.Fatal("selection map should stay valid")
	}

	// One finger lifts, the other lingers: still no single-finger pan until
	// all fingers are up.
	a.updateCanvasPinch([]ui.Touch{
		pinchTouch(2, px+120, py, ui.TouchMoved),
	})
	if a.pinchActive || !a.pinchLatch {
		t.Fatalf("remaining finger should stop zoom but keep latch: active=%v latch=%v", a.pinchActive, a.pinchLatch)
	}
	a.canvasInput(touchCanvasEvent(ui.InputPointerMove, 0, px+500, py+400))
	if a.panX != beforePanX || a.panY != beforePanY {
		t.Fatalf("remaining finger after pinch must not pan: pan=(%v,%v)", a.panX, a.panY)
	}
	a.updateCanvasPinch([]ui.Touch{pinchTouch(2, px+120, py, ui.TouchEnded)})
	if a.pinchLatch {
		t.Fatal("all fingers lifted should release pinch latch")
	}
}

func TestCanvasPinchIgnoresRawTouchesWhenInputZoomOwnsGesture(t *testing.T) {
	a, _, _, _ := chainSelectionApp(t, 1)
	a.zoom, a.panX, a.panY = 1, 0, 0

	// Safari-style gesture pinch arrives as InputZoom.
	if !a.canvasInput(ui.InputEvent{Kind: ui.InputZoom, Scale: 1.5, X: 150, Y: 100}) {
		t.Fatal("InputZoom was not handled")
	}
	if math.Abs(float64(a.zoom-1.5)) > 1e-4 {
		t.Fatalf("InputZoom should zoom to 1.5, got %v", a.zoom)
	}

	// The same pinch's raw fingers must not zoom a second time.
	a.updateCanvasPinch([]ui.Touch{
		pinchTouch(1, 100, 100, ui.TouchBegan),
		pinchTouch(2, 200, 100, ui.TouchBegan),
	})
	if a.pinchActive {
		t.Fatal("raw touches should not start a second pinch when InputZoom owns the gesture")
	}
	if math.Abs(float64(a.zoom-1.5)) > 1e-4 {
		t.Fatalf("raw touches double-applied the zoom: got %v", a.zoom)
	}

	// After fingers lift, a later raw two-finger pinch works normally again.
	a.updateCanvasPinch(nil)
	if a.pinchZoomEventLatch || a.pinchLatch {
		t.Fatalf("no-touch build should clear InputZoom latches: zoomLatch=%v latch=%v", a.pinchZoomEventLatch, a.pinchLatch)
	}
	a.updateCanvasPinch([]ui.Touch{
		pinchTouch(3, 100, 100, ui.TouchBegan),
		pinchTouch(4, 200, 100, ui.TouchBegan),
	})
	a.updateCanvasPinch([]ui.Touch{
		pinchTouch(3, 50, 100, ui.TouchMoved),
		pinchTouch(4, 250, 100, ui.TouchMoved),
	})
	if !a.pinchActive || math.Abs(float64(a.zoom-pinchMaxZoom)) > 1e-3 {
		t.Fatalf("later raw pinch should zoom 2x from 1.5 and clamp at %v: active=%v zoom=%v", pinchMaxZoom, a.pinchActive, a.zoom)
	}
}

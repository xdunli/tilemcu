package main

import (
	"math"

	"github.com/egoist/mygo/ui"
)

const (
	pinchMinZoom = 0.25
	pinchMaxZoom = 2.8
)

// updateCanvasPinch recognizes a two-finger pinch on the canvas from the
// per-finger touches MyGo reports on phones and touch screens. It zooms around
// the midpoint of the two fingers and also pans with that midpoint, so the
// content under the fingers follows them. A mouse/touchpad pinch continues to
// arrive as ui.InputZoom and is handled in canvasInput.
func (a *App) updateCanvasPinch(touches []ui.Touch) {
	var active [2]ui.Touch
	n := 0
	for _, t := range touches {
		if t.Phase == ui.TouchEnded || t.Phase == ui.TouchCanceled {
			continue
		}
		if n < 2 {
			active[n] = t
			n++
		}
	}
	if n == 0 {
		a.pinchActive = false
		a.pinchLatch = false
		a.pinchZoomEventLatch = false
		a.pinchID0, a.pinchID1 = 0, 0
		return
	}
	if a.pinchZoomEventLatch {
		// Safari's gesture events (InputZoom) already applied this pinch; do
		// not apply the same gesture again through the raw finger positions.
		a.pinchActive = false
		return
	}
	if n < 2 {
		// One finger left after a pinch: stop zooming, but keep suppressing
		// its pointer events until every finger lifts so it cannot start a
		// drag or tap by accident.
		a.pinchActive = false
		return
	}

	dx := active[1].X - active[0].X
	dy := active[1].Y - active[0].Y
	dist := float32(math.Hypot(float64(dx), float64(dy)))
	if dist < 1 {
		dist = 1
	}
	midX := (active[0].X + active[1].X) / 2
	midY := (active[0].Y + active[1].Y) / 2

	if !a.pinchActive || a.pinchID0 != active[0].ID || a.pinchID1 != active[1].ID {
		if !a.pinchActive {
			a.cancelPointerGestureForPinch()
		}
		a.pinchActive = true
		a.pinchLatch = true
		a.pinchID0, a.pinchID1 = active[0].ID, active[1].ID
		a.pinchLastDist = dist
		a.pinchMidX, a.pinchMidY = midX, midY
		return
	}

	prevDist := a.pinchLastDist
	if prevDist < 1 {
		prevDist = 1
	}
	ratio := dist / prevDist
	// Clamp per-frame spikes (a finger slipping, a dropped frame) so the
	// canvas never jumps wildly.
	if ratio < 0.5 {
		ratio = 0.5
	}
	if ratio > 2.0 {
		ratio = 2.0
	}
	nz := a.zoom * ratio
	if nz < pinchMinZoom {
		nz = pinchMinZoom
	}
	if nz > pinchMaxZoom {
		nz = pinchMaxZoom
	}
	if nz != a.zoom || midX != a.pinchMidX || midY != a.pinchMidY {
		wx, wy := a.screenToWorld(a.pinchMidX, a.pinchMidY)
		a.zoom = nz
		a.panX = midX - wx*nz
		a.panY = midY - wy*nz
	}
	a.pinchLastDist = dist
	a.pinchMidX, a.pinchMidY = midX, midY
}

// cancelPointerGestureForPinch drops the single-finger interaction that was in
// progress when the second finger landed, restoring any block it had moved.
func (a *App) cancelPointerGestureForPinch() {
	if a.dragBlockID != "" {
		if a.dragMoved {
			if route := a.currentRoutine(); route != nil {
				for id, o := range a.dragOrigins {
					if b := route.BlockByID(id); b != nil {
						b.X, b.Y = o[0], o[1]
					}
				}
			}
		}
		a.dragBlockID = ""
		a.dragOrigins = nil
		a.dragUndo = nil
		a.dragMoved = false
	}
	a.panning = false
	a.marqueeArmed = false
	a.marqueeActive = false
	a.marqueeBase = nil
	a.marqueeBaseEdges = nil
	if a.linkFromID != "" {
		a.clearLinkState()
	}
}

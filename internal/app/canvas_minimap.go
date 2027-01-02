package app

import (
	"github.com/egoist/mygo/ui"
)

const (
	canvasMinimapWidth   = 196
	canvasMinimapHeight  = 132
	canvasMinimapMargin  = 14
	canvasMinimapPadding = 7
)

// canvasMinimapGeometry describes the on-canvas overview map and the world
// rectangle it currently represents. The mapping is always uniform so blocks
// keep their real aspect ratio and drag/click navigation feels predictable.
type canvasMinimapGeometry struct {
	Outer ui.Rect
	Inner ui.Rect

	WorldX float32
	WorldY float32
	WorldW float32
	WorldH float32
	Scale  float32
	OK     bool
}

func canvasMinimapShown(w, h float32, route *Routine) bool {
	if route == nil || len(route.Blocks) < 2 {
		return false
	}
	return w >= 560 && h >= 360
}

func (a *App) canvasMinimapGeometry(w, h float32, route *Routine) canvasMinimapGeometry {
	var g canvasMinimapGeometry
	if a == nil || !canvasMinimapShown(w, h, route) {
		return g
	}
	z := a.zoom
	if z < 0.05 {
		return g
	}

	minX, minY := float32(0), float32(0)
	maxX, maxY := float32(0), float32(0)
	hasBounds := false
	for _, b := range route.Blocks {
		if b == nil {
			continue
		}
		bx, by, bw, bh := blockBounds(b)
		if !hasBounds {
			minX, minY, maxX, maxY = bx, by, bx+bw, by+bh
			hasBounds = true
			continue
		}
		minX = min(minX, bx)
		minY = min(minY, by)
		maxX = max(maxX, bx+bw)
		maxY = max(maxY, by+bh)
	}
	if !hasBounds {
		return g
	}
	// Include the visible viewport so the indicator never leaves the map even
	// when the user pans away from all blocks.
	vx0, vy0 := a.screenToWorld(0, 0)
	vx1, vy1 := a.screenToWorld(w, h)
	minX = min(minX, vx0)
	minY = min(minY, vy0)
	maxX = max(maxX, vx1)
	maxY = max(maxY, vy1)

	const worldPad = float32(90)
	minX -= worldPad
	minY -= worldPad
	maxX += worldPad
	maxY += worldPad
	worldW, worldH := maxX-minX, maxY-minY
	if worldW < 1 {
		worldW = 1
	}
	if worldH < 1 {
		worldH = 1
	}

	outer := ui.Rect{
		X: canvasMinimapMargin,
		Y: h - canvasMinimapHeight - canvasMinimapMargin,
		W: canvasMinimapWidth,
		H: canvasMinimapHeight,
	}
	inner := ui.Rect{
		X: outer.X + canvasMinimapPadding,
		Y: outer.Y + canvasMinimapPadding,
		W: outer.W - canvasMinimapPadding*2,
		H: outer.H - canvasMinimapPadding*2,
	}
	scale := min(inner.W/worldW, inner.H/worldH)
	if scale <= 0 {
		return g
	}
	// Center the fitted world inside the inner viewport.
	usedW, usedH := worldW*scale, worldH*scale
	inner.X += (inner.W - usedW) / 2
	inner.Y += (inner.H - usedH) / 2
	inner.W, inner.H = usedW, usedH

	return canvasMinimapGeometry{
		Outer:  outer,
		Inner:  inner,
		WorldX: minX, WorldY: minY,
		WorldW: worldW, WorldH: worldH,
		Scale: scale,
		OK:    true,
	}
}

func (g canvasMinimapGeometry) worldToMini(wx, wy float32) (float32, float32) {
	return g.Inner.X + (wx-g.WorldX)*g.Scale, g.Inner.Y + (wy-g.WorldY)*g.Scale
}

func (a *App) canvasMinimapHit(lx, ly float32) bool {
	route := a.currentRoutine()
	if route == nil {
		return false
	}
	g := a.canvasMinimapGeometry(a.canvasW, a.canvasH, route)
	if !g.OK {
		return false
	}
	return lx >= g.Outer.X && lx <= g.Outer.X+g.Outer.W && ly >= g.Outer.Y && ly <= g.Outer.Y+g.Outer.H
}

func (a *App) canvasMinimapViewportRect(g canvasMinimapGeometry, w, h float32) ui.Rect {
	vx0, vy0 := a.screenToWorld(0, 0)
	vx1, vy1 := a.screenToWorld(w, h)
	sx1, sy1 := g.worldToMini(vx0, vy0)
	sx2, sy2 := g.worldToMini(vx1, vy1)
	vr := ui.Rect{X: sx1, Y: sy1, W: sx2 - sx1, H: sy2 - sy1}
	if vr.W < 2 {
		vr.W = 2
	}
	if vr.H < 2 {
		vr.H = 2
	}
	return vr
}

// canvasMinimapBeginDrag freezes the minimap's world-to-mini mapping for the
// duration of the drag so moving the viewport never rescales the map under the
// pointer (which used to create a runaway feedback loop). Clicking inside the
// viewport box preserves the grab offset for smooth 1:1 dragging; clicking
// outside jumps the viewport center to that point.
func (a *App) canvasMinimapBeginDrag(lx, ly float32) bool {
	route := a.currentRoutine()
	if route == nil {
		return false
	}
	g := a.canvasMinimapGeometry(a.canvasW, a.canvasH, route)
	if !g.OK || g.Scale <= 0 {
		return false
	}
	a.minimapDrag = true
	a.minimapDragGeom = g
	vr := a.canvasMinimapViewportRect(g, a.canvasW, a.canvasH)
	if lx >= vr.X && lx <= vr.X+vr.W && ly >= vr.Y && ly <= vr.Y+vr.H {
		a.minimapGrabDX = lx - (vr.X + vr.W/2)
		a.minimapGrabDY = ly - (vr.Y + vr.H/2)
		return true
	}
	a.minimapGrabDX = 0
	a.minimapGrabDY = 0
	return a.canvasMinimapPanWithGeom(g, lx, ly)
}

func (a *App) canvasMinimapDragTo(lx, ly float32) bool {
	if !a.minimapDrag || !a.minimapDragGeom.OK {
		return false
	}
	return a.canvasMinimapPanWithGeom(a.minimapDragGeom, lx-a.minimapGrabDX, ly-a.minimapGrabDY)
}

func (a *App) canvasMinimapEndDrag() {
	a.minimapDrag = false
	a.minimapDragGeom = canvasMinimapGeometry{}
	a.minimapGrabDX = 0
	a.minimapGrabDY = 0
}

// canvasMinimapPanTo centers the canvas viewport on the world point under the
// given local canvas coordinates. Points outside the map are clamped so
// dragging past an edge keeps panning to the boundary instead of jumping.
func (a *App) canvasMinimapPanTo(lx, ly float32) bool {
	if a.minimapDrag && a.minimapDragGeom.OK {
		return a.canvasMinimapPanWithGeom(a.minimapDragGeom, lx, ly)
	}
	route := a.currentRoutine()
	if route == nil {
		return false
	}
	g := a.canvasMinimapGeometry(a.canvasW, a.canvasH, route)
	return a.canvasMinimapPanWithGeom(g, lx, ly)
}

func (a *App) canvasMinimapPanWithGeom(g canvasMinimapGeometry, lx, ly float32) bool {
	if !g.OK || g.Scale <= 0 {
		return false
	}
	if lx < g.Inner.X {
		lx = g.Inner.X
	}
	if lx > g.Inner.X+g.Inner.W {
		lx = g.Inner.X + g.Inner.W
	}
	if ly < g.Inner.Y {
		ly = g.Inner.Y
	}
	if ly > g.Inner.Y+g.Inner.H {
		ly = g.Inner.Y + g.Inner.H
	}
	wx := g.WorldX + (lx-g.Inner.X)/g.Scale
	wy := g.WorldY + (ly-g.Inner.Y)/g.Scale
	a.panX = a.canvasW/2 - wx*a.zoom
	a.panY = a.canvasH/2 - wy*a.zoom
	return true
}

// drawCanvasMinimap paints a compact overview of the current routine in the
// bottom-right corner of the canvas. Clicking or dragging inside it jumps the
// viewport directly to that part of the graph, which makes navigating large
// templates and 50+ block projects much faster.
func (a *App) drawCanvasMinimap(p *ui.Painter, w, h float32, pal palette, route *Routine) {
	a.drawCanvasMinimapWithIndex(p, w, h, pal, route, nil)
}

// The minimap is only ~196x132 pixels. Very large routines contain thousands
// of blocks and wires whose individual rectangles collapse into the same few
// pixels, so drawing every one of them only bloats the paint list (and makes
// every pan frame slower) without changing what the eye sees. Cap the sampled
// elements while keeping normal-sized projects exact.
const (
	minimapMaxBlockRects = 120
	minimapMaxEdgeLines  = 140
)

func minimapSampleStride(n, limit int) int {
	if limit <= 0 || n <= limit {
		return 1
	}
	return (n + limit - 1) / limit
}

func (a *App) drawCanvasMinimapWithIndex(p *ui.Painter, w, h float32, pal palette, route *Routine, blockByID map[string]*Block) {
	var g canvasMinimapGeometry
	if a.minimapDrag && a.minimapDragGeom.OK {
		g = a.minimapDragGeom
	} else {
		g = a.canvasMinimapGeometry(w, h, route)
	}
	if !g.OK {
		return
	}
	p.Fill(g.Outer, alphaColor(pal.Surface, 0.94), 10)
	p.Stroke(g.Outer, pal.Border, 10, 1)
	p.Fill(g.Inner, alphaColor(pal.CanvasBg, 0.85), 4)

	if blockByID == nil && len(route.Edges) > 0 && len(route.Blocks) > 8 {
		blockByID = make(map[string]*Block, len(route.Blocks))
		for _, b := range route.Blocks {
			if b != nil {
				blockByID[b.ID] = b
			}
		}
	}
	lookupBlock := func(id string) *Block {
		if blockByID != nil {
			return blockByID[id]
		}
		return route.BlockByID(id)
	}

	// Edges first, matching the layering of the main canvas. In the tiny
	// 196x132 minimap, block centers are visually indistinguishable from port
	// endpoints and avoid two BlockDefByType + portWorldPos lookups per edge.
	edgeCol := alphaColor(pal.Edge, 0.55)
	edgeStride := minimapSampleStride(len(route.Edges), minimapMaxEdgeLines)
	miniEdges := &a.canvasMinimapEdgePath
	miniEdges.Reset()
	hasMiniEdges := false
	for i := 0; i < len(route.Edges); i += edgeStride {
		e := route.Edges[i]
		fb, tb := lookupBlock(e.From), lookupBlock(e.To)
		if fb == nil || tb == nil {
			continue
		}
		fx, fy := blockCenter(fb)
		tx, ty := blockCenter(tb)
		x1, y1 := g.worldToMini(fx, fy)
		x2, y2 := g.worldToMini(tx, ty)
		miniEdges.MoveTo(x1, y1)
		miniEdges.LineTo(x2, y2)
		hasMiniEdges = true
	}
	if hasMiniEdges {
		p.StrokePath(miniEdges, 1, edgeCol)
	}

	blockStride := minimapSampleStride(len(route.Blocks), minimapMaxBlockRects)
	miniBlocks := &a.canvasMinimapBlockPath
	miniSelected := &a.canvasMinimapSelPath
	miniBlocks.Reset()
	miniSelected.Reset()
	hasMiniBlocks, hasMiniSelected := false, false
	addMiniRect := func(path *ui.Path, x, y, rw, rh float32) {
		path.MoveTo(x, y).LineTo(x+rw, y).LineTo(x+rw, y+rh).LineTo(x, y+rh).Close()
	}
	for i := 0; i < len(route.Blocks); i += blockStride {
		b := route.Blocks[i]
		if b == nil {
			continue
		}
		rot := normalizeRotation(b.Rotation)
		bw, bh := blockSizeForRotation(rot)
		x1, y1 := g.worldToMini(b.X, b.Y)
		x2, y2 := g.worldToMini(b.X+bw, b.Y+bh)
		rw, rh := x2-x1, y2-y1
		if rw < 1.5 {
			rw = 1.5
		}
		if rh < 1.5 {
			rh = 1.5
		}
		if a.isBlockSelected(b.ID) {
			addMiniRect(miniSelected, x1, y1, rw, rh)
			hasMiniSelected = true
		} else {
			addMiniRect(miniBlocks, x1, y1, rw, rh)
			hasMiniBlocks = true
		}
	}
	if hasMiniBlocks {
		p.FillPath(miniBlocks, alphaColor(pal.Edge, 0.82))
	}
	if hasMiniSelected {
		p.FillPath(miniSelected, pal.Accent)
	}

	// Current viewport indicator, clipped inside the minimap frame.
	vr := a.canvasMinimapViewportRect(g, w, h)
	p.Clip(g.Outer, 10, func() {
		p.Fill(vr, alphaColor(pal.Accent, 0.14), 2)
		p.Stroke(vr, pal.Accent, 2, 1.4)
	})
}

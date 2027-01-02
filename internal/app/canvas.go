package app

import (
	"fmt"
	"math"
	"strings"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"
)

const (
	blockWidth  float32 = 212
	blockHeight float32 = 96
)

// normalizeRotation folds a quarter-turn count into 0..3.
func normalizeRotation(rot int) int {
	rot %= 4
	if rot < 0 {
		rot += 4
	}
	return rot
}

// blockSizeForRotation returns the axis-aligned bounding box size of a card
// rotated clockwise by rot quarter-turns.
func blockSizeForRotation(rot int) (float32, float32) {
	if normalizeRotation(rot)%2 == 1 {
		return blockHeight, blockWidth
	}
	return blockWidth, blockHeight
}

func blockSize(b *Block) (float32, float32) {
	if b == nil {
		return blockWidth, blockHeight
	}
	return blockSizeForRotation(b.Rotation)
}

func blockBounds(b *Block) (x, y, w, h float32) {
	if b == nil {
		return 0, 0, blockWidth, blockHeight
	}
	w, h = blockSize(b)
	return b.X, b.Y, w, h
}

func blockCenter(b *Block) (float32, float32) {
	if b == nil {
		return 0, 0
	}
	w, h := blockSize(b)
	return b.X + w/2, b.Y + h/2
}

// rotateVec rotates a vector clockwise by rot quarter-turns in screen space
// (x right, y down).
func rotateVec(rot int, dx, dy float32) (float32, float32) {
	switch normalizeRotation(rot) {
	case 1:
		return -dy, dx
	case 2:
		return -dx, -dy
	case 3:
		return dy, -dx
	}
	return dx, dy
}

// portLocalPos returns a port's position in the unrotated horizontal card's
// local coordinate system (top-left at 0,0, width blockWidth, height
// blockHeight).
func portLocalPos(def *BlockDef, output bool, portID string) (float32, float32, bool) {
	if def == nil {
		return 0, 0, false
	}
	ports := def.Inputs
	if output {
		ports = def.Outputs
	}
	idx := -1
	for i, p := range ports {
		if p.ID == portID {
			idx = i
			break
		}
	}
	n := len(ports)
	if idx < 0 || n == 0 {
		return 0, 0, false
	}
	var x, y float32
	if output {
		x = blockWidth
	} else {
		x = 0
	}
	switch n {
	case 1:
		y = blockHeight / 2
	case 2:
		if idx == 0 {
			y = blockHeight * 0.36
		} else {
			y = blockHeight * 0.68
		}
	case 3:
		y = blockHeight * float32(0.28+float32(idx)*0.22)
	default:
		y = blockHeight * float32(idx+1) / float32(n+1)
	}
	return x, y, true
}

// portWorldPos maps a port through the block's current rotation.
func portWorldPos(b *Block, def *BlockDef, output bool, portID string) (float32, float32, bool) {
	if b == nil {
		return 0, 0, false
	}
	lx, ly, ok := portLocalPos(def, output, portID)
	if !ok {
		return 0, 0, false
	}
	rot := normalizeRotation(b.Rotation)
	dx, dy := rotateVec(rot, lx-blockWidth/2, ly-blockHeight/2)
	cx, cy := blockCenter(b)
	return cx + dx, cy + dy, true
}

// portWorldDir returns the outward unit-ish direction of a port's edge after
// rotation (used to shape edge curves that leave/enter every side cleanly).
func portWorldDir(b *Block, def *BlockDef, output bool, portID string) (float32, float32, bool) {
	if b == nil {
		return 0, 0, false
	}
	if _, _, ok := portLocalPos(def, output, portID); !ok {
		return 0, 0, false
	}
	dx := float32(-1)
	if output {
		dx = 1
	}
	dx, dy := rotateVec(normalizeRotation(b.Rotation), dx, 0)
	return dx, dy, true
}

// portWorldPosDir combines portWorldPos and portWorldDir for hot paint loops:
// one local-port scan and one rotation computation per edge endpoint.
func portWorldPosDir(b *Block, def *BlockDef, output bool, portID string) (float32, float32, float32, float32, bool) {
	if b == nil {
		return 0, 0, 0, 0, false
	}
	lx, ly, ok := portLocalPos(def, output, portID)
	if !ok {
		return 0, 0, 0, 0, false
	}
	rot := normalizeRotation(b.Rotation)
	dx, dy := rotateVec(rot, lx-blockWidth/2, ly-blockHeight/2)
	cx, cy := blockCenter(b)
	dirX := float32(-1)
	if output {
		dirX = 1
	}
	dirX, dirY := rotateVec(rot, dirX, 0)
	return cx + dx, cy + dy, dirX, dirY, true
}

func (a *App) worldToScreen(wx, wy float32) (float32, float32) {
	return a.panX + wx*a.zoom, a.panY + wy*a.zoom
}

func (a *App) screenToWorld(lx, ly float32) (float32, float32) {
	return (lx - a.panX) / a.zoom, (ly - a.panY) / a.zoom
}

func hitBlockRect(b *Block, wx, wy float32) bool {
	if b == nil {
		return false
	}
	bw, bh := blockSize(b)
	return wx >= b.X && wx <= b.X+bw && wy >= b.Y && wy <= b.Y+bh
}

func (a *App) hitBlockAt(r *Routine, wx, wy float32) *Block {
	if r == nil {
		return nil
	}
	for i := len(r.Blocks) - 1; i >= 0; i-- {
		b := r.Blocks[i]
		if hitBlockRect(b, wx, wy) {
			return b
		}
	}
	return nil
}

func (a *App) hitPortAt(r *Routine, wx, wy float32, output bool) (*Block, *BlockDef, string) {
	if r == nil {
		return nil, nil, ""
	}
	rad := float32(15) / a.zoom
	if rad < 10 {
		rad = 10
	}
	if a.pointerTouch {
		// On touch screens the block body is the drag target; keep the port
		// hotspot compact so pressing near a block edge still moves the block.
		rad = float32(11) / a.zoom
		if rad < 6 {
			rad = 6
		}
	}
	// Prefer the selected block's ports, then reverse draw order.
	check := func(b *Block) (*Block, *BlockDef, string) {
		def := BlockDefByType(b.Type)
		if def == nil {
			return nil, nil, ""
		}
		ports := def.Inputs
		if output {
			ports = def.Outputs
		}
		for _, p := range ports {
			px, py, ok := portWorldPos(b, def, output, p.ID)
			if !ok {
				continue
			}
			dx, dy := wx-px, wy-py
			if dx*dx+dy*dy <= rad*rad {
				return b, def, p.ID
			}
		}
		return nil, nil, ""
	}
	if sb := r.BlockByID(a.selectedBlockID); sb != nil {
		if b, d, p := check(sb); b != nil {
			return b, d, p
		}
	}
	for i := len(r.Blocks) - 1; i >= 0; i-- {
		if b, d, p := check(r.Blocks[i]); b != nil {
			return b, d, p
		}
	}
	return nil, nil, ""
}

func cubicPoint(p0x, p0y, c1x, c1y, c2x, c2y, p1x, p1y, t float32) (float32, float32) {
	u := 1 - t
	tt, uu := t*t, u*u
	uuu, ttt := uu*u, tt*t
	return uuu*p0x + 3*uu*t*c1x + 3*u*tt*c2x + ttt*p1x,
		uuu*p0y + 3*uu*t*c1y + 3*u*tt*c2y + ttt*p1y
}

// edgeBezierPoints shapes a cubic curve from an output port at (x1,y1) with
// outward direction (dx1,dy1) to an input port at (x2,y2) with outward
// direction (dx2,dy2). Working from the port normals keeps curves clean for
// all four card rotations, including backward (right-to-left / upward) flows.
func edgeBezierPoints(x1, y1, dx1, dy1, x2, y2, dx2, dy2 float32) (c1x, c1y, c2x, c2y float32) {
	dist := float32(math.Hypot(float64(x2-x1), float64(y2-y1)))
	// Keep both control points inside the gap (0.45·dist each side leaves a
	// small straight middle). A large minimum offset would make facing ports
	// on adjacent reversed/vertical cards cross over and form a loop.
	off := dist * 0.45
	if off < 16 {
		off = 16
	}
	if off > 165 {
		off = 165
	}
	return x1 + dx1*off, y1 + dy1*off, x2 + dx2*off, y2 + dy2*off
}

func (a *App) hitEdgeAt(r *Routine, wx, wy float32) string {
	if r == nil {
		return ""
	}
	tol := float32(9) / a.zoom
	if tol < 4 {
		tol = 4
	}
	best := ""
	bestDist := tol
	for _, e := range r.Edges {
		fb, tb := r.BlockByID(e.From), r.BlockByID(e.To)
		if fb == nil || tb == nil {
			continue
		}
		fx, fy, ok1 := portWorldPos(fb, BlockDefByType(fb.Type), true, e.FromPort)
		tx, ty, ok2 := portWorldPos(tb, BlockDefByType(tb.Type), false, e.ToPort)
		fdx, fdy, ok3 := portWorldDir(fb, BlockDefByType(fb.Type), true, e.FromPort)
		tdx, tdy, ok4 := portWorldDir(tb, BlockDefByType(tb.Type), false, e.ToPort)
		if !ok1 || !ok2 || !ok3 || !ok4 {
			continue
		}
		c1x, c1y, c2x, c2y := edgeBezierPoints(fx, fy, fdx, fdy, tx, ty, tdx, tdy)
		for i := 0; i <= 24; i++ {
			t := float32(i) / 24
			px, py := cubicPoint(fx, fy, c1x, c1y, c2x, c2y, tx, ty, t)
			d := float32(math.Hypot(float64(wx-px), float64(wy-py)))
			if d < bestDist {
				bestDist = d
				best = e.ID
			}
		}
	}
	return best
}

// segmentHitsRect tests a line segment against an axis-aligned rectangle using
// Liang-Barsky clipping. It treats boundary touch as a hit so thin marquee
// rectangles still capture wires cleanly.
func segmentHitsRect(x1, y1, x2, y2, minX, minY, maxX, maxY float32) bool {
	dx, dy := x2-x1, y2-y1
	t0, t1 := float32(0), float32(1)
	clip := func(p, q float32) bool {
		if p == 0 {
			return q >= 0
		}
		r := q / p
		if p < 0 {
			if r > t1 {
				return false
			}
			if r > t0 {
				t0 = r
			}
		} else {
			if r < t0 {
				return false
			}
			if r < t1 {
				t1 = r
			}
		}
		return true
	}
	return clip(-dx, x1-minX) && clip(dx, maxX-x1) && clip(-dy, y1-minY) && clip(dy, maxY-y1)
}

// edgeCurveHitsRect reports whether any part of an edge's Bezier curve crosses
// the world-space marquee rectangle.
func edgeCurveHitsRect(r *Routine, e Edge, minX, minY, maxX, maxY float32) bool {
	if r == nil {
		return false
	}
	fb, tb := r.BlockByID(e.From), r.BlockByID(e.To)
	if fb == nil || tb == nil {
		return false
	}
	fx, fy, ok1 := portWorldPos(fb, BlockDefByType(fb.Type), true, e.FromPort)
	tx, ty, ok2 := portWorldPos(tb, BlockDefByType(tb.Type), false, e.ToPort)
	fdx, fdy, ok3 := portWorldDir(fb, BlockDefByType(fb.Type), true, e.FromPort)
	tdx, tdy, ok4 := portWorldDir(tb, BlockDefByType(tb.Type), false, e.ToPort)
	if !ok1 || !ok2 || !ok3 || !ok4 {
		return false
	}
	c1x, c1y, c2x, c2y := edgeBezierPoints(fx, fy, fdx, fdy, tx, ty, tdx, tdy)
	prevX, prevY := fx, fy
	const steps = 32
	for i := 1; i <= steps; i++ {
		t := float32(i) / steps
		px, py := cubicPoint(fx, fy, c1x, c1y, c2x, c2y, tx, ty, t)
		if segmentHitsRect(prevX, prevY, px, py, minX, minY, maxX, maxY) {
			return true
		}
		prevX, prevY = px, py
	}
	return false
}

func fitRunes(s string, max int) string {
	if max <= 0 {
		return ""
	}
	if len(s) <= max {
		return s
	}
	n := 0
	cut := 0
	for i := range s {
		if n == max-1 {
			cut = i
		}
		if n == max {
			if max <= 1 {
				return s[:i]
			}
			return s[:cut] + "…"
		}
		n++
	}
	return s
}

func runeApproxWidth(r rune) float32 {
	switch {
	case r == ' ':
		return 0.34
	case r < 128:
		return 0.58
	default:
		return 1.0
	}
}

func fitRunesWidth(s string, maxW, fontSize float32) string {
	if s == "" || fontSize <= 0 {
		return s
	}
	maxEm := maxW / fontSize
	ellipsisEm := float32(1.0)
	var w float32
	cut := 0
	for i, r := range s {
		rw := runeApproxWidth(r)
		if w+rw <= maxEm {
			if w+rw+ellipsisEm <= maxEm {
				cut = i + utf8.RuneLen(r)
			}
			w += rw
			continue
		}
		if cut == 0 {
			return "…"
		}
		return s[:cut] + "…"
	}
	return s
}

// approxTextWidth estimates rendered width: CJK glyphs are square, Latin and
// digits about 0.58em, spaces/punctuation narrower. Good enough to keep card
// titles and summaries from colliding with the type badge.
func approxTextWidth(s string, fontSize float32) float32 {
	var w float32
	for _, r := range s {
		w += runeApproxWidth(r)
	}
	return w * fontSize
}

func mod32(x, m float32) float32 {
	if m <= 0 {
		return 0
	}
	v := float32(math.Mod(float64(x), float64(m)))
	if v < 0 {
		v += m
	}
	return v
}

// drawCanvas paints the entire block canvas using world→screen coordinates.
func (a *App) drawCanvas(p *ui.Painter, r ui.Rect, pal palette) {
	if r.W <= 1 || r.H <= 1 {
		return
	}
	if r.W != a.canvasW || r.H != a.canvasH {
		a.canvasW, a.canvasH = r.W, r.H
	}
	a.canvasWinX, a.canvasWinY = r.X, r.Y
	if a.pendingFit {
		a.computeFit(r.W, r.H)
	}
	route := a.currentRoutine()
	z := a.zoom
	if z < 0.1 {
		z = 0.1
	}

	// Background fill uses the window rect; everything else is drawn in local
	// canvas coordinates translated to the element's window position.
	p.Fill(r, pal.CanvasBg, 0)
	// In a Draw callback the painter is still in window coordinates (the same
	// space as r and p.Fill(r)); only the following Transform switches to local
	// canvas coordinates. Clip to the canvas element's window rect so nothing
	// leaks over the header, sidebars or status bar.
	p.Clip(ui.Rect{X: r.X, Y: r.Y, W: r.W, H: r.H}, 0, func() {
		p.Transform(ui.Translation(r.X, r.Y), 0, 0, func() {
			a.drawCanvasLocal(p, r.W, r.H, pal, route, z)
		})
	})
}

func (a *App) drawCanvasLocal(p *ui.Painter, w, h float32, pal palette, route *Routine, z float32) {
	// Grid.
	stepWorld := float32(40)
	step := stepWorld * z
	for step < 20 {
		stepWorld *= 2
		step = stepWorld * z
	}
	gridCol := pal.CanvasGrid
	startX := mod32(a.panX, step)
	for x := startX; x < w; x += step {
		p.Line(x, 0, x, h, 1, gridCol)
	}
	startY := mod32(a.panY, step)
	for y := startY; y < h; y += step {
		p.Line(0, y, w, y, 1, gridCol)
	}

	if route == nil {
		return
	}

	// Reuse an O(1) block lookup map on App instead of O(N) scanning
	// route.Blocks twice per edge or allocating a fresh map every frame.
	var blockByID map[string]*Block
	if len(route.Edges) > 0 || len(route.Blocks) > 8 {
		nBlocks, nEdges := len(route.Blocks), len(route.Edges)
		if a.canvasBlockMap == nil ||
			a.canvasBlockMapProj != a.proj ||
			a.canvasBlockMapRoute != route ||
			a.canvasBlockMapRev != a.projectRev ||
			a.canvasBlockMapBlocks != nBlocks ||
			a.canvasBlockMapEdges != nEdges {
			if a.canvasBlockMap == nil {
				a.canvasBlockMap = make(map[string]*Block, nBlocks)
			} else {
				clear(a.canvasBlockMap)
			}
			for _, b := range route.Blocks {
				if b != nil {
					a.canvasBlockMap[b.ID] = b
				}
			}
			a.canvasBlockMapProj = a.proj
			a.canvasBlockMapRoute = route
			a.canvasBlockMapRev = a.projectRev
			a.canvasBlockMapBlocks = nBlocks
			a.canvasBlockMapEdges = nEdges
		}
		blockByID = a.canvasBlockMap
	}
	lookupBlock := func(id string) *Block {
		if blockByID != nil {
			return blockByID[id]
		}
		return route.BlockByID(id)
	}

	// World-space viewport bounds with generous margin for fast edge culling.
	viewMinWX, viewMinWY := a.screenToWorld(-120, -120)
	viewMaxWX, viewMaxWY := a.screenToWorld(w+120, h+120)
	edgePadW := float32(blockWidth + 120)
	// Level-of-detail thresholds when zoomed far out over large graphs.
	// computeFit clamps huge canvases to z = 0.30, so <= 0.35 catches fit-all view.
	lodCompactText := z <= 0.36
	lodSkipFooter := z <= 0.48
	// On a dense routine (hundreds of visible cards) stay in compact mode a
	// little longer while zooming and skip per-card captions when they would
	// be drawn at a dozen pixels or less. Text shaping dominates frame time at
	// this density, and unreadable 7–9px captions only add visual noise.
	denseLabelLOD := a.proj != nil && len(route.Blocks) > 320 && z <= 0.46
	if denseLabelLOD {
		lodCompactText = true
		lodSkipFooter = true
	}
	lodSimpleEdges := z <= 0.36 || (denseLabelLOD && len(route.Edges) > 220)
	lodSkipPorts := z <= 0.32 || denseLabelLOD
	// While the user is actively panning, dragging, pinching or box-selecting,
	// draw only titles/icons and skip secondary text and port labels. The full
	// card detail returns as soon as the gesture ends, keeping drag frames light
	// even on large graphs or software rendering.
	lodSkipDetails := a.canvasFastInteraction()
	// Large projects keep titles, summaries and footers, but skip the dozens
	// of tiny per-port labels on every card unless the card is selected. Those
	// labels dominate glyph resolution cost while carrying little information
	// at normal zoom on a dense graph.
	denseProject := a.proj != nil && a.proj.TotalBlocks() > 180

	// Batch same-colour edges/arrowheads into a few reusable paths. In a dense
	// graph this turns thousands of paint elements into at most a handful,
	// cutting layout/diff/commit time while keeping every wire and arrowhead.
	ewNormal := float32(2.2) * z
	if ewNormal < 1.4 {
		ewNormal = 1.4
	}
	ewSelected := float32(3.2) * z
	if ewSelected < 2.2 {
		ewSelected = 2.2
	}
	mutedEdgeCol := alphaColor(pal.Edge, 0.72)
	batchNormal := &a.canvasEdgeBatchNormal
	batchMuted := &a.canvasEdgeBatchMuted
	batchSelected := &a.canvasEdgeBatchSelected
	headNormal := &a.canvasEdgeHeadNormal
	headMuted := &a.canvasEdgeHeadMuted
	headSelected := &a.canvasEdgeHeadSelected
	batchNormal.Reset()
	batchMuted.Reset()
	batchSelected.Reset()
	headNormal.Reset()
	headMuted.Reset()
	headSelected.Reset()
	var hasNormal, hasMuted, hasSelected, hasNormalHead, hasMutedHead, hasSelectedHead bool

	aw := float32(9) * z
	if aw < 5 {
		aw = 5
	}
	ah := aw * 0.55
	addEdgeHead := func(head *ui.Path, x2, y2, c2x, c2y float32) {
		ux, uy := x2-c2x, y2-c2y
		ulen := float32(math.Sqrt(float64(ux*ux + uy*uy)))
		if ulen < 0.001 {
			ux, uy, ulen = 1, 0, 1
		}
		ux, uy = ux/ulen, uy/ulen
		tipX, tipY := x2-ux*aw*0.22, y2-uy*aw*0.22
		baseX, baseY := tipX-ux*aw, tipY-uy*aw
		px, py := -uy, ux
		head.MoveTo(tipX, tipY)
		head.LineTo(baseX+px*ah, baseY+py*ah)
		head.LineTo(baseX-px*ah, baseY-py*ah)
		head.Close()
	}

	// Edges (drawn beneath blocks).
	for _, e := range route.Edges {
		fb, tb := lookupBlock(e.From), lookupBlock(e.To)
		if fb == nil || tb == nil {
			continue
		}
		// Fast world-space AABB cull before port/Bezier math.
		if (fb.X+edgePadW < viewMinWX && tb.X+edgePadW < viewMinWX) ||
			(fb.X-edgePadW > viewMaxWX && tb.X-edgePadW > viewMaxWX) ||
			(fb.Y+edgePadW < viewMinWY && tb.Y+edgePadW < viewMinWY) ||
			(fb.Y-edgePadW > viewMaxWY && tb.Y-edgePadW > viewMaxWY) {
			continue
		}
		selectedEdge := e.ID == a.selectedEdgeID || a.isEdgeSelected(e.ID)
		mutedEdge := !selectedEdge && (e.FromPort == "exit" || e.FromPort == "false")
		var batch *ui.Path
		switch {
		case selectedEdge:
			batch = batchSelected
		case mutedEdge:
			batch = batchMuted
		default:
			batch = batchNormal
		}
		if lodSimpleEdges {
			// When zoomed far out, draw a direct line between block centers to
			// avoid flattening hundreds of tiny Bezier curves & arrowheads.
			fcx, fcy := blockCenter(fb)
			tcx, tcy := blockCenter(tb)
			x1, y1 := a.worldToScreen(fcx, fcy)
			x2, y2 := a.worldToScreen(tcx, tcy)
			if max(x1, x2) < -40 || min(x1, x2) > w+40 || max(y1, y2) < -40 || min(y1, y2) > h+40 {
				continue
			}
			batch.MoveTo(x1, y1)
			batch.LineTo(x2, y2)
			switch batch {
			case batchSelected:
				hasSelected = true
			case batchMuted:
				hasMuted = true
			default:
				hasNormal = true
			}
			continue
		}
		fdef, tdef := BlockDefByType(fb.Type), BlockDefByType(tb.Type)
		fx, fy, fdx, fdy, ok1 := portWorldPosDir(fb, fdef, true, e.FromPort)
		tx, ty, tdx, tdy, ok2 := portWorldPosDir(tb, tdef, false, e.ToPort)
		if !ok1 || !ok2 {
			continue
		}
		x1, y1 := a.worldToScreen(fx, fy)
		x2, y2 := a.worldToScreen(tx, ty)
		c1x, c1y, c2x, c2y := edgeBezierPoints(x1, y1, fdx, fdy, x2, y2, tdx, tdy)
		// Virtual canvas: skip edges whose Bezier bounding box is completely
		// outside the viewport.
		minX := min(x1, x2, c1x, c2x)
		maxX := max(x1, x2, c1x, c2x)
		minY := min(y1, y2, c1y, c2y)
		maxY := max(y1, y2, c1y, c2y)
		if maxX < -40 || minX > w+40 || maxY < -40 || minY > h+40 {
			continue
		}
		batch.MoveTo(x1, y1)
		batch.CubeTo(c1x, c1y, c2x, c2y, x2, y2)
		// Arrowhead at the target input, oriented along the curve's final
		// tangent so it points into the port from any of the four sides.
		switch batch {
		case batchSelected:
			hasSelected = true
			addEdgeHead(headSelected, x2, y2, c2x, c2y)
			hasSelectedHead = true
		case batchMuted:
			hasMuted = true
			addEdgeHead(headMuted, x2, y2, c2x, c2y)
			hasMutedHead = true
		default:
			hasNormal = true
			addEdgeHead(headNormal, x2, y2, c2x, c2y)
			hasNormalHead = true
		}
	}
	if hasNormal {
		p.StrokePath(batchNormal, ewNormal, pal.Edge)
	}
	if hasMuted {
		p.StrokePath(batchMuted, ewNormal, mutedEdgeCol)
	}
	if hasNormalHead {
		p.FillPath(headNormal, pal.Edge)
	}
	if hasMutedHead {
		p.FillPath(headMuted, mutedEdgeCol)
	}
	if hasSelected {
		p.StrokePath(batchSelected, ewSelected, pal.EdgeSelected)
	}
	if hasSelectedHead {
		p.FillPath(headSelected, pal.EdgeSelected)
	}

	// Linking preview.
	if a.linkFromID != "" {
		fb := route.BlockByID(a.linkFromID)
		if fb != nil {
			anchorOutput := a.linkAnchorOutput
			sx, sy, ok := portWorldPos(fb, BlockDefByType(fb.Type), anchorOutput, a.linkFromPort)
			if ok {
				dx, dy, _ := portWorldDir(fb, BlockDefByType(fb.Type), anchorOutput, a.linkFromPort)
				x1, y1 := a.worldToScreen(sx, sy)
				x2, y2 := a.worldToScreen(a.linkMouseX, a.linkMouseY)
				var path ui.Path
				var tipX, tipY float32
				if anchorOutput {
					c1x, c1y, c2x, c2y := edgeBezierPoints(x1, y1, dx, dy, x2, y2, -dx, -dy)
					path.MoveTo(x1, y1)
					path.CubeTo(c1x, c1y, c2x, c2y, x2, y2)
					tipX, tipY = x2, y2
				} else {
					c1x, c1y, c2x, c2y := edgeBezierPoints(x2, y2, -dx, -dy, x1, y1, dx, dy)
					path.MoveTo(x2, y2)
					path.CubeTo(c1x, c1y, c2x, c2y, x1, y1)
					tipX, tipY = x2, y2
				}
				path.Dash(0, 9*z+2, 6*z+1)
				p.StrokePath(&path, 2.2*z, pal.Accent)
				var dot ui.Path
				dot.Circle(tipX, tipY, 4.5*z)
				p.FillPath(&dot, pal.Accent)
			}
		}
	}

	// Blocks.
	drawBlock := func(b *Block) {
		// Viewport-cull before touching the visual cache: large routines can
		// hold thousands of blocks off screen, and culling here keeps a pan or
		// wheel frame proportional to what is actually visible.
		rot := normalizeRotation(b.Rotation)
		bw, bh := blockSizeForRotation(rot)
		screenX, screenY := a.worldToScreen(b.X, b.Y)
		bwZ, bhZ := bw*z, bh*z
		if screenX+bwZ < -40 || screenY+bhZ < -40 || screenX > w+40 || screenY > h+40 {
			return
		}
		style := a.canvasStyleForBlock(b, pal)
		if style == nil || style.def == nil {
			return
		}
		def := style.def
		selected := a.isBlockSelected(b.ID)
		muted := b.Disabled
		blockCol := style.color
		if muted {
			blockCol = alphaColor(blockCol, 0.42)
		}
		blockIcon := style.icon
		// The card shell (background, accent strip, ports) rotates with its
		// orientation, while all text is drawn afterwards in screen space so
		// it always stays upright and readable at every rotation.
		centerX, centerY := screenX+bwZ/2, screenY+bhZ/2
		sw, sh := blockWidth*z, blockHeight*z
		// At dense-graph overview zoom, unselected cards collapse to a single
		// softly category-tinted tile. One fill instead of background + border +
		// accent strip + ports + label keeps the whole graph readable while
		// cutting the paint list by ~5×; the selected card keeps full detail.
		miniCard := denseLabelLOD && !selected && sw < 86

		drawShell := func() {
			sx, sy := centerX-sw/2, centerY-sh/2
			radius := float32(11) * z
			if radius < 4 {
				radius = 4
			}
			card := ui.Rect{X: sx, Y: sy, W: sw, H: sh}
			if miniCard {
				bg := canvasMiniCardFill(pal.Surface, blockCol)
				if muted {
					bg = alphaColor(bg, 0.55)
				}
				p.Fill(card, bg, radius)
				return
			}
			bg := pal.Surface
			if pal.Dark {
				bg = ui.Hex("#171d1b")
			}
			if selected {
				bg = pal.Surface3
			}
			if muted {
				bg = alphaColor(bg, 0.58)
			}
			p.Fill(card, bg, radius)
			borderCol := pal.BorderStrong
			borderW := float32(1.2)
			if selected {
				borderCol = pal.Accent
				borderW = 2
			}
			if muted {
				borderCol = pal.Warn
				borderW = 1.4
			}
			p.Stroke(card, borderCol, radius, borderW)

			// Category accent strip on the leading edge.
			stripW := float32(4.5) * z
			if stripW < 2.5 {
				stripW = 2.5
			}
			p.Fill(ui.Rect{X: sx, Y: sy + 8*z, W: stripW, H: sh - 16*z}, blockCol, stripW/2)

			// Ports are drawn with SDF rounded rects (radius = pr) instead of
			// Bezier Path.Circle flattening: visually identical circles with
			// zero path tessellation cost.
			if !lodSkipPorts {
				drawPortDots := func(output bool) {
					ports := def.Inputs
					if output {
						ports = def.Outputs
					}
					for _, port := range ports {
						lx, ly, ok := portLocalPos(def, output, port.ID)
						if !ok {
							continue
						}
						psx, psy := sx+lx*z, sy+ly*z
						hot := false
						if output == !a.linkAnchorOutput && a.linkFromID != "" && a.linkHoverID == b.ID && a.linkHoverPort == port.ID {
							hot = true
						}
						pr := float32(5.2) * z
						if pr < 3 {
							pr = 3
						}
						fill := pal.CanvasBg
						stroke := pal.Edge
						if selected {
							stroke = pal.Accent
						}
						if hot {
							fill = pal.Accent
							stroke = pal.Accent
							pr *= 1.35
						}
						prRect := ui.Rect{X: psx - pr, Y: psy - pr, W: pr * 2, H: pr * 2}
						p.Fill(prRect, fill, pr)
						p.Stroke(prRect, stroke, pr, 1.8*z+0.4)
					}
				}
				drawPortDots(false)
				drawPortDots(true)
			}
		}

		drawUprightText := func() {
			// In dense overview mode non-selected cards show no text at all, so
			// skip the cached label/summary computation for them entirely.
			if denseLabelLOD && !selected {
				return
			}
			ct := a.canvasTextForBlock(b, pal)
			if ct == nil {
				return
			}
			if lodCompactText {
				// Birds-eye zoom: draw only a compact title if the card is wide
				// enough to fit readable text; smaller tiles stay crisp solid cards.
				if sw < 76 {
					return
				}
				if denseLabelLOD && !selected {
					return
				}
				sx, sy := centerX-sw/2, centerY-sh/2
				title := ct.title
				titleSize := float32(14.5) * z
				if titleSize < 7.5 {
					titleSize = 7.5
				}
				title = fitRunesWidth(title, sw-10, titleSize)
				titleCol := pal.Text
				if muted {
					titleCol = pal.Text3
				}
				p.Text(sx+6, sy+max(float32(2), (sh-titleSize)/2-1), title, titleSize, titleCol)
				return
			}
			title := ct.title
			typeText := ct.typeText
			summary := ct.summary
			footer := ""
			if !lodSkipFooter && !lodSkipDetails {
				footer = ct.footer
			}
			if muted {
				typeText = "已禁用"
				if rot%2 != 0 && !lodSkipFooter {
					footer = "已禁用 · 跳过生成"
				}
			}

			// Upright labels for multi-port blocks; positions are mapped
			// through the same rotation used by hit-testing.
			drawPortLabels := func(output bool) {
				if lodSkipDetails || (denseProject && !selected) {
					return
				}
				ports := def.Inputs
				if output {
					ports = def.Outputs
				}
				if len(ports) <= 1 {
					return
				}
				fs := float32(8.8) * z
				if fs < 6 {
					return
				}
				for _, port := range ports {
					if port.Name == "" {
						continue
					}
					lx, ly, ok := portLocalPos(def, output, port.ID)
					if !ok {
						continue
					}
					dx, dy := rotateVec(rot, lx-blockWidth/2, ly-blockHeight/2)
					px, py := centerX+dx*z, centerY+dy*z
					lw := approxTextWidth(port.Name, fs)
					var tx, ty float32
					if rot%2 == 0 {
						if output {
							tx = px - 10*z - lw
						} else {
							tx = px + 10*z
						}
						ty = py - fs*0.55
					} else {
						tx = px + 8*z
						ty = py - fs - 3*z
						if py > centerY {
							ty = py + 4*z
						}
						// Keep the label inside the card's horizontal band.
						minX, maxX := centerX-sh/2+2*z, centerX+sh/2-2*z
						if tx+lw > maxX {
							tx = px - 8*z - lw
						}
						if tx < minX {
							tx = minX
						}
					}
					p.Text(tx, ty, port.Name, fs, pal.Text3)
				}
			}

			if rot%2 == 0 {
				// Horizontal card (head left or head right): lay out text in the
				// card rectangle without rotating it.
				sx, sy := centerX-sw/2, centerY-sh/2
				titleSize := float32(14.5) * z
				if titleSize < 7.5 {
					titleSize = 7.5
				}
				typeSize := float32(10.2) * z
				if typeSize < 6.5 {
					typeSize = 6.5
				}
				// Remix Icon tile on the leading edge; the title starts after it
				// so the glyph never collides with Chinese labels at any zoom.
				iconTile := float32(22) * z
				if iconTile < 12 {
					iconTile = 12
				}
				iconX := sx + 13*z
				iconY := sy + 11*z
				p.Fill(ui.Rect{X: iconX, Y: iconY, W: iconTile, H: iconTile}, alphaColor(blockCol, 0.16), 6*z)
				inner := iconTile * 0.68
				p.Icon(blockIcon, ui.Rect{X: iconX + (iconTile-inner)/2, Y: iconY + (iconTile-inner)/2, W: inner, H: inner}, blockCol)
				titleX := iconX + iconTile + 7*z
				typeW := approxTextWidth(typeText, typeSize)
				titleAreaW := (sx + sw - 12*z) - titleX
				showType := !lodSkipDetails && sw > 140*z && titleAreaW-typeW-9*z > 64*z
				titleMaxW := titleAreaW
				if showType {
					titleMaxW -= typeW + 9*z
				}
				if titleMaxW < 24*z {
					titleMaxW = 24 * z
				}
				title = fitRunesWidth(title, titleMaxW, titleSize)
				titleCol := pal.Text
				if muted {
					titleCol = pal.Text3
				}
				p.Text(titleX, sy+12*z, title, titleSize, titleCol)
				if showType {
					typeCol := pal.Text4
					if muted {
						typeCol = pal.Warn
					}
					p.Text(sx+sw-typeW-12*z, sy+17*z, typeText, typeSize, typeCol)
				}
				sumSize := float32(11.2) * z
				if sumSize < 7 {
					sumSize = 7
				}
				if !lodSkipDetails {
					summary = fitRunesWidth(summary, sw-28*z, sumSize)
					sumCol := pal.Text3
					if muted {
						sumCol = pal.Text4
					}
					p.Text(sx+15*z, sy+43*z, summary, sumSize, sumCol)
				}
				if footer != "" {
					fSize := float32(9.8) * z
					if fSize >= 6.8 {
						p.Text(sx+15*z, sy+sh-21*z, fitRunesWidth(footer, sw-28*z, fSize), fSize, pal.Text4)
					}
				}
				drawPortLabels(false)
				drawPortLabels(true)
				return
			}

			// Vertical card (head top / head bottom): the card is only
			// blockHeight wide, so stack upright lines centred in that column.
			cardW := sh
			maxW := cardW - 12*z
			if maxW < 24 {
				maxW = 24
			}
			titleSize := float32(12.4) * z
			if titleSize < 7.5 {
				titleSize = 7.5
			}
			sumSize := float32(9.6) * z
			if sumSize < 7 {
				sumSize = 7
			}
			iconTile := float32(20) * z
			if iconTile < 12 {
				iconTile = 12
			}
			iconX := centerX - iconTile/2
			iconY := centerY - 45*z
			p.Fill(ui.Rect{X: iconX, Y: iconY, W: iconTile, H: iconTile}, alphaColor(blockCol, 0.16), 6*z)
			inner := iconTile * 0.68
			p.Icon(blockIcon, ui.Rect{X: iconX + (iconTile-inner)/2, Y: iconY + (iconTile-inner)/2, W: inner, H: inner}, blockCol)
			centerLine := func(text string, y, fontSize float32, color ui.Color) {
				if text == "" {
					return
				}
				fit := fitRunesWidth(text, maxW, fontSize)
				tw := approxTextWidth(fit, fontSize)
				p.Text(centerX-tw/2, y, fit, fontSize, color)
			}
			vTitleCol := pal.Text
			vSummaryCol := pal.Text3
			if muted {
				vTitleCol = pal.Text3
				vSummaryCol = pal.Text4
			}
			centerLine(title, centerY-20*z, titleSize, vTitleCol)
			if !lodSkipDetails {
				centerLine(summary, centerY+5*z, sumSize, vSummaryCol)
			}
			if footer != "" {
				fSize := float32(8.8) * z
				if fSize < 6.8 {
					fSize = 6.8
				}
				footerCol := pal.Text4
				if muted {
					footerCol = pal.Warn
				}
				centerLine(footer, centerY+26*z, fSize, footerCol)
			}
			drawPortLabels(false)
			drawPortLabels(true)
		}

		if rot == 0 {
			drawShell()
		} else {
			p.Transform(ui.Rotation(float32(rot*90)), centerX, centerY, drawShell)
		}
		drawUprightText()
	}

	var selectedBlocks []*Block
	for _, b := range route.Blocks {
		if a.isBlockSelected(b.ID) {
			if b.ID != a.selectedBlockID {
				selectedBlocks = append(selectedBlocks, b)
			}
			continue
		}
		drawBlock(b)
	}
	for _, b := range selectedBlocks {
		drawBlock(b)
	}
	if sb := lookupBlock(a.selectedBlockID); sb != nil {
		drawBlock(sb)
	}

	// Marquee selection rectangle (world → screen).
	if a.marqueeActive {
		minX, maxX := a.marqueeStartWX, a.marqueeCurWX
		if minX > maxX {
			minX, maxX = maxX, minX
		}
		minY, maxY := a.marqueeStartWY, a.marqueeCurWY
		if minY > maxY {
			minY, maxY = maxY, minY
		}
		sx1, sy1 := a.worldToScreen(minX, minY)
		sx2, sy2 := a.worldToScreen(maxX, maxY)
		mr := ui.Rect{X: sx1, Y: sy1, W: sx2 - sx1, H: sy2 - sy1}
		if mr.W < 1 {
			mr.W = 1
		}
		if mr.H < 1 {
			mr.H = 1
		}
		p.Fill(mr, alphaColor(pal.Accent, 0.12), 2)
		p.Stroke(mr, pal.Accent, 2, 1.3)
	}

	if canvasMinimapShown(w, h, route) {
		a.drawCanvasMinimapWithIndex(p, w, h, pal, route, blockByID)
	}

	// Empty-state guidance: four short numbered steps a first-time user can
	// follow without knowing the canvas gestures in advance.
	if len(route.Blocks) == 0 {
		cx := w / 2
		if a.isSimpleMode() {
			cy := h/2 - 30
			box := ui.Rect{X: cx - 220, Y: cy - 60, W: 440, H: 130}
			p.Fill(box, alphaColor(pal.Surface, 0.78), 16)
			p.Stroke(box, pal.Border, 16, 1)
			p.Icon(remixIcon("layout-grid-line"), ui.Rect{X: cx - 15, Y: cy - 48, W: 30, H: 30}, alphaColor(pal.Accent, 0.85))
			title := "把左边的积木拖到这里"
			p.Text(cx-approxTextW(title, 18)/2, cy-12, title, 18, pal.Text)
			hint := "不会写？点右下角 AI 一句话生成"
			p.Text(cx-approxTextW(hint, 12)/2, cy+26, hint, 12, pal.Text3)
		} else {
			cy := h/2 - 40
			box := ui.Rect{X: cx - 250, Y: cy - 76, W: 500, H: 220}
			p.Fill(box, alphaColor(pal.Surface, 0.78), 16)
			p.Stroke(box, pal.Border, 16, 1)
			p.Icon(remixIcon("layout-grid-line"), ui.Rect{X: cx - 17, Y: cy - 68, W: 34, H: 34}, alphaColor(pal.Accent, 0.85))
			title := "空画布 · 4 步开始"
			p.Text(cx-approxTextW(title, 20)/2, cy-24, title, 20, pal.Text)
			steps := []string{
				"① 从左侧拖入积木，或点右下角 AI 一句话生成",
				"② 点击一个端点，再点另一个端点，即可连线",
				"③ 点选积木后，在右侧面板修改参数",
				"④ 点顶部「编译」检查，再点「导出」生成工程",
			}
			for i, line := range steps {
				ly := cy + 16 + float32(i)*25
				p.Text(cx-approxTextW(line, 12.5)/2, ly, line, 12.5, pal.Text2)
			}
			ctrl := "滚轮平移 · Ctrl+滚轮缩放 · 空格旋转 90°"
			p.Text(cx-approxTextW(ctrl, 10.8)/2, cy+120, ctrl, 10.8, pal.Text3)
		}
	}

	// Drop target hint while dragging a palette item over the canvas.
	if a.paletteDrag != nil && a.paletteDrag.Moved {
		hint := "松开鼠标，把「" + a.paletteDrag.Label + "」放到画布"
		p.Fill(ui.Rect{X: 14, Y: 12, W: 320, H: 32}, pal.AccentSoft, 8)
		p.Stroke(ui.Rect{X: 14, Y: 12, W: 320, H: 32}, pal.Accent, 8, 1)
		p.Icon(remixIcon("add-line"), ui.Rect{X: 23, Y: 19, W: 18, H: 18}, pal.Accent)
		p.Text(47, 20, hint, 11.5, pal.Accent)
	}
}

func blockFooter(b *Block) string {
	if b == nil {
		return ""
	}
	switch b.Type {
	case "module.init":
		if m := ModuleByName(b.Params["module"]); m != nil {
			freq := moduleFreqForDisplay(b, m)
			if m.Interface == "SPI" {
				return "CS " + b.Params["cs"] + " · IRQ " + b.Params["irq"] + " · SPI " + b.Params["spi"] + " · " + freq
			}
			return m.Interface + " " + b.Params["uart"] + " · " + freq
		}
	case "module.send", "module.recv", "module.command", "module.sleep", "module.deep_sleep", "module.wake", "uwb.range":
		if m := ModuleByName(b.Params["module"]); m != nil {
			return m.Name + " · " + m.CategoryName
		}
	case "lora.config", "lora.start_receive", "lora.sleep", "lora.read_signal", "lora.cad",
		"lorawan.config", "lorawan.join", "lorawan.send", "lorawan.recv",
		"module.on_receive", "module.on_irq":
		if m := ModuleByName(b.Params["module"]); m != nil {
			return m.Name + " · " + m.CategoryName + " · " + m.Interface
		}
	case "uart.rx_isr", "at.command", "at.wifi_join", "at.tcp_connect", "at.tcp_send", "at.mqtt_publish", "at.on_urc",
		"at.http_request", "at.http_poll":
		return "UART " + b.Params["instance"]
	case "component.init", "component.read", "component.write", "component.on_irq", "component.sleep", "component.deep_sleep", "component.wake":
		if c := ComponentByID(b.Params["component"]); c != nil {
			return c.Interface + " · " + c.ID
		}
	case "gpio.init", "gpio.write", "gpio.toggle", "gpio.read":
		return "引脚 " + b.Params["pin"]
	case "uart.init", "uart.send", "uart.recv", "i2c.init", "i2c.write", "i2c.read", "spi.init", "spi.transfer":
		return "实例 " + b.Params["instance"]
	case "oled.show":
		if oledShowIsMultiline(b) {
			return "多行 · 起始第 " + b.Params["line"] + " 行 · " + b.Params["font"]
		}
	case "oled.font_ascii":
		return "全部 ASCII · 95 字符"
	case "oled.font_chars":
		return "仅导入: " + truncateText(strings.TrimSpace(b.Params["chars"]), 18)
	case "oled.font_pixel":
		ch := strings.TrimSpace(b.Params["char"])
		if ch == "" {
			ch = "★"
		}
		return "像素画字 " + ch + " · " + firstNonEmpty(strings.TrimSpace(b.Params["size"]), "16x16")
	case "call.routine":
		return "子程序调用"
	case "code.function":
		return b.Params["source"]
	case "flow.loop", "flow.if":
		return "条件: " + truncateText(b.Params["condition"], 22)
	}
	if def := BlockDefByType(b.Type); def != nil {
		return def.Category
	}
	return ""
}

// beginBlockDrag prepares a single- or multi-block drag from the current
// pointer position.
func (a *App) beginBlockDrag(route *Routine, b *Block, wx, wy, sx, sy float32) {
	a.dragBlockID = b.ID
	a.dragOffsetX = wx - b.X
	a.dragOffsetY = wy - b.Y
	a.dragStartMX = sx
	a.dragStartMY = sy
	a.dragMoved = false
	a.dragOrigins = map[string][2]float32{}
	set := a.selectedBlockSet()
	if len(set) == 0 || !set[b.ID] {
		set = map[string]bool{b.ID: true}
	}
	for _, blk := range route.Blocks {
		if set[blk.ID] {
			a.dragOrigins[blk.ID] = [2]float32{blk.X, blk.Y}
		}
	}
	e := a.currentEntry()
	a.dragUndo = &e
}

func clampBlockCoord(v float32) float32 {
	if v < -4000 {
		return -4000
	}
	if v > 20000 {
		return 20000
	}
	return v
}

func (a *App) clearLinkState() {
	a.linkFromID = ""
	a.linkFromPort = ""
	a.linkAnchorOutput = false
	a.linkClickArmed = false
	a.linkMoved = false
	a.linkHoverID = ""
	a.linkHoverPort = ""
}

func (a *App) beginLinkAnchor(id, port string, output bool, wx, wy, sx, sy float32) {
	a.linkFromID = id
	a.linkFromPort = port
	a.linkAnchorOutput = output
	a.linkClickArmed = false
	a.linkMoved = false
	a.linkPressX = sx
	a.linkPressY = sy
	a.linkMouseX = wx
	a.linkMouseY = wy
	a.linkHoverID = ""
	a.linkHoverPort = ""
	a.selectedEdgeID = ""
	a.selectedEdgeIDs = map[string]bool{}
}

func (a *App) updateLinkHover(route *Routine, wx, wy float32) {
	if route == nil || a.linkFromID == "" {
		return
	}
	// Dragging/clicking from an output looks for an input port and vice versa.
	if b, _, port := a.hitPortAt(route, wx, wy, !a.linkAnchorOutput); b != nil && b.ID != a.linkFromID {
		a.linkHoverID = b.ID
		a.linkHoverPort = port
	} else {
		a.linkHoverID = ""
		a.linkHoverPort = ""
	}
}

func (a *App) completeLink(route *Routine, fromID, fromPort, toID, toPort string) bool {
	if route == nil || fromID == "" || toID == "" {
		return false
	}
	if fromID == toID {
		a.status = "不能把代码块连接到自身"
		return false
	}
	for _, e := range route.Edges {
		if e.From == fromID && e.FromPort == fromPort && e.To == toID && e.ToPort == toPort {
			a.status = "这两个端口已经连接"
			return false
		}
	}
	fb, tb := route.BlockByID(fromID), route.BlockByID(toID)
	if fb == nil || tb == nil {
		return false
	}
	a.pushUndo()
	if edge := a.proj.AddEdge(route, fromID, fromPort, toID, toPort); edge != nil {
		a.status = "已连接：" + BlockLabel(fb, a.proj) + " → " + BlockLabel(tb, a.proj)
		a.selectedEdgeID = edge.ID
		a.selectedEdgeIDs = map[string]bool{edge.ID: true}
		a.selectedBlockID = ""
		a.selectedBlockIDs = map[string]bool{}
		a.editSessionActive = false
		return true
	}
	a.undo = a.undo[:len(a.undo)-1]
	return false
}

// canvasInput handles all canvas pointer / wheel / zoom gestures continuously.
func (a *App) canvasInput(ev ui.InputEvent) bool {
	a.pointerTouch = ev.Pointer == ui.PointerTouch
	if ev.Pointer == ui.PointerTouch && (a.pinchActive || a.pinchLatch) {
		// A pinch owns the touch gesture: swallow the individual fingers'
		// pointer events so they cannot drag blocks, pan or click through.
		return true
	}
	route := a.currentRoutine()
	if route == nil {
		return false
	}
	wx, wy := a.screenToWorld(ev.X, ev.Y)
	if ev.Kind == ui.InputPointerDown && ev.Button == 0 && a.canvasMinimapHit(ev.X, ev.Y) {
		a.canvasMinimapBeginDrag(ev.X, ev.Y)
		return true
	}
	if a.minimapDrag {
		switch ev.Kind {
		case ui.InputPointerMove:
			a.canvasMinimapDragTo(ev.X, ev.Y)
			return true
		case ui.InputPointerUp:
			a.canvasMinimapEndDrag()
			return true
		}
	}
	switch ev.Kind {
	case ui.InputPointerDown:
		if ev.Button == 1 {
			// 右键：先命中并选中光标下的代码块 / 连线，再让 mygo 弹出右键菜单。
			// 必须返回 false，否则 mygo 会认为右键已被画布消费而跳过菜单。
			if b := a.hitBlockAt(route, wx, wy); b != nil {
				if !a.isBlockSelected(b.ID) || a.selectedBlockCount() > 1 {
					a.selectBlock(b.ID)
				}
				return false
			}
			if eid := a.hitEdgeAt(route, wx, wy); eid != "" {
				if !a.isEdgeSelected(eid) {
					a.selectEdge(eid)
				}
				a.refreshBlockBuffers()
				return false
			}
			if a.selectedBlockCount() > 0 || a.selectedEdgeCount() > 0 {
				a.clearSelection()
				a.refreshBlockBuffers()
			}
			return false
		}
		if ev.Button == 2 {
			a.panning = true
			a.panStartMX, a.panStartMY = ev.X, ev.Y
			a.panStartPanX, a.panStartPanY = a.panX, a.panY
			return true
		}
		if ev.Button != 0 {
			return false
		}
		// Click-to-connect: the first endpoint was clicked earlier and kept
		// armed after pointer-up. A second click on the opposite endpoint
		// completes the wire; clicking another source/target port re-anchors;
		// clicking empty canvas cancels and falls through to normal selection.
		if a.linkFromID != "" && a.linkClickArmed {
			anchorID, anchorPort, anchorOutput := a.linkFromID, a.linkFromPort, a.linkAnchorOutput
			if anchorOutput {
				if tb, _, toPort := a.hitPortAt(route, wx, wy, false); tb != nil {
					if tb.ID == anchorID {
						a.status = "不能把代码块连接到自身"
						return true
					}
					a.clearLinkState()
					a.completeLink(route, anchorID, anchorPort, tb.ID, toPort)
					return true
				}
				if sb, _, fromPort := a.hitPortAt(route, wx, wy, true); sb != nil {
					a.beginLinkAnchor(sb.ID, fromPort, true, wx, wy, ev.X, ev.Y)
					if a.pointerTouch {
						a.linkClickArmed = true
					}
					a.status = "已选择起点，点击输入端点完成连线"
					return true
				}
			} else {
				if sb, _, fromPort := a.hitPortAt(route, wx, wy, true); sb != nil {
					if sb.ID == anchorID {
						a.status = "不能把代码块连接到自身"
						return true
					}
					a.clearLinkState()
					a.completeLink(route, sb.ID, fromPort, anchorID, anchorPort)
					return true
				}
				if tb, _, toPort := a.hitPortAt(route, wx, wy, false); tb != nil {
					a.beginLinkAnchor(tb.ID, toPort, false, wx, wy, ev.X, ev.Y)
					if a.pointerTouch {
						a.linkClickArmed = true
					}
					a.status = "已选择目标端点，点击输出端点完成连线"
					return true
				}
			}
			a.clearLinkState()
			a.status = ""
		}
		if b, _, port := a.hitPortAt(route, wx, wy, true); b != nil {
			// Touch screens use tap-to-connect only; desktop mice keep both
			// drag-to-wire and click-port -> click-port.
			a.beginLinkAnchor(b.ID, port, true, wx, wy, ev.X, ev.Y)
			if a.pointerTouch {
				a.linkClickArmed = true
				a.status = "已选择起点，点击输入端点完成连线"
			}
			return true
		}
		if b, _, port := a.hitPortAt(route, wx, wy, false); b != nil {
			a.beginLinkAnchor(b.ID, port, false, wx, wy, ev.X, ev.Y)
			if a.pointerTouch {
				a.linkClickArmed = true
				a.status = "已选择目标端点，点击输出端点完成连线"
			}
			return true
		}
		additive := ev.Mods&(ui.Ctrl|ui.Shift) != 0
		if b := a.hitBlockAt(route, wx, wy); b != nil {
			if ev.Clicks >= 2 && b.Type == "call.routine" {
				target := strings.TrimSpace(b.Params["routine"])
				if target == "" {
					a.status = "这个调用块还没有选择目标子程序"
					return true
				}
				tr := a.proj.RoutineByID(target)
				if tr == nil {
					a.status = "目标子程序已不存在"
					return true
				}
				// Cancel any drag started by the first click of the double-click.
				a.dragBlockID = ""
				a.dragOrigins = nil
				a.dragUndo = nil
				a.dragMoved = false
				a.clearLinkState()
				a.selectRoutine(target)
				a.centerTab = 0
				a.status = "已展开子程序画布：" + tr.Name
				return true
			}
			if ev.Clicks >= 2 && b.Type == "oled.font_pixel" {
				// Double-click opens the pixel art board directly.
				a.dragBlockID = ""
				a.dragOrigins = nil
				a.dragUndo = nil
				a.dragMoved = false
				a.clearLinkState()
				a.selectBlock(b.ID)
				a.openPixelArtFont(b.ID)
				return true
			}
			if additive {
				a.toggleBlockSelection(b.ID)
				if a.isBlockSelected(b.ID) {
					a.beginBlockDrag(route, b, wx, wy, ev.X, ev.Y)
				}
				return true
			}
			if !a.isBlockSelected(b.ID) {
				a.selectBlock(b.ID)
			} else {
				// Clicking a member of a multi-selection keeps the group so it
				// can be dragged together.
				a.selectedEdgeID = ""
				if a.selectedBlockIDs == nil {
					a.selectedBlockIDs = map[string]bool{b.ID: true}
				}
				a.selectedEdgeIDs = map[string]bool{}
				a.editSessionActive = false
			}
			a.beginBlockDrag(route, b, wx, wy, ev.X, ev.Y)
			return true
		}
		if edgeID := a.hitEdgeAt(route, wx, wy); edgeID != "" {
			switch {
			case ev.Mods&ui.Shift != 0:
				a.selectEdgeChain(edgeID)
			case ev.Mods&(ui.Ctrl|ui.Super) != 0:
				a.toggleEdgeSelection(edgeID)
			default:
				a.selectEdge(edgeID)
			}
			return true
		}
		// Empty canvas: double-click opens quick block insert at that spot; left-drag
		// = marquee selection, Alt+left-drag = pan.
		// On touch screens an empty-canvas drag pans the canvas instead, since
		// there is no Alt key and panning is essential on a phone.
		if ev.Clicks >= 2 && ev.Pointer != ui.PointerTouch {
			a.marqueeArmed = false
			a.marqueeActive = false
			a.openQuickInsertPaletteAt(wx, wy)
			return true
		}
		if ev.Mods&ui.Alt != 0 || ev.Pointer == ui.PointerTouch {
			a.panning = true
			a.panStartMX, a.panStartMY = ev.X, ev.Y
			a.panStartPanX, a.panStartPanY = a.panX, a.panY
			return true
		}
		a.marqueeAdd = additive
		if additive {
			a.marqueeBase = a.selectedBlockSet()
			a.marqueeBaseEdges = a.selectedEdgeSet()
		} else {
			a.clearSelection()
			a.marqueeBase = map[string]bool{}
			a.marqueeBaseEdges = map[string]bool{}
		}
		a.marqueeArmed = true
		a.marqueeActive = false
		a.marqueeStartWX, a.marqueeStartWY = wx, wy
		a.marqueeCurWX, a.marqueeCurWY = wx, wy
		return true
	case ui.InputPointerMove:
		if a.linkFromID != "" {
			if a.linkClickArmed {
				if ev.Button >= 0 {
					// A press on a port is a tap, not a drag-wire: ignore the
					// drag and only remember whether it moved enough that the
					// press should not count as a tap on release.
					if !a.linkMoved {
						dx, dy := ev.X-a.linkPressX, ev.Y-a.linkPressY
						limit := float32(36)
						if a.pointerTouch {
							limit = 144
						}
						if dx*dx+dy*dy > limit {
							a.linkMoved = true
						}
					}
					return true
				}
				// Pointer hover (no button): show where the second click lands.
				a.linkMouseX, a.linkMouseY = wx, wy
				a.updateLinkHover(route, wx, wy)
				return true
			}
			a.linkMouseX, a.linkMouseY = wx, wy
			if !a.linkMoved {
				dx, dy := ev.X-a.linkPressX, ev.Y-a.linkPressY
				if dx*dx+dy*dy > 36 {
					a.linkMoved = true
				}
			}
			a.updateLinkHover(route, wx, wy)
			return true
		}
		if a.marqueeArmed {
			a.marqueeCurWX, a.marqueeCurWY = wx, wy
			dx := (a.marqueeCurWX - a.marqueeStartWX) * a.zoom
			dy := (a.marqueeCurWY - a.marqueeStartWY) * a.zoom
			if !a.marqueeActive && dx*dx+dy*dy > 16 {
				a.marqueeActive = true
			}
			if a.marqueeActive {
				a.applyMarqueeSelection()
			}
			return true
		}
		if a.dragBlockID != "" {
			b := route.BlockByID(a.dragBlockID)
			if b == nil {
				a.dragBlockID = ""
				a.dragOrigins = nil
				return true
			}
			if !a.dragMoved {
				dx, dy := ev.X-a.dragStartMX, ev.Y-a.dragStartMY
				if dx*dx+dy*dy > 9 {
					if a.dragUndo != nil {
						a.recordUndo(*a.dragUndo)
						a.dragUndo = nil
					}
					a.dragMoved = true
					a.editSessionActive = false
				}
			}
			if a.dragMoved {
				nx := wx - a.dragOffsetX
				ny := wy - a.dragOffsetY
				if ev.Mods&ui.Alt == 0 {
					nx = snapGrid(nx)
					ny = snapGrid(ny)
				}
				nx = clampBlockCoord(nx)
				ny = clampBlockCoord(ny)
				if orig, ok := a.dragOrigins[b.ID]; ok && len(a.dragOrigins) > 1 {
					dx, dy := nx-orig[0], ny-orig[1]
					for id, o := range a.dragOrigins {
						if ob := route.BlockByID(id); ob != nil {
							ob.X = clampBlockCoord(o[0] + dx)
							ob.Y = clampBlockCoord(o[1] + dy)
						}
					}
					a.status = fmt.Sprintf("移动 %d 个代码块", len(a.dragOrigins))
				} else {
					b.X, b.Y = nx, ny
					a.status = "移动代码块：" + BlockLabel(b, a.proj)
				}
			}
			return true
		}
		if a.panning {
			a.panX = a.panStartPanX + (ev.X - a.panStartMX)
			a.panY = a.panStartPanY + (ev.Y - a.panStartMY)
			return true
		}
	case ui.InputPointerUp:
		if a.marqueeArmed {
			wasActive := a.marqueeActive
			a.marqueeArmed = false
			a.marqueeActive = false
			a.marqueeBase = nil
			a.marqueeBaseEdges = nil
			if wasActive {
				nb := len(a.selectedBlockIDsInOrder())
				ne := len(a.selectedEdgeIDsInOrder())
				switch {
				case nb > 0 && ne > 0:
					a.status = fmt.Sprintf("已框选 %d 个代码块、%d 条连线", nb, ne)
				case ne > 0:
					a.status = fmt.Sprintf("已框选 %d 条连线 · Del 仅删线", ne)
				default:
					a.status = fmt.Sprintf("已框选 %d 个代码块", nb)
				}
			}
			return true
		}
		if a.linkFromID != "" {
			if ev.Canceled {
				a.clearLinkState()
				return true
			}
			if a.linkClickArmed {
				if a.linkMoved {
					// Touch: dragging away from a port never draws or commits a
					// wire; only tap-port -> tap-port is allowed on mobile.
					a.clearLinkState()
					a.status = "请依次点击两个端点连线"
					return true
				}
				a.updateLinkHover(route, wx, wy)
				return true
			}
			anchorID, anchorPort, anchorOutput := a.linkFromID, a.linkFromPort, a.linkAnchorOutput
			if !a.linkMoved {
				// A mouse click without drag arms the endpoint for click-port ->
				// click-port wiring as well.
				a.linkClickArmed = true
				a.updateLinkHover(route, wx, wy)
				if anchorOutput {
					a.status = "已选择起点，点击另一端点完成连线"
				} else {
					a.status = "已选择端点，点击另一端点完成连线"
				}
				return true
			}
			// Desktop mouse drag-to-wire: dropping on the opposite port commits
			// the connection.
			var fromID, fromPort, toID, toPort string
			if anchorOutput {
				if tb, _, p := a.hitPortAt(route, wx, wy, false); tb != nil {
					fromID, fromPort, toID, toPort = anchorID, anchorPort, tb.ID, p
				}
			} else {
				if sb, _, p := a.hitPortAt(route, wx, wy, true); sb != nil {
					fromID, fromPort, toID, toPort = sb.ID, p, anchorID, anchorPort
				}
			}
			a.clearLinkState()
			if fromID != "" && toID != "" {
				a.completeLink(route, fromID, fromPort, toID, toPort)
			}
			return true
		}
		if a.dragBlockID != "" {
			if a.dragMoved {
				if b := route.BlockByID(a.dragBlockID); b != nil {
					if len(a.dragOrigins) > 1 {
						a.status = fmt.Sprintf("已移动 %d 个代码块", len(a.dragOrigins))
					} else {
						a.status = "已移动代码块：" + BlockLabel(b, a.proj)
					}
				}
			}
			a.dragBlockID = ""
			a.dragOrigins = nil
			a.dragMoved = false
			a.dragUndo = nil
			return true
		}
		if a.panning {
			a.panning = false
			return true
		}
	case ui.InputScroll:
		if ev.Mods&(ui.Ctrl|ui.Super) != 0 {
			factor := float32(math.Exp(float64(-ev.DY) * 0.0022))
			a.zoomBy(factor, ev.X, ev.Y)
			return true
		}
		if ev.Mods&ui.Shift != 0 && ev.DX == 0 {
			a.panX -= ev.DY
		} else {
			a.panX -= ev.DX
			a.panY -= ev.DY
		}
		return true
	case ui.InputZoom:
		if ev.Scale > 0.05 {
			a.pinchZoomEventLatch = true
			a.pinchLatch = true
			a.zoomBy(ev.Scale, ev.X, ev.Y)
		}
		return true
	}
	return false
}

var _ = strings.TrimSpace

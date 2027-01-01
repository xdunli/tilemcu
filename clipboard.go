package main

import (
	"fmt"
	"strings"
)

// BlockClipboard stores a self-contained copy of one or more blocks plus the
// internal edges between them. Positions are relative to the cluster's
// top-left corner so a paste can land on the pointer or the viewport center.
type BlockClipboard struct {
	Blocks          []*Block
	Edges           []Edge
	SourceRoutineID string
	Cut             bool
}

func cloneBlocksForClipboard(r *Routine, ids []string) *BlockClipboard {
	if r == nil || len(ids) == 0 {
		return nil
	}
	chosen := map[string]bool{}
	for _, id := range ids {
		chosen[id] = true
	}
	minX, minY := float32(0), float32(0)
	first := true
	for _, id := range ids {
		b := r.BlockByID(id)
		if b == nil {
			continue
		}
		if first || b.X < minX {
			minX = b.X
		}
		if first || b.Y < minY {
			minY = b.Y
		}
		first = false
	}
	if first {
		return nil
	}
	cb := &BlockClipboard{SourceRoutineID: r.ID}
	order := map[string]bool{}
	for _, id := range ids {
		b := r.BlockByID(id)
		if b == nil {
			continue
		}
		cp := &Block{
			ID:       b.ID,
			Type:     b.Type,
			Label:    b.Label,
			X:        b.X - minX,
			Y:        b.Y - minY,
			Params:   map[string]string{},
			Rotation: b.Rotation,
			Disabled: b.Disabled,
		}
		for k, v := range b.Params {
			cp.Params[k] = v
		}
		cb.Blocks = append(cb.Blocks, cp)
		order[b.ID] = true
	}
	for _, e := range r.Edges {
		if order[e.From] && order[e.To] {
			cb.Edges = append(cb.Edges, e)
		}
	}
	return cb
}

// copySelectedBlocks copies the current selection into the internal block
// clipboard. When cut is true the source blocks are removed after copying.
func (a *App) copySelectedBlocks(cut bool) int {
	r := a.currentRoutine()
	if r == nil {
		return 0
	}
	ids := a.selectedBlockIDsInOrder()
	if len(ids) == 0 {
		a.status = "先选中要复制的代码块"
		return 0
	}
	cb := cloneBlocksForClipboard(r, ids)
	if cb == nil || len(cb.Blocks) == 0 {
		return 0
	}
	cb.Cut = cut
	a.clipboard = cb
	if cut {
		a.pushUndoWithHistory("剪切代码块")
		for _, id := range ids {
			a.proj.RemoveBlock(r, id)
		}
		a.clearSelection()
		a.editSessionActive = false
		a.symDirty = true
		a.status = fmt.Sprintf("已剪切 %d 个代码块（Ctrl+V 粘贴）", len(cb.Blocks))
		return len(cb.Blocks)
	}
	a.status = fmt.Sprintf("已复制 %d 个代码块（Ctrl+V 粘贴，可跨子程序）", len(cb.Blocks))
	return len(cb.Blocks)
}

func (a *App) cutSelectedBlocks() {
	a.copySelectedBlocks(true)
}

// pasteClipboard inserts the clipboard blocks into the current routine. When
// hasPos is true, wx/wy is the world-space top-left anchor (context menu);
// otherwise the cluster is centered in the visible canvas viewport.
func (a *App) pasteClipboard(hasPos bool, wx, wy float32) int {
	cb := a.clipboard
	r := a.currentRoutine()
	if cb == nil || len(cb.Blocks) == 0 {
		a.status = "剪贴板为空：先选中代码块并按 Ctrl+C"
		return 0
	}
	if r == nil {
		return 0
	}
	n := a.insertBlockCluster(cb.Blocks, cb.Edges, hasPos, wx, wy, "粘贴代码块", "")
	if n > 0 {
		a.status = fmt.Sprintf("已粘贴 %d 个代码块到画布「%s」", n, r.Name)
	}
	return n
}

// insertBlockCluster inserts a self-contained cluster (clipboard or saved
// snippet) into the current routine, remapping block ids and internal wires.
// Positions in srcBlocks are relative to the cluster's top-left corner.
func (a *App) insertBlockCluster(srcBlocks []*Block, srcEdges []Edge, hasPos bool, wx, wy float32, historyLabel, statusText string) int {
	r := a.currentRoutine()
	if r == nil || len(srcBlocks) == 0 {
		return 0
	}
	if !hasPos {
		maxX, maxY := float32(0), float32(0)
		for _, b := range srcBlocks {
			if b == nil {
				continue
			}
			w, h := blockSize(b)
			if b.X+w > maxX {
				maxX = b.X + w
			}
			if b.Y+h > maxY {
				maxY = b.Y + h
			}
		}
		baseX, baseY := float32(120), float32(120)
		if a.canvasW > 0 && a.canvasH > 0 {
			cx, cy := a.screenToWorld(a.canvasW/2, a.canvasH/2)
			baseX = cx - maxX/2
			baseY = cy - maxY/2
		}
		wx, wy = baseX, baseY
		// When the user didn't aim at a pointer position (keyboard paste,
		// quick insert, command palette), avoid dropping the cluster exactly
		// on top of existing blocks. Try below/right/above/left rings so the
		// newly inserted blocks are visibly distinct from the source.
		if len(r.Blocks) > 0 && !a.clusterPositionFree(r, wx, wy, maxX, maxY) {
			stepX, stepY := maxX+70, maxY+70
			if stepX < 280 {
				stepX = 280
			}
			if stepY < 170 {
				stepY = 170
			}
			found := false
			for ring := 1; ring <= 8 && !found; ring++ {
				offsets := [][2]float32{
					{0, float32(ring) * stepY},
					{float32(ring) * stepX, 0},
					{-float32(ring) * stepX, 0},
					{0, -float32(ring) * stepY},
					{float32(ring) * stepX, float32(ring) * stepY},
				}
				for _, off := range offsets {
					candX, candY := baseX+off[0], baseY+off[1]
					if a.clusterPositionFree(r, candX, candY, maxX, maxY) {
						wx, wy = candX, candY
						found = true
						break
					}
				}
			}
		}
	}
	if strings.TrimSpace(historyLabel) == "" {
		historyLabel = "插入代码块"
	}
	a.pushUndoWithHistory(historyLabel)
	oldToNew := map[string]string{}
	created := make([]*Block, 0, len(srcBlocks))
	for _, src := range srcBlocks {
		if src == nil {
			continue
		}
		nb := &Block{
			ID:       a.proj.NextBlockID(),
			Type:     src.Type,
			Label:    src.Label,
			X:        clampBlockCoord(wx + src.X),
			Y:        clampBlockCoord(wy + src.Y),
			Params:   map[string]string{},
			Rotation: src.Rotation,
			Disabled: src.Disabled,
		}
		for k, v := range src.Params {
			nb.Params[k] = v
		}
		NormalizeBlockParams(nb, ChipByName(a.proj.Chip), a.proj, r)
		r.Blocks = append(r.Blocks, nb)
		oldToNew[src.ID] = nb.ID
		created = append(created, nb)
	}
	if len(created) == 0 {
		return 0
	}
	for _, e := range srcEdges {
		nf, ok1 := oldToNew[e.From]
		nt, ok2 := oldToNew[e.To]
		if ok1 && ok2 {
			a.proj.AddEdge(r, nf, e.FromPort, nt, e.ToPort)
		}
	}
	a.selectedBlockIDs = map[string]bool{}
	for _, nb := range created {
		a.selectedBlockIDs[nb.ID] = true
	}
	a.selectedBlockID = created[len(created)-1].ID
	a.selectedEdgeID = ""
	a.selectedEdgeIDs = map[string]bool{}
	a.centerTab = 0
	a.editSessionActive = false
	a.symDirty = true
	if a.canvasW > 0 && a.canvasH > 0 {
		minSX, minSY := float32(1e9), float32(1e9)
		maxSX, maxSY := float32(-1e9), float32(-1e9)
		for _, nb := range created {
			w, h := blockSize(nb)
			sx := nb.X*a.zoom + a.panX
			sy := nb.Y*a.zoom + a.panY
			if sx < minSX {
				minSX = sx
			}
			if sy < minSY {
				minSY = sy
			}
			if sx+w*a.zoom > maxSX {
				maxSX = sx + w*a.zoom
			}
			if sy+h*a.zoom > maxSY {
				maxSY = sy + h*a.zoom
			}
		}
		dx, dy := float32(0), float32(0)
		if minSX < 40 {
			dx = 40 - minSX
		} else if maxSX > a.canvasW-40 {
			dx = a.canvasW - 40 - maxSX
			if minSX+dx < 40 {
				dx = 40 - minSX
			}
		}
		if minSY < 40 {
			dy = 40 - minSY
		} else if maxSY > a.canvasH-40 {
			dy = a.canvasH - 40 - maxSY
			if minSY+dy < 40 {
				dy = 40 - minSY
			}
		}
		a.panX += dx
		a.panY += dy
	}
	a.refreshBlockBuffers()
	if statusText != "" {
		a.status = statusText
	}
	return len(created)
}

// clusterPositionFree reports whether a cluster of size w x h at (x,y) can be
// placed without overlapping existing blocks (with a comfortable margin).
func (a *App) clusterPositionFree(r *Routine, x, y, w, h float32) bool {
	const margin float32 = 28
	for _, eb := range r.Blocks {
		if eb == nil {
			continue
		}
		ew, eh := blockSize(eb)
		if x-margin < eb.X+ew && x+w+margin > eb.X && y-margin < eb.Y+eh && y+h+margin > eb.Y {
			return false
		}
	}
	return true
}

package main

import "fmt"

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
	if !hasPos {
		maxX, maxY := float32(0), float32(0)
		for _, b := range cb.Blocks {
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
	}
	a.pushUndoWithHistory("粘贴代码块")
	oldToNew := map[string]string{}
	created := make([]*Block, 0, len(cb.Blocks))
	for _, src := range cb.Blocks {
		nb := &Block{
			ID:       a.proj.NextBlockID(),
			Type:     src.Type,
			Label:    src.Label,
			X:        clampBlockCoord(wx + src.X),
			Y:        clampBlockCoord(wy + src.Y),
			Params:   map[string]string{},
			Rotation: src.Rotation,
		}
		for k, v := range src.Params {
			nb.Params[k] = v
		}
		NormalizeBlockParams(nb, ChipByName(a.proj.Chip), a.proj, r)
		r.Blocks = append(r.Blocks, nb)
		oldToNew[src.ID] = nb.ID
		created = append(created, nb)
	}
	for _, e := range cb.Edges {
		nf, ok1 := oldToNew[e.From]
		nt, ok2 := oldToNew[e.To]
		if ok1 && ok2 {
			a.proj.AddEdge(r, nf, e.FromPort, nt, e.ToPort)
		}
	}
	if len(created) == 0 {
		return 0
	}
	a.selectedBlockIDs = map[string]bool{}
	for _, nb := range created {
		a.selectedBlockIDs[nb.ID] = true
	}
	a.selectedBlockID = created[len(created)-1].ID
	a.selectedEdgeID = ""
	a.centerTab = 0
	a.editSessionActive = false
	a.symDirty = true
	if a.curRoutineID == r.ID && a.centerTab == 0 {
		// Keep the pasted blocks within view when the pointer position is used.
		if a.canvasW > 0 && a.canvasH > 0 {
			for _, nb := range created {
				w, h := blockSize(nb)
				sx := nb.X*a.zoom + a.panX
				sy := nb.Y*a.zoom + a.panY
				if sx < 40 {
					a.panX += 40 - sx
				} else if sx+w*a.zoom > a.canvasW-40 {
					a.panX -= sx + w*a.zoom - (a.canvasW - 40)
				}
				if sy < 40 {
					a.panY += 40 - sy
				} else if sy+h*a.zoom > a.canvasH-40 {
					a.panY -= sy + h*a.zoom - (a.canvasH - 40)
				}
				break
			}
		}
	}
	a.refreshBlockBuffers()
	a.status = fmt.Sprintf("已粘贴 %d 个代码块到画布「%s」", len(created), r.Name)
	return len(created)
}

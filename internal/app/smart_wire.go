package app

import "strings"

// Smart wiring helpers for flow-preserving edits on the canvas:
//   - splice a new statement block into an existing edge (A -> B becomes A -> N -> B)
//   - append a new block after the selected block, reusing its downstream wire
//   - delete a middle block while reconnecting its predecessor to its successor
//
// These operations only target simple statement blocks with one "in" port and
// one "out" port; branch/loop/terminal blocks keep their explicit wiring so the
// generated control flow can never be silently rewritten.

// wireableBlockPorts reports whether a block definition behaves as a plain
// statement (single flow input and single flow output) that can be safely
// spliced into or bridged over a wire.
func wireableBlockPorts(def *BlockDef) (inPort, outPort string, ok bool) {
	if def == nil || len(def.Inputs) != 1 || len(def.Outputs) != 1 {
		return "", "", false
	}
	if def.Inputs[0].ID != "in" || def.Outputs[0].ID != "out" {
		return "", "", false
	}
	return "in", "out", true
}

func blockIsWireable(b *Block) bool {
	if b == nil {
		return false
	}
	_, _, ok := wireableBlockPorts(BlockDefByType(b.Type))
	return ok
}

// insertionPointForEdge returns the world-space midpoint between the two
// endpoint blocks of an edge, used to place a newly inserted block right on the
// wire instead of dumping it at the viewport center.
func insertionPointForEdge(r *Routine, edgeID string) (float32, float32, bool) {
	if r == nil || strings.TrimSpace(edgeID) == "" {
		return 0, 0, false
	}
	for _, e := range r.Edges {
		if e.ID != edgeID {
			continue
		}
		fb, tb := r.BlockByID(e.From), r.BlockByID(e.To)
		if fb == nil || tb == nil {
			return 0, 0, false
		}
		fx, fy := blockCenter(fb)
		tx, ty := blockCenter(tb)
		return (fx + tx) / 2, (fy + ty) / 2, true
	}
	return 0, 0, false
}

// spliceBlockIntoEdge inserts b between the endpoints of edgeID:
// from -> oldTo becomes from -> b -> oldTo, carrying over both original ports.
// The old wire is removed only after all preconditions pass.
func spliceBlockIntoEdge(p *Project, r *Routine, b *Block, edgeID string) bool {
	if p == nil || r == nil || b == nil || strings.TrimSpace(edgeID) == "" {
		return false
	}
	if _, _, ok := wireableBlockPorts(BlockDefByType(b.Type)); !ok {
		return false
	}
	idx := -1
	var old Edge
	for i, e := range r.Edges {
		if e.ID == edgeID {
			idx = i
			old = e
			break
		}
	}
	if idx < 0 {
		return false
	}
	if old.From == b.ID || old.To == b.ID {
		return false
	}
	if r.BlockByID(old.From) == nil || r.BlockByID(old.To) == nil {
		return false
	}
	p.RemoveEdge(r, edgeID)
	first := p.AddEdge(r, old.From, old.FromPort, b.ID, "in")
	second := p.AddEdge(r, b.ID, "out", old.To, old.ToPort)
	if first == nil || second == nil {
		if first != nil {
			p.RemoveEdge(r, first.ID)
		}
		if second != nil {
			p.RemoveEdge(r, second.ID)
		}
		// Restore the original wire so a failed splice never breaks the chain.
		r.Edges = append(r.Edges, old)
		return false
	}
	return true
}

// blockExitEdge returns the single outgoing flow edge of a simple statement
// block, if one exists. Multiple outgoing edges are ambiguous and declined.
func blockExitEdge(r *Routine, blockID string) (*Edge, bool) {
	if r == nil || strings.TrimSpace(blockID) == "" {
		return nil, false
	}
	b := r.BlockByID(blockID)
	if b == nil {
		return nil, false
	}
	if _, _, ok := wireableBlockPorts(BlockDefByType(b.Type)); !ok {
		return nil, false
	}
	var found *Edge
	for i := range r.Edges {
		e := &r.Edges[i]
		if e.From != blockID || e.FromPort != "out" {
			continue
		}
		if found != nil {
			return nil, false
		}
		found = e
	}
	return found, true
}

// attachBlockAfterBlock wires newID as the next statement after fromID. When
// fromID already drives a downstream wire, the new block is spliced into that
// wire so the existing downstream chain stays intact.
func attachBlockAfterBlock(p *Project, r *Routine, fromID, newID string) bool {
	if p == nil || r == nil || strings.TrimSpace(fromID) == "" || strings.TrimSpace(newID) == "" || fromID == newID {
		return false
	}
	from := r.BlockByID(fromID)
	newBlock := r.BlockByID(newID)
	if from == nil || newBlock == nil {
		return false
	}
	if _, _, ok := wireableBlockPorts(BlockDefByType(from.Type)); !ok {
		return false
	}
	if _, _, ok := wireableBlockPorts(BlockDefByType(newBlock.Type)); !ok {
		return false
	}
	if out, ok := blockExitEdge(r, fromID); !ok {
		return false
	} else if out != nil {
		return spliceBlockIntoEdge(p, r, newBlock, out.ID)
	}
	return p.AddEdge(r, fromID, "out", newID, "in") != nil
}

// bridgeableBlockEdges returns the unique incoming flow edge and unique
// outgoing flow edge around a simple statement block, which are the two wires
// that can be reconnected when the block is removed.
func bridgeableBlockEdges(r *Routine, blockID string) (inEdge, outEdge *Edge, ok bool) {
	if r == nil || strings.TrimSpace(blockID) == "" {
		return nil, nil, false
	}
	b := r.BlockByID(blockID)
	if b == nil {
		return nil, nil, false
	}
	if _, _, ok := wireableBlockPorts(BlockDefByType(b.Type)); !ok {
		return nil, nil, false
	}
	for i := range r.Edges {
		e := &r.Edges[i]
		if e.To == blockID && e.ToPort == "in" {
			if inEdge != nil {
				return nil, nil, false
			}
			inEdge = e
			continue
		}
		if e.From == blockID && e.FromPort == "out" {
			if outEdge != nil {
				return nil, nil, false
			}
			outEdge = e
		}
	}
	if inEdge == nil || outEdge == nil {
		return nil, nil, false
	}
	if inEdge.From == outEdge.To {
		return nil, nil, false
	}
	if r.BlockByID(inEdge.From) == nil || r.BlockByID(outEdge.To) == nil {
		return nil, nil, false
	}
	return inEdge, outEdge, true
}

func blockIsBridgeable(r *Routine, blockID string) bool {
	_, _, ok := bridgeableBlockEdges(r, blockID)
	return ok
}

// deleteBlockWithBridge removes a middle statement block and directly joins its
// predecessor to its successor, preserving port choices on both wires.
func deleteBlockWithBridge(p *Project, r *Routine, blockID string) bool {
	if p == nil || r == nil {
		return false
	}
	inEdge, outEdge, ok := bridgeableBlockEdges(r, blockID)
	if !ok {
		return false
	}
	inCopy, outCopy := *inEdge, *outEdge
	prevEdge := p.AddEdge(r, inCopy.From, inCopy.FromPort, outCopy.To, outCopy.ToPort)
	existed := prevEdge != nil
	if !existed {
		// If the bridge already exists, AddEdge declines the duplicate; the
		// chain is already connected after removing the middle block.
		for _, e := range r.Edges {
			if e.From == inCopy.From && e.FromPort == inCopy.FromPort && e.To == outCopy.To && e.ToPort == outCopy.ToPort {
				existed = true
				break
			}
		}
	}
	if !existed {
		return false
	}
	return p.RemoveBlock(r, blockID)
}

// ---- App-level actions -------------------------------------------------

// deleteSelectedWithBridge removes the current single selected block while
// reconnecting the wires around it when that is unambiguous.
func (a *App) deleteSelectedWithBridge() bool {
	r := a.currentRoutine()
	ids := a.selectedBlockIDsInOrder()
	if r == nil || len(ids) != 1 {
		a.status = "先选中一个位于链路中间的积木，再执行删除并补线"
		return false
	}
	id := ids[0]
	if !blockIsBridgeable(r, id) {
		a.status = "所选积木没有可自动接回的前后连线（仅普通顺序积木支持）"
		return false
	}
	label := BlockLabel(r.BlockByID(id), a.proj)
	a.pushUndo()
	a.symDirty = true
	ok := deleteBlockWithBridge(a.proj, r, id)
	if !ok {
		a.undo = a.undo[:len(a.undo)-1]
		a.status = "自动补线失败，未删除积木"
		return false
	}
	a.clearSelection()
	a.editSessionActive = false
	a.invalidateProjectCaches()
	a.refreshBlockBuffers()
	a.syncEditors()
	a.status = "已删除「" + label + "」并自动接回前后连线"
	return true
}

// wireInsertedBlockAfterSplice finishes the quick-insert flow when the palette
// was opened from an existing wire or from the selected block. It runs under
// the undo snapshot already pushed by addPaletteBlock.
func (a *App) wireInsertedBlockAfterSplice(r *Routine, b *Block, edgeID, afterID string) bool {
	if a == nil || a.proj == nil || r == nil || b == nil {
		return false
	}
	if strings.TrimSpace(edgeID) != "" {
		return spliceBlockIntoEdge(a.proj, r, b, edgeID)
	}
	if strings.TrimSpace(afterID) != "" {
		return attachBlockAfterBlock(a.proj, r, afterID, b.ID)
	}
	return false
}

// spliceTargetFromSelection derives the smart-wire target from the current
// canvas selection: a selected wire wins; otherwise a single selected simple
// block means "insert after this block".
func (a *App) spliceTargetFromSelection() (kind, id string) {
	if a == nil {
		return "", ""
	}
	// Edge selection takes priority when the user clicked a wire directly.
	edges := a.selectedEdgeIDsInOrder()
	if len(edges) == 1 && len(a.selectedBlockSet()) == 0 {
		return "edge", edges[0]
	}
	ids := a.selectedBlockIDsInOrder()
	if len(ids) == 1 {
		r := a.currentRoutine()
		if b := r.BlockByID(ids[0]); blockIsWireable(b) {
			return "after", ids[0]
		}
	}
	return "", ""
}

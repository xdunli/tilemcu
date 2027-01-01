package app

import (
	"fmt"
	"strings"
)

// UI-facing actions for smart wiring:
//   - open quick insert targeted at a wire ("insert between A and B")
//   - open quick insert targeted after the selected block ("append / splice after")
//   - finish the insert by wiring the new block in automatically

func (a *App) smartWireInsertActive() bool {
	return a != nil && (strings.TrimSpace(a.wireInsertEdgeID) != "" || strings.TrimSpace(a.wireInsertAfterID) != "")
}

func (a *App) resetSmartWireInsertTarget() {
	if a == nil {
		return
	}
	a.wireInsertEdgeID = ""
	a.wireInsertAfterID = ""
}

// smartWireFilterEntries narrows quick-insert results to plain statement blocks
// when the palette is opened from a wire or from a selected block, because only
// those blocks can be spliced into an existing chain automatically.
func (a *App) smartWireFilterEntries(entries []QuickInsertEntry) []QuickInsertEntry {
	if !a.smartWireInsertActive() {
		return entries
	}
	out := make([]QuickInsertEntry, 0, len(entries))
	for _, e := range entries {
		if e.SnippetID != "" || e.Type == "" {
			continue
		}
		if _, _, ok := wireableBlockPorts(BlockDefByType(e.Type)); !ok {
			continue
		}
		out = append(out, e)
	}
	return out
}

func (a *App) smartWireEdgeLabel(r *Routine, edgeID string) string {
	if r == nil {
		return ""
	}
	for _, e := range r.Edges {
		if e.ID != edgeID {
			continue
		}
		fb, tb := r.BlockByID(e.From), r.BlockByID(e.To)
		if fb == nil || tb == nil {
			return ""
		}
		return fmt.Sprintf("%s → %s", BlockLabel(fb, a.proj), BlockLabel(tb, a.proj))
	}
	return ""
}

func (a *App) smartWireAfterLabel(blockID string) string {
	r := a.currentRoutine()
	if r == nil {
		return ""
	}
	return BlockLabel(r.BlockByID(blockID), a.proj)
}

// openQuickInsertPaletteForEdge opens the quick insert palette positioned at
// the midpoint of the wire. Picking a block splices it between the endpoints.
func (a *App) openQuickInsertPaletteForEdge(edgeID string) bool {
	if a == nil || a.proj == nil {
		return false
	}
	r := a.currentRoutine()
	wx, wy, ok := insertionPointForEdge(r, edgeID)
	if !ok {
		a.toast("这条连线已不存在，请重新选择")
		return false
	}
	a.openQuickInsertPalette()
	if !a.commandOpen {
		return false
	}
	a.resetSmartWireInsertTarget()
	a.wireInsertEdgeID = edgeID
	a.commandInsertUsePos = true
	a.commandInsertWX, a.commandInsertWY = wx, wy
	return true
}

// openQuickInsertPaletteAfterBlock opens the quick insert palette in "append
// after this block" mode. If the block already drives a downstream wire, the
// new block is spliced into that wire; otherwise it is wired to the block's
// free output.
func (a *App) openQuickInsertPaletteAfterBlock(blockID string) bool {
	if a == nil || a.proj == nil {
		return false
	}
	r := a.currentRoutine()
	if r == nil {
		return false
	}
	b := r.BlockByID(blockID)
	if b == nil || !blockIsWireable(b) {
		a.toast("请选择一个普通顺序积木，再在后面接积木")
		return false
	}
	wx, wy := float32(0), float32(0)
	usePos := false
	if out, ok := blockExitEdge(r, blockID); !ok {
		a.toast("该积木后面有多条连线，请先选中其中一条连线再插入")
		return false
	} else if out != nil {
		if px, py, ok := insertionPointForEdge(r, out.ID); ok {
			wx, wy, usePos = px, py, true
		}
	}
	if !usePos {
		cx, cy := blockCenter(b)
		switch b.Rotation % 4 {
		case 1:
			wx, wy = cx, cy+240
		case 2:
			wx, wy = cx-240, cy
		case 3:
			wx, wy = cx, cy-240
		default:
			wx, wy = cx+240, cy
		}
		usePos = true
	}
	a.openQuickInsertPalette()
	if !a.commandOpen {
		return false
	}
	a.resetSmartWireInsertTarget()
	a.wireInsertAfterID = blockID
	a.commandInsertUsePos = true
	a.commandInsertWX, a.commandInsertWY = wx, wy
	return true
}

// openQuickInsertSmartForSelection routes the smart-wire action from the current
// selection. It returns false when the selection is not a single wire or a
// single plain statement block.
func (a *App) openQuickInsertSmartForSelection() bool {
	if a == nil {
		return false
	}
	if len(a.selectedBlockSet()) == 0 && len(a.selectedEdgeSet()) == 1 {
		return a.openQuickInsertPaletteForEdge(a.selectedEdgeIDsInOrder()[0])
	}
	ids := a.selectedBlockIDsInOrder()
	if len(ids) == 1 && len(a.selectedEdgeSet()) == 0 {
		return a.openQuickInsertPaletteAfterBlock(ids[0])
	}
	return false
}

// smartWireEntryHint describes what will happen when the user picks an entry
// while a smart-wiring target is active.
func (a *App) smartWireEntryHint(e QuickInsertEntry) string {
	if a.wireInsertEdgeID != "" {
		if e.Hint == "" {
			return "插入到连线中并自动接线"
		}
		return e.Hint + " · 插入到连线中并自动接线"
	}
	if a.wireInsertAfterID != "" {
		if e.Hint == "" {
			return "接在所选积木后并自动接线"
		}
		return e.Hint + " · 接在所选积木后并自动接线"
	}
	return quickInsertHint(e)
}

// finishQuickInsertSmartWire wires the newly added block into the remembered
// target and refreshes generated code/status. It runs under the undo snapshot
// already recorded by addPaletteBlock.
func (a *App) finishQuickInsertSmartWire(r *Routine, b *Block, edgeID, afterID string) bool {
	if b == nil {
		return false
	}
	label := BlockLabel(b, a.proj)
	ok := a.wireInsertedBlockAfterSplice(r, b, edgeID, afterID)
	if !ok {
		if strings.TrimSpace(edgeID) != "" {
			a.status = "已添加积木「" + label + "」，但无法自动接入这条连线"
		} else {
			a.status = "已添加积木「" + label + "」，但无法自动接在所选积木后"
		}
		return false
	}
	a.symDirty = true
	a.invalidateProjectCaches()
	a.syncEditors()
	if strings.TrimSpace(edgeID) != "" {
		a.status = "已在连线中插入「" + label + "」，前后接线已自动完成"
	} else {
		a.status = "已在所选后接入「" + label + "」，接线已自动完成"
	}
	return true
}

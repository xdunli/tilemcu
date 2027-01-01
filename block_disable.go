package main

import "fmt"

// selectedBlocksForDisable returns the selected blocks in the current routine.
func (a *App) selectedBlocksForDisable() ([]*Block, *Routine) {
	r := a.currentRoutine()
	if r == nil || a.proj == nil {
		return nil, nil
	}
	ids := a.selectedBlockIDsInOrder()
	out := make([]*Block, 0, len(ids))
	for _, id := range ids {
		if b := r.BlockByID(id); b != nil {
			out = append(out, b)
		}
	}
	return out, r
}

// selectionAllBlocksDisabled reports whether every selected block is disabled.
func (a *App) selectionAllBlocksDisabled() bool {
	blocks, _ := a.selectedBlocksForDisable()
	if len(blocks) == 0 {
		return false
	}
	for _, b := range blocks {
		if !b.Disabled {
			return false
		}
	}
	return true
}

// toggleSelectedBlocksDisabled flips the muted state of the current block
// selection: if all selected blocks are already disabled they are enabled
// again; otherwise the whole selection is disabled.
func (a *App) toggleSelectedBlocksDisabled() bool {
	blocks, _ := a.selectedBlocksForDisable()
	if len(blocks) == 0 {
		a.status = "先选中要禁用或启用的代码块"
		return false
	}
	targetDisabled := !a.selectionAllBlocksDisabled()
	label := "禁用积木"
	if !targetDisabled {
		label = "启用积木"
	}
	changed := 0
	for _, b := range blocks {
		if b.Disabled != targetDisabled {
			changed++
		}
	}
	if changed == 0 {
		return false
	}
	a.pushUndoWithHistory(label)
	for _, b := range blocks {
		b.Disabled = targetDisabled
	}
	a.symDirty = true
	a.editSessionActive = false
	a.invalidateProjectCaches()
	a.refreshBlockBuffers()
	a.syncEditors()
	if targetDisabled {
		a.status = fmt.Sprintf("已禁用 %d 个积木：生成代码时会跳过它并沿原连线继续，可用撤销恢复", changed)
	} else {
		a.status = fmt.Sprintf("已重新启用 %d 个积木", changed)
	}
	return true
}

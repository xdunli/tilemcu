package main

import (
	"fmt"
	"sort"
	"strings"
)

// issueHasAutoFix reports whether the one-click health repair can safely act
// on this issue (pin migration or a structural fix op).
func issueHasAutoFix(iss Issue) bool {
	if iss.Severity == "error" && strings.HasPrefix(iss.Message, "引脚 ") {
		for _, f := range iss.Fixes {
			if !f.Delete && strings.TrimSpace(f.ParamKey) != "" && strings.TrimSpace(f.NewValue) != "" {
				return true
			}
		}
	}
	for _, f := range iss.Fixes {
		if f.Op != "" {
			return true
		}
	}
	return false
}

func issueTag(iss Issue) string {
	if tag := strings.TrimSpace(iss.Tag); tag != "" {
		return tag
	}
	switch iss.Severity {
	case "error":
		if strings.HasPrefix(iss.Message, "引脚 ") {
			return "引脚冲突"
		}
		return "错误"
	case "warn":
		return "警告"
	default:
		return "提示"
	}
}

// autoFixAllProjectIssues performs every safe health repair in one undoable
// step: add missing init/font blocks, reorder OLED fonts, connect disconnected
// chains and migrate remaining pin conflicts to free pins.
func (a *App) autoFixAllProjectIssues() {
	if a.proj == nil {
		return
	}
	probe := a.proj.DeepCopy()
	preview := AutoFixProjectHealth(probe)
	if preview.StructuralFixes == 0 && len(preview.PinFixes) == 0 {
		a.toast("工程体检没有可自动修复的问题")
		return
	}
	a.pushUndoWithHistory("一键修复工程体检问题")
	res := AutoFixProjectHealth(a.proj)
	a.symDirty = true
	a.editSessionActive = false
	a.invalidateProjectCaches()
	a.refreshBlockBuffers()
	a.syncEditors()
	total := res.StructuralFixes + len(res.PinFixes)
	msg := fmt.Sprintf("已自动修复 %d 项工程问题", total)
	if res.StructuralFixes > 0 {
		msg += fmt.Sprintf("（初始化/字库/流程 %d 项", res.StructuralFixes)
		if len(res.PinFixes) > 0 {
			msg += fmt.Sprintf("，引脚冲突 %d 处", len(res.PinFixes))
		}
		msg += "）"
	} else if len(res.PinFixes) > 0 {
		msg += fmt.Sprintf("（引脚冲突 %d 处）", len(res.PinFixes))
	}
	if res.RemainingErrors > 0 {
		msg += fmt.Sprintf("，仍有 %d 个错误需处理", res.RemainingErrors)
	} else if res.RemainingIssues > 0 {
		msg += fmt.Sprintf("，仍有 %d 条提示", res.RemainingIssues)
	}
	a.status = msg
}

// selectedBlocksInReadOrder returns selected blocks ordered along the canvas
// layout axis (left-to-right for horizontal layouts, top-to-bottom for
// vertical ones), which is what users expect when chaining them.
func (a *App) selectedBlocksInReadOrder() []*Block {
	r := a.currentRoutine()
	if r == nil {
		return nil
	}
	set := a.selectedBlockSet()
	blocks := make([]*Block, 0, len(set))
	for _, b := range r.Blocks {
		if b != nil && set[b.ID] {
			blocks = append(blocks, b)
		}
	}
	if len(blocks) < 2 {
		return blocks
	}
	minX, maxX := blocks[0].X, blocks[0].X
	minY, maxY := blocks[0].Y, blocks[0].Y
	for _, b := range blocks[1:] {
		if b.X < minX {
			minX = b.X
		}
		if b.X > maxX {
			maxX = b.X
		}
		if b.Y < minY {
			minY = b.Y
		}
		if b.Y > maxY {
			maxY = b.Y
		}
	}
	horizontal := maxX-minX >= maxY-minY
	sort.SliceStable(blocks, func(i, j int) bool {
		if horizontal {
			if blocks[i].X != blocks[j].X {
				return blocks[i].X < blocks[j].X
			}
			if blocks[i].Y != blocks[j].Y {
				return blocks[i].Y < blocks[j].Y
			}
		} else {
			if blocks[i].Y != blocks[j].Y {
				return blocks[i].Y < blocks[j].Y
			}
			if blocks[i].X != blocks[j].X {
				return blocks[i].X < blocks[j].X
			}
		}
		return blocks[i].ID < blocks[j].ID
	})
	return blocks
}

// connectSelectedBlocks connects the selected blocks into a single chain using
// free flow ports. Existing edges are preserved; pairs whose output is already
// occupied are skipped instead of overwritten.
func (a *App) connectSelectedBlocks() {
	r := a.currentRoutine()
	if r == nil || a.proj == nil {
		return
	}
	ordered := a.selectedBlocksInReadOrder()
	if len(ordered) < 2 {
		a.status = "至少选中 2 个代码块再串联"
		a.toast("先选中 2 个以上代码块，再按 Ctrl+Shift+L 串联")
		return
	}
	a.pushUndo()
	added, skipped := ConnectBlocksInOrder(a.proj, r, ordered)
	if added == 0 {
		if len(a.undo) > 0 {
			a.undo = a.undo[:len(a.undo)-1]
		}
		a.syncDirtyFromBaseline()
		if skipped > 0 {
			a.status = fmt.Sprintf("有 %d 处连接未能完成：输出端口已占用或不支持流程输出", skipped)
		} else {
			a.status = "所选积木已经串联，无需重复连接"
		}
		return
	}
	a.symDirty = true
	a.editSessionActive = false
	a.invalidateProjectCaches()
	a.refreshBlockBuffers()
	a.syncEditors()
	msg := fmt.Sprintf("已串联 %d 个代码块（新增 %d 条连线）", len(ordered), added)
	if skipped > 0 {
		msg += fmt.Sprintf("，跳过 %d 处已占用端口", skipped)
	}
	a.status = msg
}

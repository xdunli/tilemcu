package main

import (
	"fmt"
	"strings"
)

// UI actions for the project-wide pin productivity tools.

func (a *App) autoFixAllPinConflicts() {
	if a.proj == nil {
		return
	}
	// Dry-run on a copy so no-op clicks never pollute undo history or dirty state.
	probe := a.proj.DeepCopy()
	if applied, _ := AutoFixPinConflicts(probe); len(applied) == 0 {
		a.toast("没有可直接自动迁移的引脚冲突")
		return
	}
	if a.selectedBlockID != "" {
		a.editSessionActive = false
	}
	a.pushUndoWithHistory("一键修复引脚冲突")
	applied, remaining := AutoFixPinConflicts(a.proj)
	a.symDirty = true
	a.editSessionActive = false
	a.invalidateProjectCaches()
	a.refreshBlockBuffers()
	a.syncEditors()
	msg := fmt.Sprintf("已自动修复 %d 处引脚冲突", len(applied))
	if remaining > 0 {
		msg += fmt.Sprintf("（仍有 %d 个错误需处理）", remaining)
	}
	a.status = msg
}

func (a *App) tidyProjectAction() {
	if a.proj == nil {
		return
	}
	a.pushUndoWithHistory("一键整理工程")
	res := TidyProject(a.proj, true, true)
	a.symDirty = true
	a.editSessionActive = false
	a.invalidateProjectCaches()
	a.refreshBlockBuffers()
	a.syncEditors()
	a.centerTab = 0
	a.pendingFit = true
	msg := fmt.Sprintf("已整理 %d 个画布，修复 %d 处工程问题", len(res.LayoutRoutines), res.StructuralFixes+len(res.PinFixes))
	if res.StructuralFixes > 0 {
		msg += fmt.Sprintf("（流程/初始化 %d 项、引脚冲突 %d 处）", res.StructuralFixes, len(res.PinFixes))
	}
	if res.RemainingErrors > 0 {
		msg += fmt.Sprintf("（仍有 %d 个错误）", res.RemainingErrors)
	}
	a.status = msg
}

func (a *App) applyPinRemap(from, toRaw string) bool {
	if a.proj == nil {
		return false
	}
	fromN := pinNorm(from)
	toN := pinNorm(toRaw)
	if toN == "" {
		a.toast("请输入目标引脚，例如 PA4")
		return false
	}
	if fromN == toN {
		a.toast("源引脚与目标引脚相同")
		return false
	}
	// Validate and preview on a copy before touching the live project.
	probe := a.proj.DeepCopy()
	preview, err := RemapPinInProject(probe, fromN, toN)
	if err != nil {
		a.toast(err.Error())
		return false
	}
	if preview.Changes == 0 {
		a.toast(fmt.Sprintf("引脚 %s 未被任何积木使用", fromN))
		return false
	}
	if a.selectedBlockID != "" {
		a.editSessionActive = false
	}
	a.pushUndoWithHistory("批量迁移引脚：" + fromN + " → " + toN)
	res, err := RemapPinInProject(a.proj, fromN, toN)
	if err != nil {
		a.toast(err.Error())
		return false
	}
	a.symDirty = true
	a.invalidateProjectCaches()
	a.refreshBlockBuffers()
	a.syncEditors()
	a.pinRemapFrom = ""
	a.pinRemapTo = ""
	a.pinoutPin = toN
	msg := fmt.Sprintf("已将 %d 处 %s 迁移为 %s", res.Changes, fromN, toN)
	if res.ErrorsAfter > res.ErrorsBefore {
		msg += fmt.Sprintf("（新增 %d 个冲突，请检查引脚图）", res.ErrorsAfter-res.ErrorsBefore)
	} else if res.ErrorsAfter < res.ErrorsBefore {
		msg += fmt.Sprintf("（同时减少 %d 个冲突）", res.ErrorsBefore-res.ErrorsAfter)
	}
	a.status = msg
	if strings.TrimSpace(a.searchQuery) != "" && a.searchOpen {
		a.refreshProjectSearch()
	}
	return true
}

func (a *App) copyPinMapMarkdown() {
	if a.proj == nil {
		return
	}
	text := strings.TrimSpace(PinMapMarkdown(a.proj))
	if text == "" {
		a.toast("当前工程没有引脚占用")
		return
	}
	a.copyTextValue("引脚接线清单", text)
}

func (a *App) copyPinMapCSV() {
	if a.proj == nil {
		return
	}
	if len(ProjectPinMapRows(a.proj)) == 0 {
		a.toast("当前工程没有引脚占用")
		return
	}
	a.copyTextValue("引脚接线清单（CSV）", strings.TrimSpace(PinMapCSV(a.proj)))
}

package main

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"
)

// batchPinField is one pin parameter shared by every selected block.
type batchPinField struct {
	Key   string
	Label string
}

func batchPinPickLabel(f batchPinField) string {
	label := strings.TrimSpace(f.Label)
	if label == "" || label == f.Key {
		return f.Key
	}
	return label + " · " + f.Key
}

func batchPinKeyFromPick(fields []batchPinField, pick string) string {
	for _, f := range fields {
		if batchPinPickLabel(f) == pick {
			return f.Key
		}
	}
	return ""
}

// batchPinFieldsForSelection returns pin parameters that are common to every
// selected block, preserving the first block's visible parameter order.
func (a *App) batchPinFieldsForSelection(r *Routine, ids []string) []batchPinField {
	if a == nil || r == nil || len(ids) < 2 {
		return nil
	}
	blocks := BatchBlocksByIDs(r, ids)
	if len(blocks) < 2 {
		return nil
	}
	order := []string{}
	common := map[string]batchPinField{}
	for i, b := range blocks {
		cur := map[string]bool{}
		for _, pd := range a.visibleParams(b) {
			if pd.Locked || pd.Key == "" {
				continue
			}
			if pd.Kind != "pin" && !isPinParamField(pd.Key) {
				continue
			}
			cur[pd.Key] = true
			if i == 0 {
				if _, exists := common[pd.Key]; !exists {
					order = append(order, pd.Key)
					common[pd.Key] = batchPinField{Key: pd.Key, Label: pd.Label}
				}
			}
		}
		if i == 0 {
			continue
		}
		for key := range common {
			if !cur[key] {
				delete(common, key)
			}
		}
	}
	out := make([]batchPinField, 0, len(common))
	for _, key := range order {
		if f, ok := common[key]; ok {
			out = append(out, f)
		}
	}
	return out
}

// selectSimilarBlocksAction selects every block of the same type/model as the
// current block, so batch editing and pin allocation can act on the whole group.
func (a *App) selectSimilarBlocksAction() {
	if a == nil || a.proj == nil {
		return
	}
	r := a.currentRoutine()
	if r == nil {
		return
	}
	ids := a.selectedBlockIDsInOrder()
	if len(ids) == 0 {
		a.toast("先在画布中选中一个积木，再选择同类积木")
		return
	}
	srcID := a.selectedBlockID
	if srcID == "" || !a.selectedBlockSet()[srcID] {
		srcID = ids[0]
	}
	sim := SelectSimilarBlockIDs(r, srcID)
	if len(sim) == 0 {
		a.toast("没有找到同类积木")
		return
	}
	sel := make(map[string]bool, len(sim))
	for _, id := range sim {
		sel[id] = true
	}
	a.selectedBlockIDs = sel
	a.selectedBlockID = srcID
	a.selectedEdgeID = ""
	a.selectedEdgeIDs = map[string]bool{}
	a.editSessionActive = false
	a.refreshBlockBuffers()
	label := "同类积木"
	if src := r.BlockByID(srcID); src != nil {
		if def := BlockDefByType(src.Type); def != nil && strings.TrimSpace(def.Name) != "" {
			label = def.Name
		}
	}
	a.status = fmt.Sprintf("已选择 %d 个同类积木：%s", len(sim), label)
	a.redraw()
}

// openBatchPinDialog opens the free-pin allocator for the current selection.
func (a *App) openBatchPinDialog() bool {
	if a == nil || a.proj == nil || a.dialogBusy {
		return false
	}
	r := a.currentRoutine()
	ids := a.selectedBlockIDsInOrder()
	if r == nil || len(ids) < 2 {
		a.status = "先选中至少两个积木，再批量分配空闲引脚"
		a.toast("先选中至少两个积木（可用「选择同类积木」一键选中）")
		return false
	}
	fields := a.batchPinFieldsForSelection(r, ids)
	if len(fields) == 0 {
		a.status = "所选积木没有共同的引脚参数，无法批量分配"
		a.toast("所选积木没有共同的引脚参数")
		return false
	}
	a.batchPinRoutineID = r.ID
	a.batchPinIDs = append([]string(nil), ids...)
	a.batchPinFields = fields
	a.batchPinKey = ""
	for _, f := range fields {
		if f.Key == "pin" {
			a.batchPinKey = f.Key
			break
		}
	}
	if a.batchPinKey == "" {
		a.batchPinKey = fields[0].Key
	}
	a.batchPinPick = ""
	a.batchPinError = ""
	a.batchPinNotice = ""
	a.batchPinResult = nil
	a.batchPinOpen = true
	a.redraw()
	return true
}

func (a *App) cancelBatchPinDialog() {
	a.batchPinOpen = false
	a.batchPinError = ""
	a.batchPinNotice = ""
	a.batchPinResult = nil
}

// confirmBatchAssignPins plans first on a copy so no-op/error clicks never
// mutate the project or pollute undo history, then applies the real allocation.
func (a *App) confirmBatchAssignPins() bool {
	if a == nil || a.proj == nil || !a.batchPinOpen {
		return false
	}
	r := a.proj.RoutineByID(a.batchPinRoutineID)
	if r == nil {
		a.batchPinError = "原画布已不存在，无法分配引脚"
		return false
	}
	if strings.TrimSpace(a.batchPinKey) == "" {
		a.batchPinError = "请选择要分配的引脚参数"
		return false
	}
	probe := a.proj.DeepCopy()
	probeR := probe.RoutineByID(a.batchPinRoutineID)
	planned, err := BatchAssignFreePins(probe, probeR, a.batchPinIDs, a.batchPinKey)
	if err != nil {
		a.batchPinError = err.Error()
		return false
	}
	changed := false
	for _, p := range planned {
		if pinNorm(p.Before) != pinNorm(p.After) {
			changed = true
			break
		}
	}
	if !changed {
		a.batchPinResult = planned
		a.batchPinNotice = "所选积木已经使用互不冲突的空闲引脚，无需改动"
		a.status = a.batchPinNotice
		return true
	}
	a.pushUndoWithHistory("批量分配空闲引脚")
	applied, err := BatchAssignFreePins(a.proj, r, a.batchPinIDs, a.batchPinKey)
	if err != nil {
		a.batchPinError = err.Error()
		return false
	}
	a.batchPinResult = applied
	a.batchPinNotice = fmt.Sprintf("已为 %d 个积木分配互不冲突的空闲引脚", len(applied))
	a.status = a.batchPinNotice
	a.symDirty = true
	a.editSessionActive = false
	a.projectDirty = true
	a.invalidateProjectCaches()
	a.refreshBlockBuffersKeepLabel()
	return true
}

func (a *App) batchPinDialog(c *ui.Context, p palette) {
	if !a.batchPinOpen {
		return
	}
	ui.DialogBase(c, &a.batchPinOpen, func(backdrop, panel ui.Element) {
		backdrop.Background(ui.RGBA(0, 0, 0, 0.46))
		modalCard(c, panel, p, standardDialogW, standardDialogH)
		panel.Children(func() {
			if c.Shortcut(0, ui.KeyEscape) {
				a.cancelBatchPinDialog()
				a.redraw()
			}
			dialogHeader(c, p, "map-pin-line", "批量分配空闲引脚",
				fmt.Sprintf("为所选 %d 个积木按顺序挑选互不冲突的空闲引脚；原有重复/冲突引脚会重新排布。", len(a.batchPinIDs)),
				a.cancelBatchPinDialog)
			ui.Column(c).Grow(1).FillWidth().Padding(8, 20, 8, 20).Gap(9).Children(func() {
				r := a.proj.RoutineByID(a.batchPinRoutineID)
				blocks := BatchBlocksByIDs(r, a.batchPinIDs)
				chip := ChipByName(a.proj.Chip)
				chipName := a.proj.Chip
				if chip != nil {
					chipName = chip.Name
				}
				fieldMap := map[string]batchPinField{}
				opts := make([]string, 0, len(a.batchPinFields))
				for _, f := range a.batchPinFields {
					fieldMap[f.Key] = f
					opts = append(opts, batchPinPickLabel(f))
				}
				if _, ok := fieldMap[a.batchPinKey]; !ok && len(a.batchPinFields) > 0 {
					a.batchPinKey = a.batchPinFields[0].Key
				}
				curField := fieldMap[a.batchPinKey]
				if a.batchPinPick == "" || batchPinKeyFromPick(a.batchPinFields, a.batchPinPick) != a.batchPinKey {
					a.batchPinPick = batchPinPickLabel(curField)
				}
				ui.Column(c).FillWidth().Padding(10, 12).Gap(5).Radius(9).Background(p.Surface2).Border(1, p.Border).Children(func() {
					ui.Row(c).FillWidth().Gap(7).AlignItems(ui.Center).Children(func() {
						ui.Icon(c, remixIcon("map-pin-line")).FontSize(14).TextColor(p.Accent).Shrink(0)
						ui.Text(c, fmt.Sprintf("已选 %d 个积木 · 芯片 %s", len(blocks), chipName)).FontSize(11.8).Bold().TextColor(p.Text).Grow(1).SingleLine()
						badge(c, p, fmt.Sprintf("%d 类引脚参数", len(opts)), p.Accent, p.AccentSoft)
					})
					if len(a.batchPinFields) > 1 {
						sel := ui.Select(c, &a.batchPinPick, opts).FillWidth().FontSize(12.5).Label(T("选择要分配的引脚参数"))
						sel.OnChange(func() {
							if key := batchPinKeyFromPick(a.batchPinFields, a.batchPinPick); key != "" {
								a.batchPinKey = key
								a.batchPinError = ""
								a.batchPinNotice = ""
								a.batchPinResult = nil
							}
						})
					} else {
						ui.Text(c, "引脚参数："+batchPinPickLabel(curField)).FontSize(12).TextColor(p.Text2).SingleLine()
					}
				})
				snap := BatchSnapshotPin(r, a.batchPinIDs, a.batchPinKey)
				ui.Column(c).FillWidth().Gap(4).Children(func() {
					ui.Text(c, "当前占用").FontSize(10.8).TextColor(p.Text3).SingleLine()
					summary := "未设置"
					if len(snap.Values) > 0 && !(len(snap.Values) == 1 && strings.TrimSpace(snap.Values[0]) == "") {
						vals := make([]string, 0, len(snap.Values))
						for _, v := range snap.Values {
							if strings.TrimSpace(v) == "" {
								v = "（空）"
							}
							vals = append(vals, v)
						}
						if len(vals) > 6 {
							summary = strings.Join(vals[:6], " / ") + fmt.Sprintf(" 等 %d 种", len(vals))
						} else {
							summary = strings.Join(vals, " / ")
						}
					}
					if snap.Uniform && strings.TrimSpace(snap.Common) != "" {
						summary = snap.Common + "（全部一致）"
					} else if len(snap.Values) > 1 {
						summary = fmt.Sprintf("%d 种取值：%s", len(snap.Values), summary)
					}
					ui.Text(c, summary).FontSize(11.5).TextColor(p.Text2).Wrap()
					ui.Text(c, "按所选积木在画布中的顺序，自动避开其他模块已占用引脚、系统晶振/调试引脚和重复分配。").FontSize(10.5).TextColor(p.Text3).Wrap()
				})
				if len(a.batchPinResult) > 0 {
					ui.Column(c).FillWidth().Gap(4).Children(func() {
						ui.Text(c, "分配结果").FontSize(10.8).TextColor(p.Text3).SingleLine()
						ui.Scroll(c).FillWidth().Height(112).Children(func() {
							ui.Column(c).FillWidth().Gap(3).Children(func() {
								for _, item := range a.batchPinResult {
									before := strings.TrimSpace(item.Before)
									if before == "" {
										before = "（空）"
									}
									ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).Children(func() {
										ui.Text(c, fitRunes(item.BlockLabel, 24)).FontSize(11.2).TextColor(p.Text2).Grow(1).SingleLine()
										ui.Text(c, before+" → "+item.After).Font(monoFont).FontSize(11).TextColor(p.Accent).SingleLine()
									})
								}
							})
						})
					})
				}
				if a.batchPinNotice != "" {
					ui.Row(c).FillWidth().Gap(5).AlignItems(ui.Center).Children(func() {
						ui.Icon(c, remixIcon("checkbox-circle-line")).FontSize(13).TextColor(p.Accent).Shrink(0)
						ui.Text(c, a.batchPinNotice).FontSize(11).TextColor(p.Accent).Wrap().Grow(1)
					})
				}
				if a.batchPinError != "" {
					ui.Row(c).FillWidth().Gap(5).AlignItems(ui.Center).Children(func() {
						ui.Icon(c, remixIcon("error-warning-line")).FontSize(13).TextColor(p.Danger).Shrink(0)
						ui.Text(c, a.batchPinError).FontSize(11).TextColor(p.Danger).Wrap().Grow(1)
					})
				}
			})
			dialogFooterRow(c, p, func() {
				ui.Text(c, "可随时 Ctrl+Z 撤销").FontSize(10.5).TextColor(p.Text3).Grow(1).SingleLine()
				closeBtn := iconButton(c, "close-line", "关闭", "关闭批量分配引脚窗口")
				if closeBtn.Clicked() {
					a.cancelBatchPinDialog()
				}
				ok := primaryIconButton(c, "magic-line", "分配空闲引脚", "按画布顺序为所选积木分配互不冲突的空闲引脚")
				if ok.Clicked() {
					a.confirmBatchAssignPins()
				}
			})
		})
	})
}

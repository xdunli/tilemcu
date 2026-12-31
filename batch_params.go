package main

import (
	"fmt"
	"strings"
)

// BatchParamField describes one parameter shared by every block in the current
// multi-selection. Only common parameters are offered so applying a value can
// never invent a parameter on a block that does not use it.
type BatchParamField struct {
	Key     string
	Label   string
	Kind    string
	Def     ParamDef
	Options []string
	Value   string
	Mixed   bool
}

func batchDisplayParamValue(a *App, b *Block, pd ParamDef) string {
	val := ""
	if b != nil && b.Params != nil {
		val = b.Params[pd.Key]
	}
	if pd.Kind == "component" {
		if cid := ComponentIDFromChoice(val); cid != "" {
			return ComponentLabelByID(cid)
		}
	}
	if pd.Kind == "checkbox" {
		if parseBoolParam(val) {
			return "是"
		}
		return "否"
	}
	if pd.Kind == "routine" && a != nil && a.proj != nil {
		if r := a.proj.RoutineByID(val); r != nil {
			return r.Name
		}
		return ""
	}
	return val
}

// batchCommonParamFields computes the intersection of visible, non-locked
// parameter keys across the selected blocks, preserving the first block's
// display order.
func (a *App) batchCommonParamFields(r *Routine, ids []string) []BatchParamField {
	if a == nil || r == nil || len(ids) < 2 {
		return nil
	}
	blocks := make([]*Block, 0, len(ids))
	for _, id := range ids {
		if b := r.BlockByID(id); b != nil {
			blocks = append(blocks, b)
		}
	}
	if len(blocks) < 2 {
		return nil
	}
	var order []string
	common := map[string]ParamDef{}
	for i, b := range blocks {
		cur := map[string]ParamDef{}
		for _, pd := range a.visibleParams(b) {
			if pd.Locked || pd.Key == "" {
				continue
			}
			if _, exists := cur[pd.Key]; exists {
				continue
			}
			cur[pd.Key] = pd
		}
		if i == 0 {
			for _, pd := range a.visibleParams(b) {
				if pd.Locked || pd.Key == "" {
					continue
				}
				if _, exists := common[pd.Key]; exists {
					continue
				}
				order = append(order, pd.Key)
				common[pd.Key] = pd
			}
		} else {
			for key := range common {
				if _, ok := cur[key]; !ok {
					delete(common, key)
				}
			}
		}
	}
	if len(common) == 0 {
		return nil
	}
	chip := ChipByName(a.proj.Chip)
	fields := make([]BatchParamField, 0, len(order))
	for _, key := range order {
		pd, ok := common[key]
		if !ok {
			continue
		}
		firstVal := batchDisplayParamValue(a, blocks[0], pd)
		mixed := false
		for _, b := range blocks[1:] {
			if batchDisplayParamValue(a, b, pd) != firstVal {
				mixed = true
				break
			}
		}
		options := a.optionList(pd, chip)
		fields = append(fields, BatchParamField{
			Key:     key,
			Label:   pd.Label,
			Kind:    pd.Kind,
			Def:     pd,
			Options: append([]string(nil), options...),
			Value:   firstVal,
			Mixed:   mixed,
		})
	}
	return fields
}

func (a *App) openBatchParamDialog() {
	if a == nil || a.proj == nil || a.dialogBusy {
		return
	}
	r := a.currentRoutine()
	ids := a.selectedBlockIDsInOrder()
	if r == nil || len(ids) < 2 {
		a.status = "先在画布多选至少两个积木，再批量设置公共参数"
		a.toast("先在画布多选至少两个积木（可框选或按住 Ctrl 多选）")
		return
	}
	fields := a.batchCommonParamFields(r, ids)
	if len(fields) == 0 {
		a.status = "所选积木没有共同的公共参数可批量修改"
		a.toast("所选积木没有共同的公共参数")
		return
	}
	a.batchParamRoutineID = r.ID
	a.batchParamIDs = append([]string(nil), ids...)
	a.batchParamFields = fields
	a.batchParamBuffers = map[string]*string{}
	a.batchParamChecks = map[string]*bool{}
	a.batchParamChecked = make([]bool, len(fields))
	a.batchParamError = ""
	for i := range fields {
		val := fields[i].Value
		if isBatchSelectKind(fields[i].Kind) && len(fields[i].Options) > 0 && val == "" {
			val = fields[i].Options[0]
		}
		buf := new(string)
		*buf = val
		a.batchParamBuffers[fields[i].Key] = buf
		if fields[i].Kind == "checkbox" {
			chk := new(bool)
			*chk = parseBoolParam(val)
			a.batchParamChecks[fields[i].Key] = chk
		}
	}
	a.batchParamOpen = true
	a.redraw()
}

func isBatchSelectKind(kind string) bool {
	switch kind {
	case "select", "pin", "module", "routine", "component":
		return true
	}
	return false
}

func (a *App) cancelBatchParamDialog() {
	a.batchParamOpen = false
	a.batchParamError = ""
}

func (a *App) confirmBatchParams() bool {
	if a == nil || a.proj == nil || !a.batchParamOpen {
		return false
	}
	r := a.proj.RoutineByID(a.batchParamRoutineID)
	if r == nil {
		a.batchParamError = "原画布已不存在，无法应用批量修改"
		return false
	}
	blocks := make([]*Block, 0, len(a.batchParamIDs))
	for _, id := range a.batchParamIDs {
		if b := r.BlockByID(id); b != nil {
			blocks = append(blocks, b)
		}
	}
	if len(blocks) == 0 {
		a.batchParamError = "所选积木已不存在"
		return false
	}
	applied := make([]BatchParamField, 0, len(a.batchParamFields))
	for i := range a.batchParamFields {
		if i >= len(a.batchParamChecked) || !a.batchParamChecked[i] {
			continue
		}
		f := a.batchParamFields[i]
		buf := a.batchParamBuffers[f.Key]
		if buf == nil {
			continue
		}
		if isBatchSelectKind(f.Kind) && len(f.Options) > 0 && strings.TrimSpace(*buf) == "" {
			a.batchParamError = "参数「" + f.Label + "」需要选择一个值"
			return false
		}
		applied = append(applied, f)
	}
	if len(applied) == 0 {
		a.batchParamError = "请先勾选至少一个要统一修改的参数"
		return false
	}
	chip := ChipByName(a.proj.Chip)
	a.pushUndoWithHistory(fmt.Sprintf("批量修改 %d 个积木的 %d 项参数", len(blocks), len(applied)))
	appliedLabels := make([]string, 0, len(applied))
	for _, f := range applied {
		appliedLabels = append(appliedLabels, f.Label)
		for _, b := range blocks {
			pd := f.Def
			for _, cand := range a.visibleParams(b) {
				if cand.Key == f.Key {
					pd = cand
					break
				}
			}
			if pd.Locked {
				continue
			}
			buf := a.batchParamBuffers[f.Key]
			if buf == nil {
				continue
			}
			val := *buf
			switch pd.Kind {
			case "routine":
				val = strings.TrimSpace(val)
				id := ""
				for _, rr := range a.proj.Routines {
					if rr.ID != r.ID && rr.Name == val {
						id = rr.ID
						break
					}
				}
				val = id
			case "component":
				if cid := ComponentIDFromChoice(val); cid != "" {
					val = cid
				}
			}
			val = normalizeParamValue(pd, val, chip, a.proj, r)
			if b.Params == nil {
				b.Params = map[string]string{}
			}
			b.Params[pd.Key] = val
			NormalizeBlockParams(b, chip, a.proj, r)
			if b.Type == "oled.image" && pd.Key != "instance" && pd.Key != "symbol" {
				RefreshOLEDImageBlock(b)
			}
		}
	}
	a.invalidateProjectCaches()
	a.symDirty = true
	a.projectDirty = true
	a.editSessionActive = false
	a.batchParamOpen = false
	a.batchParamError = ""
	a.refreshBlockBuffersKeepLabel()
	a.status = fmt.Sprintf("已批量修改 %d 个积木的 %d 项参数：%s", len(blocks), len(applied), strings.Join(appliedLabels, "、"))
	return true
}

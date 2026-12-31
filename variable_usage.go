package main

import (
	"fmt"
	"sort"
)

// VariableReference points at one block parameter that references a declared
// project variable. It powers the usage count and "locate references" action
// in the variable panel.
type VariableReference struct {
	RoutineID   string `json:"routineId"`
	RoutineName string `json:"routineName"`
	BlockID     string `json:"blockId"`
	BlockLabel  string `json:"blockLabel"`
	ParamKey    string `json:"paramKey"`
	Value       string `json:"value"`
}

// stringHasCIdentToken reports whether s contains name as a standalone C
// identifier token (so "temp" does not match "temp1" or "my_temp").
func stringHasCIdentToken(s, name string) bool {
	if s == "" || name == "" {
		return false
	}
	for i := 0; i < len(s); {
		if !isCIdentStartByte(s[i]) {
			i++
			continue
		}
		j := i + 1
		for j < len(s) && isCIdentPartByte(s[j]) {
			j++
		}
		if s[i:j] == name {
			return true
		}
		i = j
	}
	return false
}

// variableReferences scans every block parameter that may hold a variable
// reference, using the same field rules as variable rename so the usage count
// matches what renaming would update.
func variableReferences(p *Project, name string) []VariableReference {
	if p == nil || name == "" {
		return nil
	}
	var refs []VariableReference
	for _, r := range p.Routines {
		if r == nil {
			continue
		}
		for _, b := range r.Blocks {
			if b == nil || b.Params == nil {
				continue
			}
			keys := make([]string, 0, len(b.Params))
			for k := range b.Params {
				keys = append(keys, k)
			}
			sort.Strings(keys)
			for _, k := range keys {
				v := b.Params[k]
				if !variableRenameParamMayHoldReference(b.Type, k, v, name) {
					continue
				}
				if !stringHasCIdentToken(v, name) {
					continue
				}
				refs = append(refs, VariableReference{
					RoutineID:   r.ID,
					RoutineName: r.Name,
					BlockID:     b.ID,
					BlockLabel:  BlockLabel(b, p),
					ParamKey:    k,
					Value:       v,
				})
			}
		}
	}
	return refs
}

// variableReferenceSummary returns a short label for the variable panel.
func variableReferenceSummary(count int) string {
	if count <= 0 {
		return "未引用"
	}
	return fmt.Sprintf("%d 处引用", count)
}

// locateVariableReferences selects the blocks that reference name. It prefers
// references in the current routine; when there are none it jumps to the first
// routine that uses the variable. Returns the number of selected blocks.
func (a *App) locateVariableReferences(name string) int {
	if a == nil || a.proj == nil {
		return 0
	}
	refs := variableReferences(a.proj, name)
	if len(refs) == 0 {
		a.status = "变量 " + name + " 暂未被积木引用"
		return 0
	}
	targetRoutineID := a.curRoutineID
	ids := map[string]bool{}
	firstID := ""
	for _, ref := range refs {
		if ref.RoutineID != targetRoutineID {
			continue
		}
		ids[ref.BlockID] = true
		if firstID == "" {
			firstID = ref.BlockID
		}
	}
	if len(ids) == 0 {
		targetRoutineID = refs[0].RoutineID
		for _, ref := range refs {
			if ref.RoutineID != targetRoutineID {
				continue
			}
			ids[ref.BlockID] = true
			if firstID == "" {
				firstID = ref.BlockID
			}
		}
	}
	r := a.proj.RoutineByID(targetRoutineID)
	if r == nil || firstID == "" {
		a.status = "变量引用的画布已不存在"
		return 0
	}
	if a.curRoutineID != targetRoutineID {
		a.curRoutineID = targetRoutineID
		a.syncEditors()
	}
	a.selectedBlockID = firstID
	a.selectedBlockIDs = ids
	a.selectedEdgeID = ""
	a.selectedEdgeIDs = map[string]bool{}
	a.centerTab = 0
	a.pendingFit = false
	a.refreshBlockBuffers()
	if b := r.BlockByID(firstID); b != nil {
		if a.canvasW > 0 && a.canvasH > 0 && a.zoom > 0 {
			cx, cy := blockCenter(b)
			a.panX = a.canvasW/2 - cx*a.zoom
			a.panY = a.canvasH/2 - cy*a.zoom
		}
		if len(ids) > 1 {
			a.status = fmt.Sprintf("已选中引用变量 %s 的 %d 个积木（画布：%s）", name, len(ids), r.Name)
		} else {
			a.status = fmt.Sprintf("已定位到变量 %s 的引用：%s · %s", name, r.Name, BlockLabel(b, a.proj))
		}
	}
	return len(ids)
}

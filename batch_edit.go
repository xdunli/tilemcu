package main

import (
	"fmt"
	"strings"
)

// Similar-block selection and batch free-pin allocation.
//
// Together with the existing multi-selection parameter editor, these helpers
// let a user right-click one sensor, select every peer of the same type/model,
// then either edit shared parameters in one shot or pack all of their pins onto
// distinct free pins without hand-checking conflicts.

// similarBlockKey groups blocks that represent the same kind of hardware or
// operation. Model-specific blocks already carry a unique Type; generic
// component/module blocks additionally compare their chosen component/model.
func similarBlockKey(b *Block) string {
	if b == nil {
		return ""
	}
	key := b.Type
	def := BlockDefByType(b.Type)
	if def != nil && def.OpType != "" {
		if def.ModelKind == "component" {
			if def.FamilyID != "" {
				key += "|c=" + def.FamilyID
			}
			if def.ModelName != "" {
				key += "|m=" + def.ModelName
			}
		} else if def.ModelKind == "module" && def.ModelName != "" {
			key += "|mod=" + def.ModelName
		}
		return key
	}
	if b.Params == nil {
		return key
	}
	switch {
	case strings.HasPrefix(b.Type, "component."):
		if c := strings.TrimSpace(b.Params["component"]); c != "" {
			key += "|c=" + c
		}
		if m := strings.TrimSpace(b.Params["model"]); m != "" {
			key += "|m=" + m
		}
	case strings.HasPrefix(b.Type, "module."):
		if m := strings.TrimSpace(b.Params["module"]); m != "" {
			key += "|mod=" + m
		}
	}
	return key
}

// SelectSimilarBlockIDs returns every block in the routine matching sourceID's
// block type / component / model, preserving the routine's block order.
func SelectSimilarBlockIDs(r *Routine, sourceID string) []string {
	if r == nil {
		return nil
	}
	src := r.BlockByID(sourceID)
	if src == nil {
		return nil
	}
	want := similarBlockKey(src)
	ids := make([]string, 0, 4)
	for _, b := range r.Blocks {
		if b != nil && similarBlockKey(b) == want {
			ids = append(ids, b.ID)
		}
	}
	return ids
}

// BatchBlocksByIDs returns selected blocks in routine order, skipping missing
// IDs and duplicates.
func BatchBlocksByIDs(r *Routine, ids []string) []*Block {
	if r == nil || len(ids) == 0 {
		return nil
	}
	set := make(map[string]bool, len(ids))
	for _, id := range ids {
		if strings.TrimSpace(id) != "" {
			set[id] = true
		}
	}
	out := make([]*Block, 0, len(set))
	for _, b := range r.Blocks {
		if b != nil && set[b.ID] {
			out = append(out, b)
		}
	}
	return out
}

func blockSupportsParamKey(b *Block, key string) bool {
	if b == nil || key == "" {
		return false
	}
	if def := BlockDefByType(b.Type); def != nil {
		for _, pd := range def.Params {
			if pd.Key == key && !pd.Locked {
				return true
			}
		}
	}
	if b.Params != nil {
		if _, ok := b.Params[key]; ok {
			return true
		}
	}
	return false
}

// BatchPinSnapshot describes current values of one pin parameter across a
// selection. Values is deduplicated in routine order.
type BatchPinSnapshot struct {
	Values  []string
	Uniform bool
	Common  string
}

func BatchSnapshotPin(r *Routine, ids []string, key string) BatchPinSnapshot {
	snap := BatchPinSnapshot{Values: []string{}}
	if key == "" {
		return snap
	}
	seen := map[string]bool{}
	for _, b := range BatchBlocksByIDs(r, ids) {
		if !blockSupportsParamKey(b, key) {
			continue
		}
		val := ""
		if b.Params != nil {
			val = b.Params[key]
		}
		if !seen[val] {
			seen[val] = true
			snap.Values = append(snap.Values, val)
		}
	}
	snap.Uniform = len(snap.Values) == 1
	if snap.Uniform {
		snap.Common = snap.Values[0]
	}
	return snap
}

// BatchPinAssignment records one automatic free-pin allocation.
type BatchPinAssignment struct {
	BlockID    string `json:"blockId"`
	BlockLabel string `json:"blockLabel"`
	Field      string `json:"field"`
	Before     string `json:"before"`
	After      string `json:"after"`
}

// BatchAssignFreePins assigns each selected block that supports key a distinct
// currently-free pin on the active chip, in routine order. Pins previously used
// by the selected blocks' own key are released first so re-running the action
// cleanly re-packs the selection. All pins are planned before mutating the
// project, so running out of free pins leaves the project unchanged.
func BatchAssignFreePins(p *Project, r *Routine, ids []string, key string) ([]BatchPinAssignment, error) {
	if p == nil || r == nil {
		return nil, fmt.Errorf("当前没有可编辑的工程")
	}
	key = strings.TrimSpace(key)
	if key == "" {
		return nil, fmt.Errorf("请选择要分配的引脚参数")
	}
	if !isPinParamField(key) {
		return nil, fmt.Errorf("参数 %q 不是引脚参数，不能自动分配空闲引脚", key)
	}
	chip := ChipByName(p.Chip)
	if chip == nil {
		return nil, fmt.Errorf("无法识别当前芯片：%s", p.Chip)
	}
	blocks := BatchBlocksByIDs(r, ids)
	eligible := make([]*Block, 0, len(blocks))
	for _, b := range blocks {
		if blockSupportsParamKey(b, key) {
			eligible = append(eligible, b)
		}
	}
	if len(eligible) == 0 {
		return nil, fmt.Errorf("所选积木没有参数 %q", key)
	}

	selected := map[string]bool{}
	for _, b := range eligible {
		selected[b.ID] = true
	}
	used := map[string]bool{}
	for _, use := range collectPinUses(p) {
		if selected[use.BlockID] && strings.EqualFold(strings.TrimSpace(use.Field), key) {
			continue // this field is being reassigned
		}
		if pin := pinNorm(use.Pin); pin != "" {
			used[pin] = true
		}
	}

	planned := make([]BatchPinAssignment, 0, len(eligible))
	for _, b := range eligible {
		before := ""
		if b.Params != nil {
			before = b.Params[key]
		}
		next := pickFreePin(chip, key, used)
		if next == "" {
			return nil, fmt.Errorf("当前芯片 %s 没有足够的空闲引脚（还需要为 %q 分配，已无可用引脚）", chip.Name, BlockLabel(b, p))
		}
		used[pinNorm(next)] = true
		planned = append(planned, BatchPinAssignment{
			BlockID: b.ID, BlockLabel: BlockLabel(b, p), Field: key, Before: before, After: next,
		})
	}

	for i, assign := range planned {
		b := eligible[i]
		if b.Params == nil {
			b.Params = map[string]string{}
		}
		before := assign.Before
		if strings.TrimSpace(b.Label) != "" && strings.TrimSpace(before) != "" {
			if next, ok := replacePinToken(b.Label, before, assign.After); ok {
				b.Label = next
			}
		}
		b.Params[key] = assign.After
		NormalizeBlockParams(b, chip, p, r)
	}
	return planned, nil
}

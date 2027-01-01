//go:build js && !codegen_worker && !import_worker && !ai_worker

package main

import (
	"encoding/json"
	"errors"
	"fmt"
)

// applyGapPartsLazyChunk parses the gap_parts lazy chunk and installs the
// 7500-row real-device parts catalog. The chunk is either a bare []PartSpec
// array (assets/lazy/gap_parts.json) or {"parts":[...]}; both are accepted so
// chunkgen can stay format-agnostic. Only the main page WASM build compiles
// the parts catalog, so this helper is only built for it.
func applyGapPartsLazyChunk(raw []byte) error {
	var parts []PartSpec
	var asArray []PartSpec
	if err := json.Unmarshal(raw, &asArray); err == nil {
		parts = asArray
	} else {
		var wrapped struct {
			Parts []PartSpec `json:"parts"`
		}
		if err2 := json.Unmarshal(raw, &wrapped); err2 != nil {
			return fmt.Errorf("解析器件目录失败：%w", err2)
		}
		parts = wrapped.Parts
	}
	if len(parts) == 0 {
		return errors.New("器件目录内容为空")
	}
	applyGapPartsData(parts)
	return nil
}

// applyGapPartsV2LazyChunk parses the second-batch 9,000-row real-device parts
// chunk and appends it to the first-batch catalog without disturbing the
// legacy 7,500-row chunk assertions.
func applyGapPartsV2LazyChunk(raw []byte) error {
	var parts []PartSpec
	var asArray []PartSpec
	if err := json.Unmarshal(raw, &asArray); err == nil {
		parts = asArray
	} else {
		var wrapped struct {
			Parts []PartSpec `json:"parts"`
		}
		if err2 := json.Unmarshal(raw, &wrapped); err2 != nil {
			return fmt.Errorf("解析第二批器件目录失败：%w", err2)
		}
		parts = wrapped.Parts
	}
	if len(parts) == 0 {
		return errors.New("第二批器件目录内容为空")
	}
	applyGapPartsV2Data(parts)
	return nil
}

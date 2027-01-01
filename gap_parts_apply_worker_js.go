//go:build js && (codegen_worker || import_worker || ai_worker)

package main

import "encoding/json"

// applyGapPartsLazyChunk is a safe no-op for the WASM codegen/import workers.
// Those worker builds do not include parts_catalog.go (no PartSpec, partsDB or
// applyGapPartsData), and they never request the gap_parts chunk. Accept the
// bytes (validating they are JSON) and discard so the shared applyLazyAssetChunk
// switch still compiles and behaves harmlessly.
func applyGapPartsLazyChunk(raw []byte) error {
	if len(raw) == 0 {
		return nil
	}
	var probe json.RawMessage
	return json.Unmarshal(raw, &probe)
}

// applyGapPartsV2LazyChunk is the worker-build no-op counterpart for the
// second-batch parts chunk.
func applyGapPartsV2LazyChunk(raw []byte) error {
	if len(raw) == 0 {
		return nil
	}
	var probe json.RawMessage
	return json.Unmarshal(raw, &probe)
}

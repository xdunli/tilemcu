//go:build js

package app

// ensureGapPartsV3Loaded is a no-op in browser/worker builds: the v3 rows are
// supplied at runtime through ApplyGapPartsV3JSON when the lazy chunk is
// applied, so the wasm binary does not embed assets/parts-gap-v3.tsv.
func ensureGapPartsV3Loaded() {}

// ensureGapPartsV4Loaded is a no-op in browser/worker builds: the v4 rows are
// supplied at runtime through ApplyGapPartsV4JSON when the lazy chunk is
// fetched, so there is no embedded TSV to parse.
func ensureGapPartsV4Loaded() {}

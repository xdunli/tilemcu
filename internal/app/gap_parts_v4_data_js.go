//go:build js

package app

// ensureGapPartsV4Loaded is a no-op in browser/worker builds: the v4 rows are
// supplied at runtime through ApplyGapPartsV4JSON when the lazy chunk is
// fetched, so there is no embedded TSV to parse.
func ensureGapPartsV4Loaded() {}

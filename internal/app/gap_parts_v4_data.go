//go:build !js

package app

import (
	"sync"
)

// Native builds read resources/catalogs/parts-gap-v4.tsv.gz (the same rows as
// assets/lazy/gap_parts_v4.json). This is the sole declaration of
// gapPartsV4TSV; the browser build loads the JSON chunk instead.
var gapPartsV4TSV = mustDesktopResourceText("catalogs/parts-gap-v4.tsv.gz")

var gapPartsV4Once sync.Once

// ensureGapPartsV4Loaded parses the embedded v4 TSV exactly once.
func ensureGapPartsV4Loaded() {
	gapPartsV4Once.Do(func() {
		parts := parseGapPartsV4TSV(gapPartsV4TSV)
		if err := installGapPartsV4(parts); err != nil {
			panic("invalid embedded assets/parts-gap-v4.tsv: " + err.Error())
		}
	})
}

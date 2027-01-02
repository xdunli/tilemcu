//go:build !js

package app

import (
	"sync"
)

// Native builds read resources/catalogs/parts-gap-v3.tsv.gz (the same 12,060
// rows as assets/lazy/gap_parts_v3.json). This is the sole declaration of
// gapPartsV3TSV; the browser build loads the JSON chunk instead.
var gapPartsV3TSV = mustDesktopResourceText("catalogs/parts-gap-v3.tsv.gz")

var gapPartsV3Once sync.Once

// ensureGapPartsV3Loaded parses the embedded v3 TSV exactly once.
func ensureGapPartsV3Loaded() {
	gapPartsV3Once.Do(func() {
		parts := parseGapPartsV3TSV(gapPartsV3TSV)
		if err := installGapPartsV3(parts); err != nil {
			panic("invalid embedded assets/parts-gap-v3.tsv: " + err.Error())
		}
	})
}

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

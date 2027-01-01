//go:build !js

package main

// loadPartsCatalog (native) parses the embedded parts-gap.tsv exactly once.
// Browser builds override this in parts_catalog_js.go and load the data from
// the lazy gap_parts chunk instead.
func loadPartsCatalog() {
	partsOnce.Do(func() {
		// 第一批 7,500 条 + 第二批 9,000 条真实器件目录；保持原有顺序不变。
		partsDB = append(parseGapPartsTSV(gapPartsTSV), parseGapPartsTSV(gapPartsV2TSV)...)
		reindexParts()
	})
}

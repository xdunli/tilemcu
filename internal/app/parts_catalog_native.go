//go:build !js

package app

// loadPartsCatalog (native) parses the embedded parts-gap.tsv exactly once.
// Browser builds override this in parts_catalog_js.go and load the data from
// the lazy gap_parts chunk instead.
func loadPartsCatalog() {
	partsOnce.Do(func() {
		// 第一批 7,500 条 + 第二批 9,000 条真实器件目录；保持原有顺序不变。
		partsDB = append(parseGapPartsTSV(gapPartsTSV), parseGapPartsTSV(gapPartsV2TSV)...)
		// 第三批 11,242 条通过 gap_parts_v3_parse.go 的 23 列解析器载入，
		// 保留 typeClass/driverStatus/blockedReason/officialDocStatus 字段。
		partsDB = append(partsDB, parseGapPartsV3TSV(gapPartsV3TSV)...)
		// 第四批 10,309 条真实器件目录（N_EXPANSION_V4，2026-12-28）通过 qq解析器载入。
		partsDB = append(partsDB, parseGapPartsV4TSV(gapPartsV4TSV)...)
		reindexParts()
	})
}

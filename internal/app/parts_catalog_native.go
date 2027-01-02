//go:build !js

package app

// loadPartsCatalog (native) parses the embedded parts-gap.tsv exactly once.
// Browser builds override this in parts_catalog_js.go and load the data from
// the lazy gap_parts chunk instead.
func loadPartsCatalog() {
	partsOnce.Do(func() {
		// Decode the embedded catalogue TSVs lazily: package init no longer
		// reads/gunzips ~30 MB of parts data when the UI only needs a project.
		ensureGapPartsResources()
		// 第一批 7,500 条 + 第二批 9,000 条 + 第三批 11,242 条 + 第四批 10,309 条：
		// 一次性预分配最终容量并直接追加到 partsDB，避免每批先各自分配再被
		// append 复制扩容（启动阶段可省下数十 MB 临时分配与 GC 压力）。
		partsDB = make([]PartSpec, 0, 39000)
		// 第一批 7,500 条 + 第二批 9,000 条真实器件目录；保持原有顺序不变。
		partsDB = parseGapPartsTSVInto(partsDB, gapPartsCatalogTSV)
		partsDB = parseGapPartsTSVInto(partsDB, gapPartsV2TSV)
		// 第三批 11,242 条通过 gap_parts_v3_parse.go 的 23 列解析器载入，
		// 保留 typeClass/driverStatus/blockedReason/officialDocStatus 字段。
		partsDB = parseGapPartsV3TSVInto(partsDB, gapPartsV3TSV)
		// 第四批 10,309 条真实器件目录（N_EXPANSION_V4，2026-12-28）通过 qq解析器载入。
		partsDB = parseGapPartsV4TSVInto(partsDB, gapPartsV4TSV)
		reindexParts()
	})
}

//go:build js

package main

// loadPartsCatalog (js) must never try to parse the native TSV (gapPartsTSV is
// empty on the browser build). Instead it exposes the parts set only after the
// gap_parts lazy chunk has been applied via applyGapPartsData. Before that the
// catalog is empty and callers either render a "loading" state or trigger
// requestBrowserAsset(lazyAssetKindGapParts).
func loadPartsCatalog() {
	partsOnce.Do(func() {
		if len(gapPartsCatalogData) > 0 {
			partsDB = gapPartsCatalogData
			reindexParts()
		}
	})
}

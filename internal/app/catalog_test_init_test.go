package app

// Production builds load the large chip/parts catalogues lazily (see
// ensureChipCatalogReady / loadPartsCatalog). Unit tests run against the full
// embedded catalogues like before, so initialize them once before any test.
func init() {
	ensureChipCatalogReady()
	loadPartsCatalog()
}

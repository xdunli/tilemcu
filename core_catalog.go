package main

// coreCatalogPayload is the lazily loaded core catalog shared by the browser
// build (and used by the native sync test to serialize the same data).
type coreCatalogPayload struct {
	Blocks  []*BlockDef  `json:"blocks"`
	Chips   []*ChipSpec  `json:"chips"`
	Modules []ModuleSpec `json:"modules"`
}

func coreCatalogSnapshot() coreCatalogPayload {
	return coreCatalogPayload{
		Blocks:  blockDefs,
		Chips:   chipDB,
		Modules: moduleDB,
	}
}

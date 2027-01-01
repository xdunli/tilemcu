package main

// coreCatalogPayload is the lazily loaded core catalog shared by the browser
// build (and used by the native sync test to serialize the same data).
type coreCatalogPayload struct {
	Blocks           []*BlockDef       `json:"blocks"`
	Chips            []*ChipSpec       `json:"chips"`
	Modules          []ModuleSpec      `json:"modules"`
	Components       []ComponentSpec   `json:"components"`
	ComponentAliases map[string]string `json:"componentAliases,omitempty"`
}

// coreCatalogSnapshot serializes the native catalog data into the payload that
// the browser build preloads. componentDB is normally built in another init()
// (components.go); build it lazily here when it is still empty so the sync test
// and any early caller always see the full 152-entry component catalog instead
// of an empty browser set.
func coreCatalogSnapshot() coreCatalogPayload {
	if len(componentDB) == 0 {
		componentDB = buildComponents()
	}
	return coreCatalogPayload{
		Blocks:           blockDefs,
		Chips:            chipDB,
		Modules:          moduleDB,
		Components:       componentDB,
		ComponentAliases: componentAliasMap(),
	}
}

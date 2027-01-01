package app

import "tilemcu/internal/catalog"

// Catalog data types live in internal/catalog; historical names stay aliases so
// the editor, code generators and workers share one definition.
type (
	ChipSpec      = catalog.ChipSpec
	ModuleSpec    = catalog.ModuleSpec
	ComponentSpec = catalog.ComponentSpec
	PartSpec      = catalog.PartSpec
)

const DefaultChipName = catalog.DefaultChipName

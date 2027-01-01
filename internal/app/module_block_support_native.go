//go:build !js || codegen_worker || ai_worker

package app

import (
	"tilemcu/internal/catalog"
	"tilemcu/internal/drivers"
)

func moduleModelBlocksAvailable(m ModuleSpec) bool {
	return drivers.ModuleModelBlocksAvailable(catalog.ModuleSpec(m))
}

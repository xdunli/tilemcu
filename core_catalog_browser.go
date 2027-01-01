//go:build js

package main

import (
	"encoding/json"
	"errors"
	"strings"
)

var (
	preloadedCoreCatalog    *coreCatalogPayload
	preloadedCoreCatalogErr error
)

// loadPreloadedCoreCatalog parses the core_catalog chunk that index.html
// preloads in parallel with tilemcu.wasm and exposes before go.run().
func loadPreloadedCoreCatalog() *coreCatalogPayload {
	if preloadedCoreCatalog != nil || preloadedCoreCatalogErr != nil {
		return preloadedCoreCatalog
	}
	raw := readPreloadedCoreCatalogText()
	if strings.TrimSpace(raw) == "" {
		preloadedCoreCatalogErr = errors.New("core_catalog chunk was not preloaded")
		return nil
	}
	var payload coreCatalogPayload
	if err := json.Unmarshal([]byte(raw), &payload); err != nil {
		preloadedCoreCatalogErr = err
		return nil
	}
	if len(payload.Blocks) == 0 || len(payload.Chips) == 0 || len(payload.Modules) == 0 {
		preloadedCoreCatalogErr = errors.New("core_catalog chunk is incomplete")
		return nil
	}
	preloadedCoreCatalog = &payload
	return preloadedCoreCatalog
}

func buildBlockDefs() []*BlockDef {
	if p := loadPreloadedCoreCatalog(); p != nil {
		return p.Blocks
	}
	return nil
}

func buildChips() []*ChipSpec {
	if p := loadPreloadedCoreCatalog(); p != nil {
		return p.Chips
	}
	return nil
}

func buildModules() []ModuleSpec {
	if p := loadPreloadedCoreCatalog(); p != nil {
		return p.Modules
	}
	return nil
}

// preloadedComponentsOverride (js) returns the 152 component families
// (including the 32 gap_parts sensor families and 19 gap families) parsed from
// the preloaded core_catalog chunk. components.go's buildComponents consults
// this hook first so the browser component catalog matches the desktop catalog
// instead of the native-only builders (gap_catalog_data.go / gap_parts_*.go are
// !js and would otherwise leave the browser component set incomplete).
func preloadedComponentsOverride() []ComponentSpec {
	if p := loadPreloadedCoreCatalog(); p != nil {
		return p.Components
	}
	return nil
}

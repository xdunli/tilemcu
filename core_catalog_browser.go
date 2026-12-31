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

//go:build js

package app

// Browser builds carry only the editor shell. The complete 152-family
// component catalog is loaded from the external core_catalog chunk in parallel
// with tilemcu.wasm (see core_catalog_browser.go), so adding or editing sensor
// and component families only changes data chunks, never tilemcu.wasm or the
// lazily loaded Web Worker WASM modules.
func buildComponents() []ComponentSpec {
	if p := loadPreloadedCoreCatalog(); p != nil && len(p.Components) > 0 {
		return p.Components
	}
	return nil
}

// componentAliasMap is only serialized by the native core-catalog sync test.
// JS builds already receive the serialized aliases inside core_catalog.json.
func componentAliasMap() map[string]string { return nil }

// componentDriverAliasFor resolves a component's driver alias from the
// external core_catalog payload instead of compiling the desktop-only
// components_extra.go tables into web WASM.
func componentDriverAliasFor(id string) (string, bool) {
	p := loadPreloadedCoreCatalog()
	if p == nil {
		return "", false
	}
	alias, ok := p.ComponentAliases[id]
	return alias, ok
}

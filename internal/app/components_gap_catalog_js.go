//go:build js

package app

// gap_catalog_data.go is native-only (!js); keep the browser component catalog
// at its original size with a no-op extension hook.
func appendGapCatalogComponents(out []ComponentSpec) []ComponentSpec {
	return out
}

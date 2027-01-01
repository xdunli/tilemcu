//go:build js && !codegen_worker && !ai_worker

package app

import "strings"

// Browser shell does not link the native driver package; mirror the
// metadata-only visibility rules here so catalog-only / blocked models do not
// expose empty blocks in the web palette either.
func moduleModelBlocksAvailable(m ModuleSpec) bool {
	p := strings.ToLower(strings.TrimSpace(m.Profile))
	switch p {
	case "none", "gap_spi", "pan3029", "pan3031", "pan3060", "cmt2300", "si446x":
		return false
	}
	if m.Category == "wired_bus" && p == "generic_at" {
		return false
	}
	if m.Category == "wifi6" && p == "generic_spi" {
		return false
	}
	return true
}

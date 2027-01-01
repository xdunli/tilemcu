//go:build !js || codegen_worker || ai_worker

package drivers

import (
	"strings"
	"tilemcu/internal/catalog"
)

// ModuleModelBlocksAvailable reports whether a module should expose its
// model-specific operation blocks in the palette. Catalog-only / disabled /
// explicitly blocked drivers keep their metadata for searching, pin planning
// and legacy project compatibility, but must not present no-op blocks to users.
func ModuleModelBlocksAvailable(m catalog.ModuleSpec) bool {
	p := strings.ToLower(strings.TrimSpace(m.Profile))
	switch p {
	case "none", "gap_spi", "pan3029", "pan3031", "pan3060", "cmt2300", "si446x":
		return false
	}
	if m.Category == "wired_bus" && p == "generic_at" {
		// USB-UART bridges / RS232 level shifters are not AT-command devices.
		return false
	}
	if m.Category == "wifi6" && p == "generic_spi" {
		// SDIO / bare Wi-Fi 6 SoC modules have no host AT/register driver yet.
		return false
	}
	if m.Category == "lora" || m.Category == "sub1g" {
		if t3FamilyInfo[t3ModuleFamily(m)].Status == "blocked" {
			return false
		}
	}
	if strings.Contains(m.Summary, "缺口目录") {
		switch m.Category {
		case "wifi", "ble", "cellular", "gnss", "zigbee", "nfc_rfid":
			if t2FamilyInfo[t2ModuleFamily(m)].Status != "at_verified" {
				return false
			}
		}
	}
	return true
}

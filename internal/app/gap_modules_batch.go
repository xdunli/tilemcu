//go:build !js

package app

import (
	"encoding/json"
	"strings"
)

// Gap modules v3: verified wireless/wired modules batch (2026-12-28).
// Source of truth: assets/lazy/gap_modules_v3.json (no duplicates with v1/v2 names).
// Real drivers in this batch reuse existing proven register-level drivers where protocol matches:
//   - W5500/W5100S -> Profile w5x00, handled by writeW5x00Driver (module_drivers_sub1g_wired.go)
//   - MCP2515/MCP25625 -> Profile mcp2515, handled by writeMCP2515Driver (module_drivers_sub1g_wired.go)
//
// New real AT driver in this batch:
//   - RUI3/LoRa-E5 LoRaWAN -> Profile rui3_lorawan_at, handled by writeRUI3LoRaWANDriver (module_drivers_v3.go)
//
// Modules that cannot be honestly driver-backed are kept as Profile "none" with explicit blocked reason.
var gapModulesV3JSON = mustDesktopResourceText("catalogs/gap_modules_v3.json.gz")

var gapModulesV3 = decodeGapModulesV3(gapModulesV3JSON)

func decodeGapModulesV3(data string) []ModuleSpec {
	var raw []struct {
		Name, Slug, Vendor, VendorEN, Category, CategoryName, Interface, Chip, Profile, Frequency, DriverDir, Summary string
		OfficialSDK, OfficialURL, UsageNote, Protocol                                                                 string
		Aliases                                                                                                       []string
	}
	if err := json.Unmarshal([]byte(data), &raw); err != nil {
		panic("invalid gap_modules_v3.json: " + err.Error())
	}
	out := make([]ModuleSpec, 0, len(raw))
	for _, r := range raw {
		out = append(out, ModuleSpec{
			Name: r.Name, Slug: r.Slug, Vendor: r.Vendor, VendorEN: r.VendorEN,
			Category: r.Category, CategoryName: r.CategoryName, Interface: r.Interface,
			Chip: r.Chip, Profile: r.Profile, Frequency: r.Frequency,
			DriverDir: r.DriverDir, Summary: r.Summary,
			OfficialSDK: r.OfficialSDK, OfficialURL: r.OfficialURL,
			UsageNote: r.UsageNote, Protocol: r.Protocol, Aliases: r.Aliases,
		})
	}
	return out
}

// GapModulesV3 returns the v3 module batch (copy).
func GapModulesV3() []ModuleSpec {
	out := make([]ModuleSpec, len(gapModulesV3))
	copy(out, gapModulesV3)
	return out
}

// appendGapModulesV3 appends v3 modules after existing module DB entries,
// deduping by Name/Slug (case-insensitive). Not wired into buildModules() by
// default to avoid changing existing build behavior; call explicitly when needed.
func appendGapModulesV3(out []ModuleSpec) []ModuleSpec {
	seenName := map[string]bool{}
	seenSlug := map[string]bool{}
	for _, m := range out {
		seenName[strings.ToLower(m.Name)] = true
		seenSlug[strings.ToLower(m.Slug)] = true
	}
	for _, m := range gapModulesV3 {
		key := strings.ToLower(m.Name)
		slug := strings.ToLower(m.Slug)
		if seenName[key] || seenSlug[slug] {
			continue
		}
		seenName[key] = true
		seenSlug[slug] = true
		out = append(out, m)
	}
	return out
}

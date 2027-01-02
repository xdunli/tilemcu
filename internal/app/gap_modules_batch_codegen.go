//go:build !js || codegen_worker || ai_worker

package app

import (
	"fmt"
	"strings"
)

// ModuleDriverHeaderV3 renders a driver header for gap_modules_v3 entries.
// It dispatches v3-specific real drivers first (e.g. rui3_lorawan_at), then
// falls back to the existing ModuleDriverHeader for profiles already supported
// by TileMCU (e.g. w5x00, mcp2515).
//
// This file exists to keep v3 integration self-contained without modifying
// module_drivers.go (per batch boundary). Callers that need v3 dispatch can use
// ModuleDriverHeaderV3; existing ModuleDriverHeader remains unchanged.
func ModuleDriverHeaderV3(m ModuleSpec) string {
	prefix := ModulePrefix(m)
	upper := strings.ToUpper(m.Slug)
	var b strings.Builder
	b.WriteString("/*\n")
	fmt.Fprintf(&b, " * %s (%s) - %s [gap_modules_v3]\n", m.Name, m.CategoryName, m.Vendor)
	fmt.Fprintf(&b, " * 芯片: %s | 接口: %s | 频段/速率: %s\n", m.Chip, m.Interface, m.Frequency)
	b.WriteString(" */\n")
	fmt.Fprintf(&b, "#ifndef TILE_DRIVER_%s_H\n#define TILE_DRIVER_%s_H\n\n", upper, upper)
	b.WriteString("#include \"tile_hal.h\"\n#include <stdio.h>\n#include <string.h>\n\n")
	b.WriteString("#if defined(__GNUC__) || defined(__clang__)\n#pragma GCC diagnostic push\n#pragma GCC diagnostic ignored \"-Wunused-function\"\n#endif\n\n")

	switch {
	case m.Profile == "none":
		writeDisabledModuleDriver(&b, m, prefix)
	case writeV3ModuleDriver(&b, m, prefix):
		// handled by v3 driver
	default:
		// Fall back to existing proven drivers by delegating to ModuleDriverHeader.
		// We cannot call internal switch branches, but ModuleDriverHeader emits a full header.
		return ModuleDriverHeader(m)
	}

	b.WriteString("\n#if defined(__GNUC__) || defined(__clang__)\n#pragma GCC diagnostic pop\n#endif\n")
	fmt.Fprintf(&b, "#endif /* TILE_DRIVER_%s_H */\n", upper)
	return b.String()
}

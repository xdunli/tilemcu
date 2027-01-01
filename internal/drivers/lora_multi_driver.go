//go:build !js || codegen_worker || ai_worker

package drivers

import (
	"strings"
	"tilemcu/internal/resources"
)

// loraMultiDriverHeader is a single shared header-only driver for multiple SPI
// LoRa modules (SX127x / SX126x / LLCC68). Every module gets its own runtime
// context slot selected by instance name, shares the SPI bus, and toggles only
// its own CS line. This is what makes independent send / receive / CAD across
// several LoRa modules possible.

// LoraMultiDriverHeaderSource loads the shared header-only driver and marks its
// internal static functions as possibly unused. Depending on which blocks the
// template uses, only a subset of the LoRaWAN / callback helpers is referenced
// by main.c; GCC's -Wunused-function would otherwise warn on the rest.
func LoraMultiDriverHeaderSource() string {
	s := resources.LazyChunkString(resources.LazyAssetKindDrivers, "loraMultiDriverHeader")
	if !strings.Contains(s, "__attribute__((unused))") {
		s = strings.ReplaceAll(s, "\nstatic ", "\n#if defined(__GNUC__) || defined(__clang__)\n__attribute__((unused))\n#endif\nstatic ")
	}
	return s
}

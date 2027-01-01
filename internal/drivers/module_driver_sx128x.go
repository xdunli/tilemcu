//go:build !js || codegen_worker || ai_worker

package drivers

import (
	"fmt"
	"strings"
	"tilemcu/internal/catalog"
	"tilemcu/internal/resources"
)

// writeSX128xDriver emits a small SX1281 SPI command driver (2.4 GHz LoRa).
// Kept at the same abstraction level as the SX126x/SX127x drivers so all
// existing lora.* blocks (init/config/send/recv/CAD/sleep) work unchanged.
func writeSX128xDriver(b *strings.Builder, m catalog.ModuleSpec, prefix string) {
	fmt.Fprintf(b, "/* %s: %s SPI 命令驱动（SX1281 / 2.4GHz LoRa） */\n", m.Name, m.Chip)
	fmt.Fprintf(b, "typedef void (*%s_Callback)(void);\n", prefix)
	writeSPIBase(b, m, prefix)
	tpl := resources.LazyChunkString(resources.LazyAssetKindDrivers, "sx128xTemplate")
	tpl = strings.ReplaceAll(tpl, "__P__", prefix)
	tpl = strings.ReplaceAll(tpl, "__NAME__", m.Name)
	b.WriteString(tpl)
}

//go:build !js || codegen_worker || ai_worker

package drivers

import (
	"fmt"
	"strings"
	"tilemcu/internal/catalog"
	"tilemcu/internal/resources"
)

// writeLR2021Driver emits an LR2021 (LR20xx) SPI command driver used by
// Ra-20 / Ra-20H dual-band (Sub-GHz + 2.4GHz) LoRa modules.
func writeLR2021Driver(b *strings.Builder, m catalog.ModuleSpec, prefix string) {
	fmt.Fprintf(b, "/* %s: %s SPI 命令驱动（LR2021 双频 Sub-GHz + 2.4GHz） */\n", m.Name, m.Chip)
	fmt.Fprintf(b, "typedef void (*%s_Callback)(void);\n", prefix)
	writeSPIBase(b, m, prefix)
	tpl := resources.LazyChunkString(resources.LazyAssetKindDrivers, "lr2021Template")
	tpl = strings.ReplaceAll(tpl, "__P__", prefix)
	tpl = strings.ReplaceAll(tpl, "__NAME__", m.Name)
	b.WriteString(tpl)
}

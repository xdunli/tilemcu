//go:build !js || codegen_worker || ai_worker

package drivers

import (
	"strings"
	"tilemcu/internal/catalog"
	"tilemcu/internal/resources"
)

// writeNRF24Driver emits a robust nRF24L01+ compatible 2.4GHz driver:
// fixed 32-byte payload, pipe0 auto-ack, 5-byte address, CH40/2440MHz,
// 2Mbps/0dBm/CRC16, reliable TX wait (TX_DS/MAX_RT) and RX FIFO polling.
// CI24R1 modules get their SELSPI/CE_ON/CE_OFF private commands.
func writeNRF24Driver(b *strings.Builder, m catalog.ModuleSpec, prefix string) {
	isCI := "0"
	if strings.Contains(strings.ToUpper(m.Name), "CI24R1") {
		isCI = "1"
	}
	tpl := resources.LazyChunkString(resources.LazyAssetKindDrivers, "nrf24Template")
	tpl = strings.ReplaceAll(tpl, "__P__", prefix)
	tpl = strings.ReplaceAll(tpl, "__NAME__", m.Name)
	tpl = strings.ReplaceAll(tpl, "__CI__", isCI)
	b.WriteString(tpl)
}

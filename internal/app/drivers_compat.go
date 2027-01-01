//go:build !js || codegen_worker || ai_worker

package app

import (
	"strings"

	"tilemcu/internal/drivers"
)

// Compatibility layer for the module/sensor driver library in
// internal/drivers. The rendered C headers and dispatch tables live there;
// codegen keeps using the historical package-level function names.
func ModuleDriverHeader(m ModuleSpec) string { return drivers.ModuleDriverHeader(m) }

func loraMultiDriverHeaderSource() string { return drivers.LoraMultiDriverHeaderSource() }

func P1SensorDriverSource() string { return drivers.P1SensorDriverSource() }

func WriteP1ModuleDriver(b *strings.Builder, m ModuleSpec, prefix string) {
	drivers.WriteP1ModuleDriver(b, m, prefix)
}

func hasChipToken(m ModuleSpec, tokens ...string) bool {
	return drivers.HasChipToken(m, tokens...)
}

func writeDisabledModuleDriver(b *strings.Builder, m ModuleSpec, prefix string) {
	drivers.WriteDisabledModuleDriver(b, m, prefix)
}

func writeV3ModuleDriver(b *strings.Builder, m ModuleSpec, prefix string) bool {
	return drivers.WriteV3ModuleDriver(b, m, prefix)
}

func p1PN532BuildFrame(cmd, out []byte) int      { return drivers.P1PN532BuildFrame(cmd, out) }
func p1DFPlayerChecksum(cmd, p1, p2 byte) uint16 { return drivers.P1DFPlayerChecksum(cmd, p1, p2) }
func writePAN3120Driver(b *strings.Builder, m ModuleSpec, prefix string) {
	drivers.WritePAN3120Driver(b, m, prefix)
}

const SensorDriverT6CSource = drivers.SensorDriverT6CSource

func SensorDriverFamiliesGasWaterFlow() []drivers.SensorDriverFamilyGWWF {
	return drivers.SensorDriverFamiliesGasWaterFlow()
}
func SensorDriverFamiliesT6() []drivers.SensorDriverT6Family {
	return drivers.SensorDriverFamiliesT6()
}
func zigbeeCoreTemplateC() (string, error) { return drivers.ZigbeeCoreTemplateC() }

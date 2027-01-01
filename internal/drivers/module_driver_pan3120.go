//go:build !js || codegen_worker || ai_worker

package drivers

import (
	"fmt"
	"strings"
	"tilemcu/internal/catalog"
	"tilemcu/internal/resources"
)

// WritePAN3120Driver emits a compact native PAN3120 (Ai-SG01 / Ai-SG01-P)
// Sub-1G SPI driver. It follows the vendor PAN312x initialization sequence
// (RegMap patch, RC calibration, 490.3MHz / 2FSK / 50kbps / +/-25kHz,
// variable-length packet up to 64 bytes + CRC16) using the same SPI command,
// XDATA, property and direct-register framing so the generated firmware can
// talk to real silicon. Ai-SG01 uses the vendor LDO_0402 470-510MHz 20dBm PA
// table; Ai-SG01-P follows the official Ai-SG01-P firmware defaults
// (POWER_DCDC_0402 + POWER_N5dBm, with EN_DCDC enabled and DCDC_CAL_EN cleared;
// the external GC1131 front-end amplifies the -5dBm chip output). Ai-SG01-P
// also passes configurable GC1131 CPS/CSD pins to __P___Init instead of
// hardcoding PB0/PB11.
func WritePAN3120Driver(b *strings.Builder, m catalog.ModuleSpec, prefix string) {
	isP := strings.Contains(strings.ToUpper(m.Name), "SG01-P")
	hasGC := "0"
	// Vendor PAN312x_Driver.c: pan31xx_ldo_power_0402_470_510mhz[] table.
	// 20dBm: VDD_PA_TRIM=0x1A, PA_2ND_RAMP=0x3F, PA_BIAS_TRIM=0x0C, LP=0.
	paMax := "20dBm"
	paNote := "LDO 0402 470~510MHz 20dBm: VDD_PA_TRIM=0x1A, PA_2ND_RAMP=0x3F, PA_BIAS_TRIM=0x0C, LP=0"
	paCfg := strings.Join([]string{
		"    " + prefix + "_PRmW(0x72C, 0xF8u, 0xD0u);",
		"    " + prefix + "_PRmW(0x448, 0x3Fu, 0x3Fu);",
		"    " + prefix + "_PRmW(0x751, 0xF0u, 0xC0u);",
		"    " + prefix + "_PRmW(0x740, 0x80u, 0x00u);",
	}, "\n")
	if isP {
		hasGC = "1"
		// Official Ai-SG01-P firmware defaults (at_command_firmware.c):
		// POWER_DCDC_0402 + POWER_N5dBm (-5dBm) with EN_DCDC on.
		// DCDC table: VDD_PA_TRIM=0x01, PA_2ND_RAMP=0x02, PA_BIAS_TRIM=0x0C, LP=1,
		// DCDC_EN=1, DCDC_CAL_EN=0, DCDC_VOUT_TRIM=0x0D.
		paMax = "芯片侧 -5dBm（DCDC 0402，外置 GC1131 放大）"
		paNote = "官方 Ai-SG01-P 默认 POWER_DCDC_0402 + POWER_N5dBm（-5dBm，外置 GC1131 放大），开启 EN_DCDC 并关闭 DCDC_CAL_EN"
		paCfg = strings.Join([]string{
			"    " + prefix + "_PRmW(0x72C, 0xF8u, 0x08u); /* VDD_PA_TRIM = 0x01 */",
			"    " + prefix + "_PRmW(0x448, 0x3Fu, 0x02u); /* PA_2ND_RAMP = 0x02 */",
			"    " + prefix + "_PRmW(0x751, 0xF0u, 0xC0u); /* PA_BIAS_TRIM = 0x0C */",
			"    " + prefix + "_PRmW(0x740, 0x80u, 0x80u); /* LP_EN = 1 */",
			"    " + prefix + "_XRmW(0x006, 0x80u, 0x80u); /* EN_DCDC = 1 */",
			"    " + prefix + "_XRmW(0x2C5, 0xC0u, 0x00u); /* DCDC_CAL_EN = 0 */",
			"    " + prefix + "_PRmW(0x72E, 0x1Fu, 0x0Du); /* DCDC_VOUT_TRIM = 0x0D */",
		}, "\n")
	}
	tpl := resources.LazyChunkString(resources.LazyAssetKindDrivers, "pan3120Template")
	tpl = strings.ReplaceAll(tpl, "__P__", prefix)
	tpl = strings.ReplaceAll(tpl, "__NAME__", m.Name)
	tpl = strings.ReplaceAll(tpl, "__GC__", hasGC)
	tpl = strings.ReplaceAll(tpl, "__PA_MAX__", paMax)
	tpl = strings.ReplaceAll(tpl, "__PA_POWER_NOTE__", paNote)
	tpl = strings.ReplaceAll(tpl, "__PA_POWER_CFG__", paCfg)
	b.WriteString(tpl)
	_ = fmt.Sprintf
}

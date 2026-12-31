package main

import (
	"fmt"
	"strings"
)

// ModuleDriverHeader renders a self-contained driver header included by
// blocks.h. SPI modules touch real SPI/GPIO HAL functions (CS framing,
// register/command transactions), UART modules use real UART/AT HAL calls.
func ModuleDriverHeader(m ModuleSpec) string {
	prefix := ModulePrefix(m)
	upper := strings.ToUpper(m.Slug)
	var b strings.Builder
	b.WriteString("/*\n")
	fmt.Fprintf(&b, " * %s (%s) - %s\n", m.Name, m.CategoryName, m.Vendor)
	fmt.Fprintf(&b, " * 芯片: %s | 接口: %s | 频段/速率: %s\n", m.Chip, m.Interface, m.Frequency)
	b.WriteString(" */\n")
	fmt.Fprintf(&b, "#ifndef TILE_DRIVER_%s_H\n#define TILE_DRIVER_%s_H\n\n", upper, upper)
	b.WriteString("#include \"tile_hal.h\"\n#include <stdio.h>\n#include <string.h>\n\n")
	b.WriteString("#if defined(__GNUC__) || defined(__clang__)\n#pragma GCC diagnostic push\n#pragma GCC diagnostic ignored \"-Wunused-function\"\n#endif\n\n")

	switch {
	case m.Interface == "SPI" && m.Category == "lora" && m.Profile == "sx126x":
		writeSX126xDriver(&b, m, prefix)
	case m.Interface == "SPI" && m.Category == "lora" && m.Profile == "sx128x":
		writeSX128xDriver(&b, m, prefix)
	case m.Interface == "SPI" && m.Category == "lora" && m.Profile == "lr1121":
		writeLR1121Driver(&b, m, prefix)
	case m.Interface == "SPI" && m.Category == "lora" && m.Profile == "lr2021":
		writeLR2021Driver(&b, m, prefix)
	case m.Interface == "SPI" && m.Category == "lora":
		writeSX127xDriver(&b, m, prefix)
	case m.Interface == "SPI" && m.Category == "g24":
		writeNRF24Driver(&b, m, prefix)
	case m.Interface == "SPI" && m.Category == "rf433" && m.Profile == "pan3120":
		writePAN3120Driver(&b, m, prefix)
	case m.Category == "gnss":
		writeGNSSDriver(&b, m, prefix)
	case m.Category == "zigbee":
		writeZigbeeDriver(&b, m, prefix)
	case writeSub1GWiredModuleDriver(&b, m, prefix):
	case writeP1ModuleDriverBranch(&b, m, prefix):
	default:
		writeUARTModuleDriver(&b, m, prefix)
	}
	b.WriteString("\n#if defined(__GNUC__) || defined(__clang__)\n#pragma GCC diagnostic pop\n#endif\n")
	fmt.Fprintf(&b, "#endif /* TILE_DRIVER_%s_H */\n", upper)
	return b.String()
}

// writeP1ModuleDriverBranch is the thin bool adapter that plugs the phase-2C P1
// driver library into ModuleDriverHeader. Only catalog entries whose chip/profile
// has a dedicated P1 implementation take this branch; all other entries of the
// same category keep the generic UART/AT fallback so generated header size stays
// bounded for the 64KB FLASH projects.
func writeP1ModuleDriverBranch(b *strings.Builder, m ModuleSpec, prefix string) bool {
	if !p1ModuleHasDedicatedDriver(m) {
		return false
	}
	WriteP1ModuleDriver(b, m, prefix)
	return true
}

func p1ModuleHasDedicatedDriver(m ModuleSpec) bool {
	chip := strings.ToLower(m.Chip)
	chipName := strings.ToLower(m.Name + " " + m.Chip)
	profile := strings.ToLower(m.Profile)
	switch m.Category {
	case "nfc_rfid":
		return strings.Contains(chipName, "pn532") || strings.Contains(chipName, "mfrc522") ||
			profile == "pn532" || profile == "mfrc522"
	case "uwb_chip":
		return strings.Contains(chipName, "dw1000") || strings.Contains(chipName, "dw3000") ||
			strings.Contains(chipName, "dwm1001")
	case "display":
		return strings.Contains(chipName, "ssd1680") || strings.Contains(chipName, "ssd1608") ||
			strings.Contains(chipName, "uc8151d") || strings.Contains(chipName, "st7735") ||
			strings.Contains(chipName, "gc9a01") || strings.Contains(chipName, "ili9488") ||
			strings.Contains(chipName, "sh1106") || strings.Contains(chipName, "ssd1309") ||
			profile == "epaper" || profile == "tft" || profile == "oled"
	case "audio_voice":
		return strings.Contains(chipName, "dfplayer") || strings.Contains(chipName, "syn6288") ||
			strings.Contains(chipName, "vs1053") || profile == "dfplayer" ||
			profile == "syn6288" || profile == "vs1053"
	case "storage_power":
		return strings.Contains(chipName, "mb85rc") || strings.Contains(chipName, "w25q") ||
			strings.Contains(chipName, "gd25q") || strings.Contains(chipName, "atecc608") ||
			strings.Contains(chipName, "bq76952") || profile == "fram" ||
			profile == "w25q" || profile == "atecc608" || profile == "bq76952"
	case "camera":
		return strings.Contains(chipName, "ov2640") || strings.Contains(chipName, "ov3660") ||
			profile == "sccb"
	case "satellite":
		return strings.Contains(chipName, "iridium") || strings.Contains(chipName, "beidou") ||
			strings.Contains(chip, "9602") || strings.Contains(chip, "rdss")
	}
	return false
}

func writeSPIBase(b *strings.Builder, m ModuleSpec, prefix string) {
	fmt.Fprintf(b, "static const char *%s_g_spi = \"SPI1\";\n", prefix)
	fmt.Fprintf(b, "static const char *%s_g_cs = \"PA4\";\n", prefix)
	fmt.Fprintf(b, "static const char *%s_g_irq = \"PB0\";\n", prefix)
	fmt.Fprintf(b, "static const char *%s_g_rst = \"PB1\";\n", prefix)
	fmt.Fprintf(b, "static const char *%s_g_busy = \"-\";\n", prefix)
	fmt.Fprintf(b, "static int %s_g_rx_wait = 1000;\n", prefix)
	fmt.Fprintf(b, "static %s_Callback %s_g_on_receive = NULL;\n", prefix, prefix)
	fmt.Fprintf(b, "static %s_Callback %s_g_on_event = NULL;\n", prefix, prefix)
	fmt.Fprintf(b, "static int %s_g_event = 0;\n\n", prefix)
	busyFallback := ""
	if m.Profile == "sx126x" || m.Profile == "lr1121" || m.Profile == "lr2021" {
		busyFallback = "        /* BUSY 引脚未接时用保守延时等待芯片完成当前命令，避免连续 SPI 命令被忽略 */\n        tile_delay_ms(1);\n"
	}
	fmt.Fprintf(b, "static void %s_WaitBusy(void)\n{\n    unsigned guard = 0;\n    if (!%s_g_busy || %s_g_busy[0] == 0 || strcmp(%s_g_busy, \"-\") == 0) {\n%s        return;\n    }\n    while (tile_gpio_read(%s_g_busy) && guard++ < 2000U) tile_delay_ms(1);\n}\n\n",
		prefix, prefix, prefix, prefix, busyFallback, prefix)
	fmt.Fprintf(b, "static void %s_Cs(int level)\n{\n    if (level == 0) %s_WaitBusy();\n    tile_gpio_write(%s_g_cs, level);\n}\n\n", prefix, prefix, prefix)
	fmt.Fprintf(b, "static uint8_t %s_SpiXfer(uint8_t v)\n{\n    return tile_spi_transfer(%s_g_spi, v);\n}\n\n", prefix, prefix)
	fmt.Fprintf(b, "static void %s_Init(const char *spi, const char *cs, const char *irq, const char *rst, const char *busy)\n{\n", prefix)
	fmt.Fprintf(b, "    if (spi && spi[0]) %s_g_spi = spi;\n", prefix)
	fmt.Fprintf(b, "    if (cs && cs[0]) %s_g_cs = cs;\n", prefix)
	fmt.Fprintf(b, "    if (irq && irq[0]) %s_g_irq = irq;\n", prefix)
	fmt.Fprintf(b, "    if (rst && rst[0]) %s_g_rst = rst;\n", prefix)
	fmt.Fprintf(b, "    if (busy && busy[0]) %s_g_busy = busy;\n", prefix)
	fmt.Fprintf(b, "    tile_gpio_init(%s_g_cs, TILE_GPIO_OUT_PP);\n", prefix)
	fmt.Fprintf(b, "    tile_gpio_write(%s_g_cs, 1);\n", prefix)
	fmt.Fprintf(b, "    tile_gpio_init(%s_g_irq, TILE_GPIO_IN_PULLDOWN);\n", prefix)
	fmt.Fprintf(b, "    if (%s_g_busy[0] && strcmp(%s_g_busy, \"-\") != 0) tile_gpio_init(%s_g_busy, TILE_GPIO_IN_PULLUP);\n", prefix, prefix, prefix)
	fmt.Fprintf(b, "    if (%s_g_rst[0] && strcmp(%s_g_rst, \"-\") != 0) {\n", prefix, prefix)
	fmt.Fprintf(b, "        tile_gpio_init(%s_g_rst, TILE_GPIO_OUT_PP);\n", prefix)
	fmt.Fprintf(b, "        tile_gpio_write(%s_g_rst, 0);\n        tile_delay_ms(10);\n        tile_gpio_write(%s_g_rst, 1);\n        tile_delay_ms(20);\n    }\n    %s_WaitBusy();\n}\n\n", prefix, prefix, prefix)
}

func writeSX127xDriver(b *strings.Builder, m ModuleSpec, prefix string) {
	fmt.Fprintf(b, "/* %s: %s SPI 寄存器驱动（SX1276/SX1278 兼容） */\n", m.Name, m.Chip)
	fmt.Fprintf(b, "typedef void (*%s_Callback)(void);\n", prefix)
	writeSPIBase(b, m, prefix)
	tpl := lazyChunkString(lazyAssetKindDrivers, "sx127xTemplate")
	tpl = strings.ReplaceAll(tpl, "__P__", prefix)
	tpl = strings.ReplaceAll(tpl, "__NAME__", m.Name)
	b.WriteString(tpl)
}

func writeSX126xDriver(b *strings.Builder, m ModuleSpec, prefix string) {
	fmt.Fprintf(b, "/* %s: %s SPI 命令驱动（SX126x / LLCC68） */\n", m.Name, m.Chip)
	fmt.Fprintf(b, "typedef void (*%s_Callback)(void);\n", prefix)
	writeSPIBase(b, m, prefix)
	tpl := lazyChunkString(lazyAssetKindDrivers, "sx126xTemplate")
	tpl = strings.ReplaceAll(tpl, "__P__", prefix)
	tpl = strings.ReplaceAll(tpl, "__NAME__", m.Name)
	b.WriteString(tpl)
}

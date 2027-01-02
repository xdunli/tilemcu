//go:build !js || codegen_worker || ai_worker

package drivers

import (
	"fmt"
	"strings"
	"tilemcu/internal/catalog"
	"tilemcu/internal/resources"
)

// ModuleDriverHeader renders a self-contained driver header included by
// blocks.h. SPI modules touch real SPI/GPIO HAL functions (CS framing,
// register/command transactions), UART modules use real UART/AT HAL calls.
func ModuleDriverHeader(m catalog.ModuleSpec) string {
	prefix := catalog.ModulePrefix(m)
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
	case m.Profile == "none":
		WriteDisabledModuleDriver(&b, m, prefix)
	case m.Interface == "SPI" && m.Category == "lora" && m.Profile == "sx126x":
		writeSX126xDriver(&b, m, prefix)
	case m.Interface == "SPI" && m.Category == "lora" && m.Profile == "sx128x":
		writeSX128xDriver(&b, m, prefix)
	case m.Interface == "SPI" && m.Category == "lora" && m.Profile == "lr1121":
		writeLR1121Driver(&b, m, prefix)
	case m.Interface == "SPI" && m.Category == "lora" && m.Profile == "lr2021":
		writeLR2021Driver(&b, m, prefix)
	case m.Interface == "SPI" && m.Category == "g24":
		writeNRF24Driver(&b, m, prefix)
	case m.Interface == "SPI" && m.Category == "rf433" && m.Profile == "pan3120":
		WritePAN3120Driver(&b, m, prefix)
	case writeT2ConnectivityDriver(&b, m, prefix):
	case writeT3RFDriver(&b, m, prefix):
	case writeT4WiredDriver(&b, m, prefix):
	case m.Category == "gnss":
		writeGNSSDriver(&b, m, prefix)
	case m.Category == "zigbee":
		writeZigbeeDriver(&b, m, prefix)
	case writeSub1GWiredModuleDriver(&b, m, prefix):
	case writeP1ModuleDriverBranch(&b, m, prefix):
	case m.Interface == "SPI" && m.Category == "lora" &&
		(m.Profile == "sx127x" || m.Profile == ""):
		// SX127x (and legacy un-profile'd SPI LoRa) compatibility fallback.
		// It MUST stay after the dedicated SPI branches (sx126x/sx128x/lr1121/
		// lr2021 and writeSub1GWiredModuleDriver's cc1101/si446x/rfm69/mcp2515/
		// nrf24/pan3029/pan3031/pan3060/cmt2300/cc2500/w5x00) so a Profile=pan3029
		// /pan3060/lr1121/lr2021 lora module is never served the SX127x register
		// body (RegFifo/0x42). Unknown-profile SPI lora still lands here.
		writeSX127xDriver(&b, m, prefix)
	case m.Profile == "gap_spi":
		// Generic SPI passthrough is a last-resort fallback so dedicated
		// sub1g-wired / P1 drivers (e.g. PN532 NFC) are never shadowed.
		writeGenericSPIDriver(&b, m, prefix)
	default:
		writeUARTModuleDriver(&b, m, prefix)
	}
	// Legacy LoRa templates (sx126x/sx127x/sx128x/lr1121/lr2021) use _LoRaSleep/
	// _LoRaDeepSleep/_LoRaWake; the newer pan302x/gap_spi drivers expose only
	// _Sleep/_DeepSleep/_Wake. For Category=lora codegen emits _LoRaSleep/...
	// (module.sleep / deep_sleep / wake), so expose thin aliases to keep the
	// three sleep-related lora blocks compile-safe with every lora driver body.
	if m.Profile != "none" && m.Category == "lora" && !strings.Contains(b.String(), prefix+"_LoRaSleep(") {
		fmt.Fprintf(&b, "\n/* LoRa sleep/wake API aliases for Category=lora codegen */\n")
		fmt.Fprintf(&b, "static void %s_LoRaSleep(int sleep) { %s_Sleep(); (void)sleep; }\n", prefix, prefix)
		fmt.Fprintf(&b, "static void %s_LoRaDeepSleep(int duration_ms) { %s_DeepSleep(duration_ms); }\n", prefix, prefix)
		fmt.Fprintf(&b, "static void %s_LoRaWake(void) { %s_Wake(); }\n", prefix, prefix)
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
func writeP1ModuleDriverBranch(b *strings.Builder, m catalog.ModuleSpec, prefix string) bool {
	if !p1ModuleHasDedicatedDriver(m) {
		return false
	}
	writeP1ModuleDriverBody(b, m, prefix)
	return true
}

func p1ModuleHasDedicatedDriver(m catalog.ModuleSpec) bool {
	chip := strings.ToLower(m.Chip)
	chipName := strings.ToLower(m.Name + " " + m.Chip)
	profile := strings.ToLower(m.Profile)
	// gap_spi / none are explicit fallback profiles: they mean "no dedicated
	// driver was resolved", so they must never be captured by a chip-name match
	// of the P1 branch (e.g. gap NFC modules named "...PN532..." would otherwise
	// pick the I2C-only P1 PN532 driver that lacks the 5-arg SPI codegen API).
	if profile == "gap_spi" || profile == "none" {
		return false
	}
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

func writeSPIBase(b *strings.Builder, m catalog.ModuleSpec, prefix string) {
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
	if m.Profile == "sx126x" || m.Profile == "sx128x" || m.Profile == "lr1121" || m.Profile == "lr2021" {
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
	fmt.Fprintf(b, "    if (%s_g_irq && %s_g_irq[0] && strcmp(%s_g_irq, \"-\") != 0) tile_gpio_init(%s_g_irq, TILE_GPIO_IN_PULLDOWN);\n", prefix, prefix, prefix, prefix)
	fmt.Fprintf(b, "    if (%s_g_busy[0] && strcmp(%s_g_busy, \"-\") != 0) tile_gpio_init(%s_g_busy, TILE_GPIO_IN_FLOATING);\n", prefix, prefix, prefix)
	fmt.Fprintf(b, "    if (%s_g_rst[0] && strcmp(%s_g_rst, \"-\") != 0) {\n", prefix, prefix)
	fmt.Fprintf(b, "        tile_gpio_init(%s_g_rst, TILE_GPIO_OUT_PP);\n", prefix)
	fmt.Fprintf(b, "        tile_gpio_write(%s_g_rst, 0);\n        tile_delay_ms(10);\n        tile_gpio_write(%s_g_rst, 1);\n        tile_delay_ms(20);\n    }\n    %s_WaitBusy();\n}\n\n", prefix, prefix, prefix)
}

func writeSX127xDriver(b *strings.Builder, m catalog.ModuleSpec, prefix string) {
	fmt.Fprintf(b, "/* %s: %s SPI 寄存器驱动（SX1276/SX1278 兼容） */\n", m.Name, m.Chip)
	fmt.Fprintf(b, "typedef void (*%s_Callback)(void);\n", prefix)
	writeSPIBase(b, m, prefix)
	tpl := resources.LazyChunkString(resources.LazyAssetKindDrivers, "sx127xTemplate")
	tpl = strings.ReplaceAll(tpl, "__P__", prefix)
	tpl = strings.ReplaceAll(tpl, "__NAME__", m.Name)
	b.WriteString(tpl)
}

func writeSX126xDriver(b *strings.Builder, m catalog.ModuleSpec, prefix string) {
	fmt.Fprintf(b, "/* %s: %s SPI 命令驱动（SX126x / LLCC68） */\n", m.Name, m.Chip)
	fmt.Fprintf(b, "typedef void (*%s_Callback)(void);\n", prefix)
	writeSPIBase(b, m, prefix)
	tpl := resources.LazyChunkString(resources.LazyAssetKindDrivers, "sx126xTemplate")
	tpl = strings.ReplaceAll(tpl, "__P__", prefix)
	tpl = strings.ReplaceAll(tpl, "__NAME__", m.Name)
	b.WriteString(tpl)
}

// writeGenericSPIDriver emits a compile-safe, honest SPI passthrough driver for
// gap modules that declare a SPI interface but have no dedicated register-level
// driver. Its Init signature is the same 5-argument form codegen emits for any
// SPI module: (spi, cs, irq, rst, busy). Send/Recv/Command are labelled as raw
// SPI helpers that require the chip's register-level protocol to be filled in;
// they never call AT/UART routines so the exposed blocks stay semantically
// honest (no mqtt/at.command on a non-AT part).
func writeGenericSPIDriver(b *strings.Builder, m catalog.ModuleSpec, prefix string) {
	chip := m.Chip
	if chip == "" {
		chip = "未标注芯片"
	}
	fmt.Fprintf(b, "/* %s: %s 通用 SPI 透传驱动（%s 寄存器级实现需按芯片数据手册补充） */\n", m.Name, chip, m.Profile)
	fmt.Fprintf(b, "typedef void (*%s_Callback)(void);\n", prefix)
	writeSPIBase(b, m, prefix)
	// Raw SPI frame send: lower CS, clock out bytes, raise CS.
	fmt.Fprintf(b, "static void %s_Send(const uint8_t *data, int len)\n{\n", prefix)
	fmt.Fprintf(b, "    int i;\n    if (!data || len <= 0) return;\n")
	fmt.Fprintf(b, "    /* 通用 SPI 透传：把字节原样从 SPI 送出（CS 拉低发送、发送完拉高）。\n")
	fmt.Fprintf(b, "     * 真正的寄存器/命令帧需按该芯片数据手册在此补充。 */\n")
	fmt.Fprintf(b, "    %s_Cs(0);\n    for (i = 0; i < len; ++i) (void)%s_SpiXfer(data[i]);\n    %s_Cs(1);\n}\n\n", prefix, prefix, prefix)
	fmt.Fprintf(b, "static void %s_SendText(const char *text)\n{\n    if (text) %s_Send((const uint8_t *)text, (int)strlen(text));\n}\n\n", prefix, prefix)
	// Receive: no generic register protocol, so report 0 but keep the API shape.
	fmt.Fprintf(b, "static int %s_Receive(uint8_t *buf, int max_len)\n{\n", prefix)
	fmt.Fprintf(b, "    (void)buf; (void)max_len;\n")
	fmt.Fprintf(b, "    /* 通用 SPI 驱动无寄存器级接收协议：请按芯片数据手册补充读取 FIFO/状态。 */\n")
	fmt.Fprintf(b, "    return 0;\n}\n\n")
	fmt.Fprintf(b, "static void %s_Command(const char *cmd)\n{\n    if (cmd) %s_SendText(cmd);\n}\n\n", prefix, prefix)
	fmt.Fprintf(b, "static void %s_OnReceive(%s_Callback handler)\n{\n    %s_g_on_receive = handler;\n    if (%s_g_irq[0] && strcmp(%s_g_irq, \"-\") != 0) tile_exti_attach(%s_g_irq, TILE_EDGE_FALLING, handler);\n}\n\n", prefix, prefix, prefix, prefix, prefix, prefix)
	fmt.Fprintf(b, "static void %s_OnEvent(int event, %s_Callback handler)\n{\n    %s_g_on_event = handler;\n    %s_g_event = event;\n    (void)%s_g_event;\n}\n\n", prefix, prefix, prefix, prefix, prefix)
	fmt.Fprintf(b, "static void %s_Sleep(void)\n{\n    /* 通用 SPI 驱动：把 CS/RST 拉低进入待机（具体低功耗寄存器需按芯片补充）。 */\n    %s_Cs(1);\n}\n\n", prefix, prefix)
	fmt.Fprintf(b, "static void %s_DeepSleep(int duration_ms)\n{\n    %s_Sleep();\n    if (duration_ms > 0) tile_delay_ms((unsigned)duration_ms);\n}\n\n", prefix, prefix)
	fmt.Fprintf(b, "static void %s_Wake(void)\n{\n    %s_Sleep();\n    tile_delay_ms(2);\n}\n\n", prefix, prefix)
}

// WriteDisabledModuleDriver emits a self-contained but empty driver header for
// modules whose Profile is "none" (isolated power supply, DC-DC, LED segment,
// fan, SoC board modules, etc). No Init/Send/Recv symbols are produced because
// codegen never emits calls for these; the header exists only so an accidentally
// referenced include still compiles.
func WriteDisabledModuleDriver(b *strings.Builder, m catalog.ModuleSpec, prefix string) {
	fmt.Fprintf(b, "/* %s (%s)：%s 类无主机侧驱动（电源/显示/裸 SoC 板级件），\n", m.Name, m.CategoryName, m.Interface)
	fmt.Fprintf(b, " * 本头文件不提供 Init/Send/Recv API；请在原理图中按硬件连接使用或替换为厂商 SDK。 */\n")
	_ = prefix
}

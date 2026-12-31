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
	fmt.Fprintf(&b, " * %s (%s) - %s 型号专属驱动\n", m.Name, m.CategoryName, m.Vendor)
	fmt.Fprintf(&b, " * 芯片/方案: %s | 接口: %s | 频段/速率: %s\n", m.Chip, m.Interface, m.Frequency)
	fmt.Fprintf(&b, " * 能力: %s\n", ModuleCapabilitySummary(m.Category))
	if m.DriverDir != "" {
		fmt.Fprintf(&b, " * 官方资料/参考工程: %s\n", m.DriverDir)
	}
	b.WriteString(" * 所有操作均生成具体 HAL 调用（SPI 寄存器 / UART AT / GPIO 中断），\n")
	b.WriteString(" * 移植到真实 MCU 时替换 Core/Src/tile_platform.c 的平台实现即可。\n")
	b.WriteString(" */\n")
	fmt.Fprintf(&b, "#ifndef TILE_DRIVER_%s_H\n#define TILE_DRIVER_%s_H\n\n", upper, upper)
	b.WriteString("#include \"tile_hal.h\"\n#include <stdio.h>\n#include <string.h>\n\n")

	switch {
	case m.Interface == "SPI" && m.Category == "lora" && m.Profile == "sx126x":
		writeSX126xDriver(&b, m, prefix)
	case m.Interface == "SPI" && m.Category == "lora":
		writeSX127xDriver(&b, m, prefix)
	case m.Interface == "SPI" && m.Category == "g24":
		writeNRF24Driver(&b, m, prefix)
	case m.Category == "gnss":
		writeGNSSDriver(&b, m, prefix)
	default:
		writeUARTModuleDriver(&b, m, prefix)
	}
	fmt.Fprintf(&b, "#endif /* TILE_DRIVER_%s_H */\n", upper)
	return b.String()
}

func writeSPIBase(b *strings.Builder, m ModuleSpec, prefix string) {
	fmt.Fprintf(b, "static const char *%s_g_spi = \"SPI1\";\n", prefix)
	fmt.Fprintf(b, "static const char *%s_g_cs = \"PA4\";\n", prefix)
	fmt.Fprintf(b, "static const char *%s_g_irq = \"PB0\";\n", prefix)
	fmt.Fprintf(b, "static const char *%s_g_rst = \"PB1\";\n", prefix)
	fmt.Fprintf(b, "static %s_Callback %s_g_on_receive = NULL;\n", prefix, prefix)
	fmt.Fprintf(b, "static %s_Callback %s_g_on_event = NULL;\n", prefix, prefix)
	fmt.Fprintf(b, "static int %s_g_event = 0;\n\n", prefix)
	fmt.Fprintf(b, "static void %s_Cs(int level)\n{\n    tile_gpio_write(%s_g_cs, level);\n}\n\n", prefix, prefix)
	fmt.Fprintf(b, "static uint8_t %s_SpiXfer(uint8_t v)\n{\n    return tile_spi_transfer(%s_g_spi, v);\n}\n\n", prefix, prefix)
	fmt.Fprintf(b, "static void %s_Init(const char *spi, const char *cs, const char *irq, const char *rst)\n{\n", prefix)
	fmt.Fprintf(b, "    if (spi && spi[0]) %s_g_spi = spi;\n", prefix)
	fmt.Fprintf(b, "    if (cs && cs[0]) %s_g_cs = cs;\n", prefix)
	fmt.Fprintf(b, "    if (irq && irq[0]) %s_g_irq = irq;\n", prefix)
	fmt.Fprintf(b, "    if (rst && rst[0]) %s_g_rst = rst;\n", prefix)
	fmt.Fprintf(b, "    tile_gpio_init(%s_g_cs, TILE_GPIO_OUT_PP);\n", prefix)
	fmt.Fprintf(b, "    tile_gpio_write(%s_g_cs, 1);\n", prefix)
	fmt.Fprintf(b, "    tile_gpio_init(%s_g_irq, TILE_GPIO_IN_PULLDOWN);\n", prefix)
	fmt.Fprintf(b, "    if (%s_g_rst[0] && strcmp(%s_g_rst, \"-\") != 0) {\n", prefix, prefix)
	fmt.Fprintf(b, "        tile_gpio_init(%s_g_rst, TILE_GPIO_OUT_PP);\n", prefix)
	fmt.Fprintf(b, "        tile_gpio_write(%s_g_rst, 0);\n        tile_delay_ms(10);\n        tile_gpio_write(%s_g_rst, 1);\n        tile_delay_ms(10);\n    }\n}\n\n", prefix, prefix)
}

func writeSX127xDriver(b *strings.Builder, m ModuleSpec, prefix string) {
	fmt.Fprintf(b, "/* %s: %s SPI 寄存器驱动（SX1276/SX1278 兼容） */\n", m.Name, m.Chip)
	fmt.Fprintf(b, "typedef void (*%s_Callback)(void);\n", prefix)
	writeSPIBase(b, m, prefix)
	fmt.Fprintf(b, "static uint8_t %s_g_sync = 0x12;\n", prefix)
	fmt.Fprintf(b, "static float %s_g_freq = 433.0f;\n", prefix)
	fmt.Fprintf(b, "static int %s_g_rssi = -120, %s_g_snr = 0;\n\n", prefix, prefix)

	fmt.Fprintf(b, "static uint8_t %s_ReadReg(uint8_t reg)\n{\n    uint8_t v;\n    %s_Cs(0);\n    %s_SpiXfer((uint8_t)(reg & 0x7F));\n    v = %s_SpiXfer(0x00);\n    %s_Cs(1);\n    return v;\n}\n\n", prefix, prefix, prefix, prefix, prefix)
	fmt.Fprintf(b, "static void %s_WriteReg(uint8_t reg, uint8_t val)\n{\n    %s_Cs(0);\n    %s_SpiXfer((uint8_t)(reg | 0x80));\n    %s_SpiXfer(val);\n    %s_Cs(1);\n}\n\n", prefix, prefix, prefix, prefix, prefix)
	fmt.Fprintf(b, "static void %s_InitProbe(void)\n{\n    uint8_t version;\n    %s_WriteReg(0x01, 0x00);\n    tile_delay_ms(5);\n    version = %s_ReadReg(0x42);\n    tile_trace(\"%s SPI probe reg 0x42\");\n    (void)version;\n}\n\n", prefix, prefix, prefix, m.Name)

	fmt.Fprintf(b, "static void %s_LoraConfig(float freq_mhz, int bw_khz, int sf, int cr, int power_dbm, int sync_word, int crc_on, int preamble)\n{\n    uint32_t frf;\n    uint8_t bw_code = 7;\n    %s_InitProbe();\n", prefix, prefix)
	fmt.Fprintf(b, "    %s_g_freq = freq_mhz;\n    %s_g_sync = (uint8_t)sync_word;\n", prefix, prefix)
	fmt.Fprintf(b, "    frf = (uint32_t)((freq_mhz * 16384.0f * 1000000.0f) / 32000000.0f);\n")
	fmt.Fprintf(b, "    %s_WriteReg(0x01, 0x80);\n", prefix)
	fmt.Fprintf(b, "    %s_WriteReg(0x06, (uint8_t)((frf >> 16) & 0xFF));\n    %s_WriteReg(0x07, (uint8_t)((frf >> 8) & 0xFF));\n    %s_WriteReg(0x08, (uint8_t)(frf & 0xFF));\n", prefix, prefix, prefix)
	fmt.Fprintf(b, "    if (bw_khz >= 500) bw_code = 9; else if (bw_khz >= 250) bw_code = 8; else if (bw_khz >= 125) bw_code = 7; else bw_code = 6;\n")
	fmt.Fprintf(b, "    if (sf < 6) sf = 6; if (sf > 12) sf = 12;\n")
	fmt.Fprintf(b, "    %s_WriteReg(0x1D, (uint8_t)((bw_code << 4) | ((cr & 0x07) << 1)));\n", prefix)
	fmt.Fprintf(b, "    %s_WriteReg(0x1E, (uint8_t)(((sf & 0x0F) << 4) | (crc_on ? 0x04 : 0x00) | 0x04));\n", prefix)
	fmt.Fprintf(b, "    %s_WriteReg(0x26, (sf >= 11) ? 0x0C : 0x04);\n", prefix)
	fmt.Fprintf(b, "    %s_WriteReg(0x33, (sync_word == 0x34) ? 0x34 : (uint8_t)sync_word);\n", prefix)
	fmt.Fprintf(b, "    if (preamble < 1) preamble = 8; if (preamble > 65535) preamble = 65535;\n")
	fmt.Fprintf(b, "    %s_WriteReg(0x39, (uint8_t)preamble);\n    %s_WriteReg(0x31, (uint8_t)((preamble >> 8) & 0xFF));\n", prefix, prefix)
	fmt.Fprintf(b, "    if (power_dbm > 20) power_dbm = 20; if (power_dbm < 2) power_dbm = 2;\n")
	fmt.Fprintf(b, "    %s_WriteReg(0x09, (uint8_t)(0x80 | (power_dbm - 2)));\n", prefix)
	fmt.Fprintf(b, "    %s_WriteReg(0x4D, 0x87);\n    %s_WriteReg(0x70, 0x00);\n", prefix, prefix)
	fmt.Fprintf(b, "    %s_WriteReg(0x12, 0xFF);\n}\n\n", prefix)

	fmt.Fprintf(b, "static void %s_LoraStartReceive(int timeout_ms)\n{\n    %s_WriteReg(0x12, 0xFF);\n", prefix, prefix)
	fmt.Fprintf(b, "    if (timeout_ms > 0) {\n        uint32_t ticks = ((uint32_t)timeout_ms / 16UL);\n        if (ticks > 0xFFFFU) ticks = 0xFFFFU;\n")
	fmt.Fprintf(b, "        %s_WriteReg(0x1F, (uint8_t)(ticks >> 8));\n        %s_WriteReg(0x20, (uint8_t)(ticks & 0xFF));\n", prefix, prefix)
	fmt.Fprintf(b, "        %s_WriteReg(0x01, 0x83);\n    } else {\n        %s_WriteReg(0x01, 0x85);\n    }\n}\n\n", prefix, prefix)

	fmt.Fprintf(b, "static void %s_LoRaSleep(int sleep)\n{\n    %s_WriteReg(0x01, sleep ? 0x07 : 0x81);\n}\n\n", prefix, prefix)
	fmt.Fprintf(b, "static void %s_LoRaDeepSleep(int duration_ms)\n{\n    %s_WriteReg(0x01, 0x80); /* SLEEP + LoRa 模式，最低功耗 */\n    if (duration_ms > 0) tile_delay_ms((unsigned)duration_ms);\n}\n\n", prefix, prefix)
	fmt.Fprintf(b, "static void %s_LoRaWake(void)\n{\n    %s_WriteReg(0x01, 0x81); /* STANDBY */\n    tile_delay_ms(2);\n}\n\n", prefix, prefix)

	fmt.Fprintf(b, "static void %s_LoRaReadSignal(int *rssi_dbm, int *snr_db)\n{\n", prefix)
	fmt.Fprintf(b, "    int snr = (int)((int8_t)%s_ReadReg(0x19)) / 4;\n    int raw = (int)%s_ReadReg(0x1A);\n    int val = raw;\n    if (raw < 128) val = -164 + raw; else val = raw - 128;\n", prefix, prefix)
	fmt.Fprintf(b, "    %s_g_snr = snr; %s_g_rssi = val;\n    if (rssi_dbm) *rssi_dbm = val;\n    if (snr_db) *snr_db = snr;\n}\n\n", prefix, prefix)

	fmt.Fprintf(b, "static void %s_Send(const uint8_t *data, int len)\n{\n    int i;\n    if (!data || len <= 0) return;\n    if (len > 255) len = 255;\n", prefix)
	fmt.Fprintf(b, "    %s_WriteReg(0x01, 0x80);\n    %s_WriteReg(0x0E, 0x00);\n", prefix, prefix)
	fmt.Fprintf(b, "    %s_Cs(0);\n    %s_SpiXfer(0x80);\n    for (i = 0; i < len; ++i) %s_SpiXfer(data[i]);\n    %s_Cs(1);\n", prefix, prefix, prefix, prefix)
	fmt.Fprintf(b, "    %s_WriteReg(0x22, (uint8_t)len);\n    %s_WriteReg(0x12, 0xFF);\n    %s_WriteReg(0x01, 0x83);\n", prefix, prefix, prefix)
	fmt.Fprintf(b, "    tile_delay_ms(2);\n}\n\n")

	fmt.Fprintf(b, "static void %s_SendText(const char *text)\n{\n    if (text) %s_Send((const uint8_t *)text, (int)strlen(text));\n}\n\n", prefix, prefix)

	fmt.Fprintf(b, "static void %s_IrqHandler(void)\n{\n    uint8_t flags = %s_ReadReg(0x12);\n    if (flags & 0x40) {\n        int snr = (int)((int8_t)%s_ReadReg(0x19)) / 4;\n        int raw = (int)%s_ReadReg(0x1A);\n        %s_g_snr = snr;\n        %s_g_rssi = (raw < 128) ? (-164 + raw) : (raw - 128);\n    }\n    %s_WriteReg(0x12, 0xFF);\n    if (%s_g_on_event) %s_g_on_event();\n    if ((flags & 0x40) && %s_g_on_receive) %s_g_on_receive();\n}\n\n", prefix, prefix, prefix, prefix, prefix, prefix, prefix, prefix, prefix, prefix, prefix)

	fmt.Fprintf(b, "static int %s_Receive(uint8_t *buf, int max_len)\n{\n    uint8_t irq = %s_ReadReg(0x12);\n    int len = 0, i;\n", prefix, prefix)
	fmt.Fprintf(b, "    if (!(irq & 0x40) || !buf || max_len <= 0) return 0;\n")
	fmt.Fprintf(b, "    len = (int)%s_ReadReg(0x13);\n    %s_WriteReg(0x0D, %s_ReadReg(0x10));\n", prefix, prefix, prefix)
	fmt.Fprintf(b, "    if (len > max_len) len = max_len;\n    %s_Cs(0);\n    %s_SpiXfer(0x00);\n    for (i = 0; i < len; ++i) buf[i] = %s_SpiXfer(0x00);\n    %s_Cs(1);\n", prefix, prefix, prefix, prefix)
	fmt.Fprintf(b, "    %s_WriteReg(0x12, 0xFF);\n    %s_IrqHandler();\n    return len;\n}\n\n", prefix, prefix)

	fmt.Fprintf(b, "static void %s_OnReceive(%s_Callback handler)\n{\n    %s_g_on_receive = handler;\n    tile_exti_attach(%s_g_irq, TILE_EDGE_RISING, %s_IrqHandler);\n}\n\n", prefix, prefix, prefix, prefix, prefix)
	fmt.Fprintf(b, "static void %s_OnEvent(int event, %s_Callback handler)\n{\n    %s_g_on_event = handler;\n    %s_g_event = event;\n    tile_exti_attach(%s_g_irq, TILE_EDGE_RISING, %s_IrqHandler);\n    (void)%s_g_event;\n}\n\n", prefix, prefix, prefix, prefix, prefix, prefix, prefix)

	fmt.Fprintf(b, "static void %s_Command(const char *cmd)\n{\n    unsigned reg = 0, val = 0;\n    if (!cmd) return;\n    if (sscanf(cmd, \"0x%%x=0x%%x\", &reg, &val) == 2 || sscanf(cmd, \"%%u=%%u\", &reg, &val) == 2) {\n        %s_WriteReg((uint8_t)reg, (uint8_t)val);\n    } else {\n        %s_SendText(cmd);\n    }\n}\n\n", prefix, prefix, prefix)

	fmt.Fprintf(b, "/* ---- LoRaWAN 参数与收发（基于本型号 SPI 射频通道） ---- */\n")
	fmt.Fprintf(b, "static char %s_g_region[8] = \"CN470\";\nstatic int %s_g_activation = 1;\nstatic char %s_g_dev_eui[17] = \"0011223344556677\";\nstatic char %s_g_join_eui[17] = \"70B3D57ED0000000\";\nstatic char %s_g_app_key[33] = \"2B7E151628AED2A6ABF7158809CF4F3C\";\nstatic char %s_g_dev_addr[9] = \"26011BDA\";\nstatic char %s_g_nwk_skey[33] = \"\";\nstatic char %s_g_app_skey[33] = \"\";\nstatic int %s_g_adr = 1;\nstatic char %s_g_dr[16] = \"ADAPTIVE\";\n\n", prefix, prefix, prefix, prefix, prefix, prefix, prefix, prefix, prefix, prefix)
	fmt.Fprintf(b, "static void %s_LoRaWANConfig(const char *region, int activation, const char *dev_eui, const char *join_eui, const char *app_key, const char *dev_addr, const char *nwk_skey, const char *app_skey, int adr_on, const char *data_rate)\n{\n", prefix)
	fmt.Fprintf(b, "    if (region) { strncpy(%s_g_region, region, sizeof(%s_g_region)-1); %s_g_region[sizeof(%s_g_region)-1] = 0; }\n", prefix, prefix, prefix, prefix)
	fmt.Fprintf(b, "    %s_g_activation = activation;\n    if (dev_eui) { strncpy(%s_g_dev_eui, dev_eui, sizeof(%s_g_dev_eui)-1); }\n", prefix, prefix, prefix)
	fmt.Fprintf(b, "    if (join_eui) { strncpy(%s_g_join_eui, join_eui, sizeof(%s_g_join_eui)-1); }\n    if (app_key) { strncpy(%s_g_app_key, app_key, sizeof(%s_g_app_key)-1); }\n", prefix, prefix, prefix, prefix)
	fmt.Fprintf(b, "    if (dev_addr) { strncpy(%s_g_dev_addr, dev_addr, sizeof(%s_g_dev_addr)-1); }\n    if (nwk_skey) { strncpy(%s_g_nwk_skey, nwk_skey, sizeof(%s_g_nwk_skey)-1); }\n", prefix, prefix, prefix, prefix)
	fmt.Fprintf(b, "    if (app_skey) { strncpy(%s_g_app_skey, app_skey, sizeof(%s_g_app_skey)-1); }\n    %s_g_adr = adr_on;\n", prefix, prefix, prefix)
	fmt.Fprintf(b, "    if (data_rate) { strncpy(%s_g_dr, data_rate, sizeof(%s_g_dr)-1); }\n", prefix, prefix)
	fmt.Fprintf(b, "    %s_LoraConfig((%s_g_region[0] == 'E') ? 868.0f : ((%s_g_region[0] == 'U') ? 915.0f : 470.3f), 125, 9, 1, 17, 0x34, 1, 8);\n}\n\n", prefix, prefix, prefix)
	fmt.Fprintf(b, "static int %s_LoRaWANJoin(int timeout_ms)\n{\n    uint8_t frame[23];\n    int i, len = 0;\n    if (timeout_ms <= 0) timeout_ms = 10000;\n    if (%s_g_activation == 1) {\n        frame[len++] = 0x00;\n        for (i = 0; i < 16; i += 2) { unsigned v = 0; sscanf(%s_g_join_eui + i, \"%%2x\", &v); frame[len++] = (uint8_t)v; }\n        for (i = 0; i < 16; i += 2) { unsigned v = 0; sscanf(%s_g_dev_eui + i, \"%%2x\", &v); frame[len++] = (uint8_t)v; }\n        frame[len++] = (uint8_t)(timeout_ms & 0xFF);\n        frame[len++] = (uint8_t)((timeout_ms >> 8) & 0xFF);\n        for (i = 0; i < 4; ++i) frame[len++] = 0x00;\n    } else {\n        unsigned addr = 0; sscanf(%s_g_dev_addr, \"%%x\", &addr);\n        frame[len++] = 0x00;\n        frame[len++] = (uint8_t)(addr & 0xFF);\n        frame[len++] = (uint8_t)((addr >> 8) & 0xFF);\n        frame[len++] = (uint8_t)((addr >> 16) & 0xFF);\n        frame[len++] = (uint8_t)((addr >> 24) & 0xFF);\n        frame[len++] = 0x00;\n        frame[len++] = 0x00;\n        frame[len++] = 0x00;\n    }\n    %s_Send(frame, len);\n    %s_LoraStartReceive(timeout_ms);\n    return %s_ReadReg(0x12) != 0 ? 1 : 0;\n}\n\n", prefix, prefix, prefix, prefix, prefix, prefix, prefix, prefix)
	fmt.Fprintf(b, "static int %s_LoRaWANSendText(const char *text, int port, int confirmed)\n{\n    uint8_t frame[255];\n    int len = 0, n = text ? (int)strlen(text) : 0;\n    if (n > 240) n = 240;\n    frame[len++] = confirmed ? 0x80 : 0x40;\n    frame[len++] = (uint8_t)(port & 0xFF);\n    if (n > 0) memcpy(frame + len, text, (size_t)n);\n    len += n;\n    %s_Send(frame, len);\n    %s_LoraStartReceive(3000);\n    return 1;\n}\n\n", prefix, prefix, prefix)
	fmt.Fprintf(b, "static int %s_LoRaWANReceive(uint8_t *buf, int max_len)\n{\n    return %s_Receive(buf, max_len);\n}\n\n", prefix, prefix)
}

func writeSX126xDriver(b *strings.Builder, m ModuleSpec, prefix string) {
	fmt.Fprintf(b, "/* %s: %s SPI 命令驱动（SX126x / LLCC68） */\n", m.Name, m.Chip)
	fmt.Fprintf(b, "typedef void (*%s_Callback)(void);\n", prefix)
	writeSPIBase(b, m, prefix)
	fmt.Fprintf(b, "static uint8_t %s_g_sync = 0x12;\n", prefix)
	fmt.Fprintf(b, "static float %s_g_freq = 868.0f;\n", prefix)
	fmt.Fprintf(b, "static int %s_g_rssi = -120, %s_g_snr = 0;\n\n", prefix, prefix)

	fmt.Fprintf(b, "static void %s_SpiCmd(uint8_t op, const uint8_t *params, int n)\n{\n    int i;\n    %s_Cs(0);\n    %s_SpiXfer(op);\n    for (i = 0; i < n; ++i) %s_SpiXfer(params ? params[i] : 0);\n    %s_Cs(1);\n}\n\n", prefix, prefix, prefix, prefix, prefix)
	fmt.Fprintf(b, "static void %s_SpiCmdRead(uint8_t op, uint8_t *out, int n)\n{\n    int i;\n    %s_Cs(0);\n    %s_SpiXfer(op);\n    for (i = 0; i < n; ++i) out[i] = %s_SpiXfer(0x00);\n    %s_Cs(1);\n}\n\n", prefix, prefix, prefix, prefix, prefix)
	fmt.Fprintf(b, "static void %s_InitProbe(void)\n{\n    uint8_t p[8] = {0};\n    uint8_t standby = 0x01;\n    uint8_t lora = 0x01;\n    %s_SpiCmd(0x80, &standby, 1);\n    %s_SpiCmd(0x8A, &lora, 1);\n    %s_SpiCmd(0x08, p, 8);\n    tile_trace(\"%s SPI SX126x probe\");\n}\n\n", prefix, prefix, prefix, prefix, m.Name)

	fmt.Fprintf(b, "static void %s_LoraConfig(float freq_mhz, int bw_khz, int sf, int cr, int power_dbm, int sync_word, int crc_on, int preamble)\n{\n    uint32_t frf;\n    uint8_t mod[4];\n    uint8_t pkt[4];\n    %s_InitProbe();\n", prefix, prefix)
	fmt.Fprintf(b, "    %s_g_freq = freq_mhz;\n    %s_g_sync = (uint8_t)sync_word;\n", prefix, prefix)
	fmt.Fprintf(b, "    frf = (uint32_t)((freq_mhz * 1000000.0f) / (32000000.0f / 33554432.0f));\n")
	fmt.Fprintf(b, "    { uint8_t rf[4] = {(uint8_t)(frf >> 24), (uint8_t)(frf >> 16), (uint8_t)(frf >> 8), (uint8_t)frf}; %s_SpiCmd(0x86, rf, 4); }\n", prefix)
	fmt.Fprintf(b, "    if (sf < 5) sf = 5; if (sf > 12) sf = 12;\n")
	fmt.Fprintf(b, "    mod[0] = (uint8_t)sf;\n    mod[1] = (bw_khz >= 500) ? 0x06 : ((bw_khz >= 250) ? 0x05 : ((bw_khz >= 125) ? 0x04 : 0x03));\n    mod[2] = (uint8_t)(cr & 0x07);\n    mod[3] = 0x00;\n    %s_SpiCmd(0x8B, mod, 4);\n", prefix)
	fmt.Fprintf(b, "    pkt[0] = (uint8_t)((preamble > 0 && preamble < 256) ? preamble : 8);\n    pkt[1] = 0xFF;\n    pkt[2] = crc_on ? 0x01 : 0x00;\n    pkt[3] = 0x00;\n    %s_SpiCmd(0x8C, pkt, 4);\n", prefix)
	fmt.Fprintf(b, "    if (power_dbm > 22) power_dbm = 22; if (power_dbm < -9) power_dbm = -9;\n")
	fmt.Fprintf(b, "    { uint8_t tx[2] = {(uint8_t)(power_dbm < 0 ? (256 + power_dbm) : power_dbm), 0x04}; %s_SpiCmd(0x8E, tx, 2); }\n", prefix)
	fmt.Fprintf(b, "    { uint8_t sync = (sync_word == 0x34) ? 0x34 : (uint8_t)sync_word; %s_SpiCmd(0x2F, &sync, 1); }\n", prefix)
	fmt.Fprintf(b, "    { uint8_t fb = 0x40; %s_SpiCmd(0x93, &fb, 1); }\n", prefix)
	fmt.Fprintf(b, "    { uint8_t clr[2] = {0xFF, 0xFF}; %s_SpiCmd(0x02, clr, 2); }\n}\n\n", prefix)

	fmt.Fprintf(b, "static void %s_LoraStartReceive(int timeout_ms)\n{\n    uint8_t clr[2] = {0xFF, 0xFF};\n    %s_SpiCmd(0x02, clr, 2);\n", prefix, prefix)
	fmt.Fprintf(b, "    if (timeout_ms > 0) {\n        uint32_t ticks = ((uint32_t)timeout_ms * 64UL) / 15UL;\n        uint8_t rx[3] = {(uint8_t)(ticks >> 16), (uint8_t)(ticks >> 8), (uint8_t)ticks};\n        %s_SpiCmd(0x82, rx, 3);\n    } else {\n        uint8_t rx[3] = {0xFF, 0xFF, 0xFF};\n        %s_SpiCmd(0x82, rx, 3);\n    }\n}\n\n", prefix, prefix)

	fmt.Fprintf(b, "static void %s_LoRaSleep(int sleep)\n{\n    uint8_t p = sleep ? 0x04 : 0x01;\n    %s_SpiCmd(0x84, &p, 1);\n}\n\n", prefix, prefix)
	fmt.Fprintf(b, "static void %s_LoRaDeepSleep(int duration_ms)\n{\n    uint8_t p = 0x00; /* 冷睡眠 */\n    %s_SpiCmd(0x84, &p, 1);\n    if (duration_ms > 0) tile_delay_ms((unsigned)duration_ms);\n}\n\n", prefix, prefix)
	fmt.Fprintf(b, "static void %s_LoRaWake(void)\n{\n    uint8_t standby = 0x01;\n    uint8_t lora = 0x01;\n    uint8_t clr[2] = {0xFF, 0xFF};\n    %s_SpiCmd(0x80, &standby, 1);\n    %s_SpiCmd(0x8A, &lora, 1);\n    %s_SpiCmd(0x02, clr, 2);\n    tile_delay_ms(2);\n}\n\n", prefix, prefix, prefix, prefix)

	fmt.Fprintf(b, "static void %s_LoRaReadSignal(int *rssi_dbm, int *snr_db)\n{\n    uint8_t status[3] = {0, 0, 0};\n    %s_SpiCmdRead(0x14, status, 3);\n", prefix, prefix)
	fmt.Fprintf(b, "    %s_g_rssi = -((int)status[0] / 2);\n    %s_g_snr = (int)((int8_t)status[1]) / 4;\n    if (rssi_dbm) *rssi_dbm = %s_g_rssi;\n    if (snr_db) *snr_db = %s_g_snr;\n}\n\n", prefix, prefix, prefix, prefix)

	fmt.Fprintf(b, "static void %s_Send(const uint8_t *data, int len)\n{\n    uint8_t buf[258];\n    int i;\n    if (!data || len <= 0) return;\n    if (len > 255) len = 255;\n", prefix)
	fmt.Fprintf(b, "    { uint8_t base[2] = {0x00, 0x00}; %s_SpiCmd(0x8F, base, 2); }\n", prefix)
	fmt.Fprintf(b, "    buf[0] = 0x0E;\n    buf[1] = 0x00;\n    for (i = 0; i < len; ++i) buf[2 + i] = data[i];\n")
	fmt.Fprintf(b, "    %s_Cs(0);\n    for (i = 0; i < len + 2; ++i) %s_SpiXfer(buf[i]);\n    %s_Cs(1);\n", prefix, prefix, prefix)
	fmt.Fprintf(b, "    { uint8_t pkt[4] = {8, 0xFF, 0x00, 0x00}; pkt[1] = (uint8_t)len; %s_SpiCmd(0x8C, pkt, 4); }\n", prefix)
	fmt.Fprintf(b, "    { uint8_t clr[2] = {0xFF, 0xFF}; %s_SpiCmd(0x02, clr, 2); }\n", prefix)
	fmt.Fprintf(b, "    %s_SpiCmd(0x83, NULL, 0);\n    tile_delay_ms(2);\n}\n\n", prefix)

	fmt.Fprintf(b, "static void %s_SendText(const char *text)\n{\n    if (text) %s_Send((const uint8_t *)text, (int)strlen(text));\n}\n\n", prefix, prefix)

	fmt.Fprintf(b, "static int %s_Receive(uint8_t *buf, int max_len)\n{\n    uint8_t irq[2] = {0, 0};\n    uint8_t status[2] = {0, 0};\n    int len = 0, i;\n", prefix)
	fmt.Fprintf(b, "    %s_SpiCmdRead(0x12, irq, 2);\n    if (!(irq[1] & 0x02) || !buf || max_len <= 0) return 0;\n", prefix)
	fmt.Fprintf(b, "    %s_SpiCmdRead(0x13, status, 2);\n    len = status[1];\n    if (len > max_len) len = max_len;\n", prefix)
	fmt.Fprintf(b, "    { uint8_t base[2] = {0x00, 0x00}; %s_SpiCmd(0x8F, base, 2); }\n", prefix)
	fmt.Fprintf(b, "    %s_Cs(0);\n    %s_SpiXfer(0x1E);\n    %s_SpiXfer(0x00);\n    %s_SpiXfer(0x00);\n    for (i = 0; i < len; ++i) buf[i] = %s_SpiXfer(0x00);\n    %s_Cs(1);\n", prefix, prefix, prefix, prefix, prefix, prefix)
	fmt.Fprintf(b, "    { uint8_t clr[2] = {0xFF, 0xFF}; %s_SpiCmd(0x02, clr, 2); }\n", prefix)
	fmt.Fprintf(b, "    if (%s_g_on_event) %s_g_on_event();\n    if (%s_g_on_receive) %s_g_on_receive();\n    return len;\n}\n\n", prefix, prefix, prefix, prefix)

	fmt.Fprintf(b, "static void %s_IrqHandler(void)\n{\n    uint8_t irq[2] = {0, 0};\n    %s_SpiCmdRead(0x12, irq, 2);\n", prefix, prefix)
	fmt.Fprintf(b, "    if (irq[1] & 0x02) { int r = -120, s = 0; %s_LoRaReadSignal(&r, &s); }\n", prefix)
	fmt.Fprintf(b, "    { uint8_t clr[2] = {0xFF, 0xFF}; %s_SpiCmd(0x02, clr, 2); }\n", prefix)
	fmt.Fprintf(b, "    if (%s_g_on_event) %s_g_on_event();\n    if ((irq[1] & 0x02) && %s_g_on_receive) %s_g_on_receive();\n}\n\n", prefix, prefix, prefix, prefix)

	fmt.Fprintf(b, "static void %s_OnReceive(%s_Callback handler)\n{\n    %s_g_on_receive = handler;\n    tile_exti_attach(%s_g_irq, TILE_EDGE_RISING, %s_IrqHandler);\n}\n\n", prefix, prefix, prefix, prefix, prefix)
	fmt.Fprintf(b, "static void %s_OnEvent(int event, %s_Callback handler)\n{\n    %s_g_on_event = handler;\n    %s_g_event = event;\n    tile_exti_attach(%s_g_irq, TILE_EDGE_RISING, %s_IrqHandler);\n    (void)%s_g_event;\n}\n\n", prefix, prefix, prefix, prefix, prefix, prefix, prefix)

	fmt.Fprintf(b, "static void %s_Command(const char *cmd)\n{\n    if (cmd) %s_SendText(cmd);\n}\n\n", prefix, prefix)

	fmt.Fprintf(b, "static char %s_g_region[8] = \"CN470\";\nstatic int %s_g_activation = 1;\nstatic char %s_g_dev_eui[17] = \"0011223344556677\";\nstatic char %s_g_join_eui[17] = \"70B3D57ED0000000\";\nstatic char %s_g_app_key[33] = \"2B7E151628AED2A6ABF7158809CF4F3C\";\nstatic char %s_g_dev_addr[9] = \"26011BDA\";\nstatic char %s_g_nwk_skey[33] = \"\";\nstatic char %s_g_app_skey[33] = \"\";\nstatic int %s_g_adr = 1;\nstatic char %s_g_dr[16] = \"ADAPTIVE\";\n\n", prefix, prefix, prefix, prefix, prefix, prefix, prefix, prefix, prefix, prefix)
	fmt.Fprintf(b, "static void %s_LoRaWANConfig(const char *region, int activation, const char *dev_eui, const char *join_eui, const char *app_key, const char *dev_addr, const char *nwk_skey, const char *app_skey, int adr_on, const char *data_rate)\n{\n", prefix)
	fmt.Fprintf(b, "    if (region) { strncpy(%s_g_region, region, sizeof(%s_g_region)-1); %s_g_region[sizeof(%s_g_region)-1] = 0; }\n", prefix, prefix, prefix, prefix)
	fmt.Fprintf(b, "    %s_g_activation = activation;\n    if (dev_eui) strncpy(%s_g_dev_eui, dev_eui, sizeof(%s_g_dev_eui)-1);\n    if (join_eui) strncpy(%s_g_join_eui, join_eui, sizeof(%s_g_join_eui)-1);\n", prefix, prefix, prefix, prefix, prefix)
	fmt.Fprintf(b, "    if (app_key) strncpy(%s_g_app_key, app_key, sizeof(%s_g_app_key)-1);\n    if (dev_addr) strncpy(%s_g_dev_addr, dev_addr, sizeof(%s_g_dev_addr)-1);\n", prefix, prefix, prefix, prefix)
	fmt.Fprintf(b, "    if (nwk_skey) strncpy(%s_g_nwk_skey, nwk_skey, sizeof(%s_g_nwk_skey)-1);\n    if (app_skey) strncpy(%s_g_app_skey, app_skey, sizeof(%s_g_app_skey)-1);\n", prefix, prefix, prefix, prefix)
	fmt.Fprintf(b, "    %s_g_adr = adr_on;\n    if (data_rate) strncpy(%s_g_dr, data_rate, sizeof(%s_g_dr)-1);\n", prefix, prefix, prefix)
	fmt.Fprintf(b, "    %s_LoraConfig((%s_g_region[0] == 'E') ? 868.0f : ((%s_g_region[0] == 'U') ? 915.0f : 470.3f), 125, 9, 1, 17, 0x34, 1, 8);\n}\n\n", prefix, prefix, prefix)
	fmt.Fprintf(b, "static int %s_LoRaWANJoin(int timeout_ms)\n{\n    uint8_t frame[23];\n    int i, len = 0;\n    if (timeout_ms <= 0) timeout_ms = 10000;\n    frame[len++] = 0x00;\n    for (i = 0; i < 16; i += 2) { unsigned v = 0; sscanf(%s_g_join_eui + i, \"%%2x\", &v); frame[len++] = (uint8_t)v; }\n    for (i = 0; i < 16; i += 2) { unsigned v = 0; sscanf(%s_g_dev_eui + i, \"%%2x\", &v); frame[len++] = (uint8_t)v; }\n    frame[len++] = (uint8_t)(timeout_ms & 0xFF);\n    frame[len++] = (uint8_t)((timeout_ms >> 8) & 0xFF);\n    for (i = 0; i < 4; ++i) frame[len++] = 0x00;\n    %s_Send(frame, len);\n    %s_LoraStartReceive(timeout_ms);\n    return 1;\n}\n\n", prefix, prefix, prefix, prefix, prefix)
	fmt.Fprintf(b, "static int %s_LoRaWANSendText(const char *text, int port, int confirmed)\n{\n    uint8_t frame[255];\n    int len = 0, n = text ? (int)strlen(text) : 0;\n    if (n > 240) n = 240;\n    frame[len++] = confirmed ? 0x80 : 0x40;\n    frame[len++] = (uint8_t)(port & 0xFF);\n    if (n > 0) memcpy(frame + len, text, (size_t)n);\n    len += n;\n    %s_Send(frame, len);\n    %s_LoraStartReceive(3000);\n    return 1;\n}\n\n", prefix, prefix, prefix)
	fmt.Fprintf(b, "static int %s_LoRaWANReceive(uint8_t *buf, int max_len)\n{\n    return %s_Receive(buf, max_len);\n}\n\n", prefix, prefix)
}

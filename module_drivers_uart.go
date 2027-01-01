//go:build !js || codegen_worker || ai_worker

package main

import (
	"fmt"
	"strings"
)

func writeNRF24DriverOld(b *strings.Builder, m ModuleSpec, prefix string) {
	fmt.Fprintf(b, "/* %s: %s SPI 寄存器驱动（nRF24L01+ 兼容指令集） */\n", m.Name, m.Chip)
	fmt.Fprintf(b, "typedef void (*%s_Callback)(void);\n", prefix)
	fmt.Fprintf(b, "static const char *%s_g_spi = \"SPI1\";\n", prefix)
	fmt.Fprintf(b, "static const char *%s_g_cs = \"PA4\";\n", prefix)
	fmt.Fprintf(b, "static const char *%s_g_irq = \"PB0\";\n", prefix)
	fmt.Fprintf(b, "static const char *%s_g_ce = \"PB1\";\n", prefix)
	fmt.Fprintf(b, "static %s_Callback %s_g_on_receive = NULL;\n", prefix, prefix)
	fmt.Fprintf(b, "static %s_Callback %s_g_on_event = NULL;\n", prefix, prefix)
	fmt.Fprintf(b, "static int %s_g_event = 0;\n", prefix)
	fmt.Fprintf(b, "static uint8_t %s_g_channel = 76;\n", prefix)
	fmt.Fprintf(b, "static uint8_t %s_g_payload = 32;\n\n", prefix)
	fmt.Fprintf(b, "static void %s_Cs(int level)\n{\n    tile_gpio_write(%s_g_cs, level);\n}\n\n", prefix, prefix)
	fmt.Fprintf(b, "static uint8_t %s_SpiXfer(uint8_t v)\n{\n    return tile_spi_transfer(%s_g_spi, v);\n}\n\n", prefix, prefix)
	fmt.Fprintf(b, "static uint8_t %s_ReadReg(uint8_t reg)\n{\n    uint8_t v;\n    %s_Cs(0);\n    %s_SpiXfer((uint8_t)(reg & 0x1F));\n    v = %s_SpiXfer(0x00);\n    %s_Cs(1);\n    return v;\n}\n\n", prefix, prefix, prefix, prefix, prefix)
	fmt.Fprintf(b, "static void %s_WriteReg(uint8_t reg, uint8_t val)\n{\n    %s_Cs(0);\n    %s_SpiXfer((uint8_t)(0x20 | (reg & 0x1F)));\n    %s_SpiXfer(val);\n    %s_Cs(1);\n}\n\n", prefix, prefix, prefix, prefix, prefix)
	fmt.Fprintf(b, "static void %s_RadioSetup(void)\n{\n", prefix)
	fmt.Fprintf(b, "    %s_WriteReg(0x00, 0x0E); /* EN_CRC | CRCO | PWR_UP */\n", prefix)
	fmt.Fprintf(b, "    %s_WriteReg(0x01, 0x3F); /* EN_AA 全部通道 */\n    %s_WriteReg(0x02, 0x03); /* EN_RXADDR pipe0/1 */\n", prefix, prefix)
	fmt.Fprintf(b, "    %s_WriteReg(0x03, 0x03); /* 5 bytes address */\n    %s_WriteReg(0x04, 0x1A);\n", prefix, prefix)
	fmt.Fprintf(b, "    %s_WriteReg(0x05, %s_g_channel);\n    %s_WriteReg(0x06, 0x07); /* 2Mbps, 0dBm */\n", prefix, prefix, prefix)
	fmt.Fprintf(b, "    %s_WriteReg(0x11, %s_g_payload);\n    %s_WriteReg(0x12, %s_g_payload);\n", prefix, prefix, prefix, prefix)
	fmt.Fprintf(b, "    %s_Cs(0); %s_SpiXfer(0xE2); %s_Cs(1); /* FLUSH_RX */\n", prefix, prefix, prefix)
	fmt.Fprintf(b, "    %s_Cs(0); %s_SpiXfer(0xE1); %s_Cs(1); /* FLUSH_TX */\n", prefix, prefix, prefix)
	fmt.Fprintf(b, "    %s_WriteReg(0x07, 0x70);\n}\n\n", prefix)
	fmt.Fprintf(b, "static void %s_Init(const char *spi, const char *cs, const char *irq, const char *ce)\n{\n", prefix)
	fmt.Fprintf(b, "    if (spi && spi[0]) %s_g_spi = spi;\n    if (cs && cs[0]) %s_g_cs = cs;\n    if (irq && irq[0]) %s_g_irq = irq;\n    if (ce && ce[0]) %s_g_ce = ce;\n", prefix, prefix, prefix, prefix)
	fmt.Fprintf(b, "    tile_gpio_init(%s_g_cs, TILE_GPIO_OUT_PP);\n    tile_gpio_write(%s_g_cs, 1);\n", prefix, prefix)
	fmt.Fprintf(b, "    tile_gpio_init(%s_g_irq, TILE_GPIO_IN_PULLUP);\n", prefix)
	fmt.Fprintf(b, "    tile_gpio_init(%s_g_ce, TILE_GPIO_OUT_PP);\n    tile_gpio_write(%s_g_ce, 0);\n    tile_delay_ms(5);\n    %s_RadioSetup();\n}\n\n", prefix, prefix, prefix)
	fmt.Fprintf(b, "static void %s_IrqHandler(void)\n{\n    uint8_t status = %s_ReadReg(0x07);\n    uint8_t pipe = (uint8_t)((status >> 1) & 0x07);\n    if (pipe < 6 && (status & 0x40)) {\n        tile_trace(\"%s IRQ RX_DR\");\n    }\n    %s_WriteReg(0x07, (uint8_t)(status & 0x70)); /* 清 RX_DR/TX_DS/MAX_RT */\n", prefix, prefix, m.Name, prefix)
	fmt.Fprintf(b, "    if (%s_g_on_event) %s_g_on_event();\n    if ((status & 0x40) && %s_g_on_receive) %s_g_on_receive();\n}\n\n", prefix, prefix, prefix, prefix)
	fmt.Fprintf(b, "static void %s_Send(const uint8_t *data, int len)\n{\n    int i;\n    if (!data || len <= 0) return;\n    if (len > 32) len = 32;\n", prefix)
	fmt.Fprintf(b, "    %s_WriteReg(0x00, 0x0E); /* TX 模式 */\n", prefix)
	fmt.Fprintf(b, "    %s_Cs(0);\n    %s_SpiXfer(0xA0); /* W_TX_PAYLOAD */\n    for (i = 0; i < len; ++i) %s_SpiXfer(data[i]);\n    %s_Cs(1);\n", prefix, prefix, prefix, prefix)
	fmt.Fprintf(b, "    tile_gpio_write(%s_g_ce, 1);\n    tile_delay_ms(1);\n    tile_gpio_write(%s_g_ce, 0);\n    tile_delay_ms(2);\n}\n\n", prefix, prefix)
	fmt.Fprintf(b, "static void %s_SendText(const char *text)\n{\n    if (text) %s_Send((const uint8_t *)text, (int)strlen(text));\n}\n\n", prefix, prefix)
	fmt.Fprintf(b, "static int %s_Receive(uint8_t *buf, int max_len)\n{\n    uint8_t status, pipe;\n    int len, i;\n    if (!buf || max_len <= 0) return 0;\n", prefix)
	fmt.Fprintf(b, "    status = %s_ReadReg(0x07);\n    pipe = (uint8_t)((status >> 1) & 0x07);\n    if (pipe >= 6) return 0;\n", prefix)
	fmt.Fprintf(b, "    len = (int)%s_ReadReg(0x11);\n    if (len > max_len) len = max_len;\n    if (len > 32) len = 32;\n", prefix)
	fmt.Fprintf(b, "    %s_Cs(0);\n    %s_SpiXfer(0x61); /* R_RX_PAYLOAD */\n    for (i = 0; i < len; ++i) buf[i] = %s_SpiXfer(0x00);\n    %s_Cs(1);\n", prefix, prefix, prefix, prefix)
	fmt.Fprintf(b, "    %s_WriteReg(0x07, 0x40);\n    %s_Cs(0); %s_SpiXfer(0xE2); %s_Cs(1);\n    %s_IrqHandler();\n    return len;\n}\n\n", prefix, prefix, prefix, prefix, prefix)
	fmt.Fprintf(b, "static void %s_OnReceive(%s_Callback handler)\n{\n    %s_g_on_receive = handler;\n    tile_exti_attach(%s_g_irq, TILE_EDGE_FALLING, %s_IrqHandler);\n}\n\n", prefix, prefix, prefix, prefix, prefix)
	fmt.Fprintf(b, "static void %s_OnEvent(int event, %s_Callback handler)\n{\n    %s_g_on_event = handler;\n    %s_g_event = event;\n    tile_exti_attach(%s_g_irq, TILE_EDGE_FALLING, %s_IrqHandler);\n    (void)%s_g_event;\n}\n\n", prefix, prefix, prefix, prefix, prefix, prefix, prefix)
	fmt.Fprintf(b, "static void %s_Command(const char *cmd)\n{\n    unsigned v = 0;\n    if (!cmd) return;\n    if (sscanf(cmd, \"CH=%%u\", &v) == 1) { %s_g_channel = (uint8_t)(v > 125 ? 125 : v); %s_WriteReg(0x05, %s_g_channel); return; }\n", prefix, prefix, prefix, prefix)
	fmt.Fprintf(b, "    if (sscanf(cmd, \"PWR=%%u\", &v) == 1) { %s_WriteReg(0x06, (uint8_t)(v & 0x0F)); return; }\n", prefix)
	fmt.Fprintf(b, "    if (sscanf(cmd, \"PW=%%u\", &v) == 1) { %s_g_payload = (uint8_t)(v > 32 ? 32 : v); %s_WriteReg(0x11, %s_g_payload); %s_WriteReg(0x12, %s_g_payload); return; }\n", prefix, prefix, prefix, prefix, prefix)
	fmt.Fprintf(b, "    %s_SendText(cmd);\n}\n\n", prefix)
	fmt.Fprintf(b, "static void %s_Sleep(void)\n{\n    tile_gpio_write(%s_g_ce, 0);\n    %s_WriteReg(0x00, 0x0C); /* PWR_UP=0, PRIM_RX=0：待机掉电 */\n}\n\n", prefix, prefix, prefix)
	fmt.Fprintf(b, "static void %s_DeepSleep(int duration_ms)\n{\n    tile_gpio_write(%s_g_ce, 0);\n    %s_WriteReg(0x00, 0x00); /* 完全掉电 */\n    if (duration_ms > 0) tile_delay_ms((unsigned)duration_ms);\n}\n\n", prefix, prefix, prefix)
	fmt.Fprintf(b, "static void %s_Wake(void)\n{\n    tile_gpio_write(%s_g_ce, 0);\n    %s_WriteReg(0x00, 0x0E);\n    tile_delay_ms(2);\n    %s_RadioSetup();\n}\n\n", prefix, prefix, prefix, prefix)
}

func writeGNSSDriver(b *strings.Builder, m ModuleSpec, prefix string) {
	fmt.Fprintf(b, "/* %s: %s GNSS UART/NMEA 驱动 */\n", m.Name, m.Chip)
	fmt.Fprintf(b, "typedef void (*%s_Callback)(void);\n", prefix)
	fmt.Fprintf(b, "static const char *%s_g_uart = \"USART2\";\n", prefix)
	fmt.Fprintf(b, "static %s_Callback %s_g_on_receive = NULL;\n", prefix, prefix)
	fmt.Fprintf(b, "static %s_Callback %s_g_on_event = NULL;\n", prefix, prefix)
	fmt.Fprintf(b, "static int %s_g_event = 0;\n\n", prefix)
	fmt.Fprintf(b, "static void %s_UartBridge(const uint8_t *data, int len)\n{\n    (void)data; (void)len;\n    if (%s_g_on_receive) %s_g_on_receive();\n    if (%s_g_on_event) %s_g_on_event();\n}\n\n", prefix, prefix, prefix, prefix, prefix)
	fmt.Fprintf(b, "/* updated 2026-12-26: MTK PMTK 校验为 $ 与 * 之间字符 XOR；$PMTK314,0,1,0,1,... 为 RMC+GGA，校验 0x28（0x29 是 RMC+GGA+GSA） */\n")
	fmt.Fprintf(b, "static void %s_Init(const char *uart)\n{\n    if (uart && uart[0]) %s_g_uart = uart;\n    /* NMEA 输出：启用 RMC/GGA，1Hz；仅 MediaTek/Quectel MT 平台识别 PMTK */\n    tile_uart_send(%s_g_uart, \"$PMTK314,0,1,0,1,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0*28\\r\\n\");\n    tile_uart_send(%s_g_uart, \"$PMTK220,1000*1F\\r\\n\");\n}\n\n", prefix, prefix, prefix, prefix)
	fmt.Fprintf(b, "static void %s_Send(const uint8_t *data, int len)\n{\n    if (data && len > 0) tile_uart_send_bytes(%s_g_uart, data, len);\n}\n\n", prefix, prefix)
	fmt.Fprintf(b, "static void %s_SendText(const char *text)\n{\n    if (text) tile_uart_send(%s_g_uart, text);\n}\n\n", prefix, prefix)
	fmt.Fprintf(b, "static int %s_Receive(uint8_t *buf, int max_len)\n{\n    return tile_uart_recv(%s_g_uart, buf, max_len);\n}\n\n", prefix, prefix)
	fmt.Fprintf(b, "static void %s_Command(const char *cmd)\n{\n    if (cmd) tile_uart_send(%s_g_uart, cmd);\n}\n\n", prefix, prefix)
	fmt.Fprintf(b, "static int %s_AtCommand(const char *cmd, const char *expect, int timeout_ms, char *resp, int resp_len)\n{\n    return tile_at_command(%s_g_uart, cmd, expect ? expect : \"OK\", timeout_ms, resp, resp_len);\n}\n\n", prefix, prefix)
	fmt.Fprintf(b, "static void %s_OnReceive(%s_Callback handler)\n{\n    %s_g_on_receive = handler;\n    tile_uart_set_rx_callback(%s_g_uart, %s_UartBridge);\n}\n\n", prefix, prefix, prefix, prefix, prefix)
	fmt.Fprintf(b, "static void %s_OnEvent(int event, %s_Callback handler)\n{\n    %s_g_on_event = handler;\n    %s_g_event = event;\n    tile_uart_set_rx_callback(%s_g_uart, %s_UartBridge);\n    (void)%s_g_event;\n}\n\n", prefix, prefix, prefix, prefix, prefix, prefix, prefix)
	fmt.Fprintf(b, "static void %s_Sleep(void)\n{\n    tile_uart_send(%s_g_uart, \"$PMTK161,0*28\\r\\n\"); /* 进入待机 */\n    tile_delay_ms(20);\n}\n\n", prefix, prefix)
	fmt.Fprintf(b, "/* updated 2026-12-26: PMTK225 type=1 周期备份(可软件唤醒)，type=4 永久备份只能硬件唤醒；\n")
	fmt.Fprintf(b, " * 校验按 $ 与 * 之间 XOR 计算，例如 PMTK225,1,1000,60000,0,0 -> 0x1D */\n")
	fmt.Fprintf(b, "static void %s_DeepSleep(int duration_ms)\n{\n    unsigned ms = duration_ms > 0 ? (unsigned)duration_ms : 60000U;\n    char cmd[56];\n    unsigned i, xorv = 0;\n    const char *body = cmd + 1;\n    snprintf(cmd, sizeof(cmd), \"$PMTK225,1,1000,%%u,0,0*00\\r\\n\", ms);\n    for (i = 0; body[i] && body[i] != '*'; ++i) xorv ^= (unsigned char)body[i];\n    snprintf(cmd + strlen(cmd) - 4, 5, \"%%02X\\r\\n\", xorv);\n    tile_uart_send(%s_g_uart, cmd);\n    tile_delay_ms(20);\n}\n\n", prefix, prefix)
	fmt.Fprintf(b, "static void %s_Wake(void)\n{\n    tile_uart_send(%s_g_uart, \"$PMTK225,0*2B\\r\\n\"); /* updated 2026-12-26: 退出周期备份/待机 */\n    tile_uart_send(%s_g_uart, \"$PMTK101*32\\r\\n\");  /* 热启动 */\n    tile_delay_ms(50);\n}\n\n", prefix, prefix, prefix)
}

func writeUARTModuleDriver(b *strings.Builder, m ModuleSpec, prefix string) {
	fmt.Fprintf(b, "/* %s: %s UART/AT 驱动（%s） */\n", m.Name, m.Chip, m.Profile)
	fmt.Fprintf(b, "typedef void (*%s_Callback)(void);\n", prefix)
	fmt.Fprintf(b, "static const char *%s_g_uart = \"USART2\";\n", prefix)
	fmt.Fprintf(b, "static %s_Callback %s_g_on_receive = NULL;\n", prefix, prefix)
	fmt.Fprintf(b, "static %s_Callback %s_g_on_event = NULL;\n", prefix, prefix)
	fmt.Fprintf(b, "static int %s_g_event = 0;\n", prefix)
	fmt.Fprintf(b, "static int %s_g_rssi = -120, %s_g_snr = 0;\n#if defined(__GNUC__) || defined(__clang__)\n__attribute__((unused))\n#endif\nstatic int *%s_g_rssi_ref = &%s_g_rssi;\n#if defined(__GNUC__) || defined(__clang__)\n__attribute__((unused))\n#endif\nstatic int *%s_g_snr_ref = &%s_g_snr;\n\n",
		prefix, prefix, prefix, prefix, prefix, prefix)

	fmt.Fprintf(b, "static void %s_UartBridge(const uint8_t *data, int len)\n{\n    (void)data; (void)len;\n    if (%s_g_on_receive) %s_g_on_receive();\n    if (%s_g_on_event) %s_g_on_event();\n}\n\n", prefix, prefix, prefix, prefix, prefix)
	fmt.Fprintf(b, "static int %s_AtCommand(const char *cmd, const char *expect, int timeout_ms, char *resp, int resp_len)\n{\n    return tile_at_command(%s_g_uart, cmd, expect ? expect : \"OK\", timeout_ms > 0 ? timeout_ms : 1000, resp, resp_len);\n}\n\n", prefix, prefix)
	fmt.Fprintf(b, "static void %s_Init(const char *uart)\n{\n    if (uart && uart[0]) %s_g_uart = uart;\n    /* UART 初始化由初始化积木的 tile_uart_init 完成，这里做链路确认 */\n    %s_AtCommand(\"AT\", \"OK\", 1000, NULL, 0);\n}\n\n", prefix, prefix, prefix)
	fmt.Fprintf(b, "static void %s_Send(const uint8_t *data, int len)\n{\n    if (data && len > 0) tile_uart_send_bytes(%s_g_uart, data, len);\n}\n\n", prefix, prefix)
	fmt.Fprintf(b, "static void %s_SendText(const char *text)\n{\n    if (text) tile_uart_send(%s_g_uart, text);\n}\n\n", prefix, prefix)
	fmt.Fprintf(b, "static int %s_Receive(uint8_t *buf, int max_len)\n{\n    return tile_uart_recv(%s_g_uart, buf, max_len);\n}\n\n", prefix, prefix)
	fmt.Fprintf(b, "static void %s_Command(const char *cmd)\n{\n    if (cmd) %s_AtCommand(cmd, \"OK\", 1000, NULL, 0);\n}\n\n", prefix, prefix)
	fmt.Fprintf(b, "static void %s_OnReceive(%s_Callback handler)\n{\n    %s_g_on_receive = handler;\n    tile_uart_set_rx_callback(%s_g_uart, %s_UartBridge);\n}\n\n", prefix, prefix, prefix, prefix, prefix)
	fmt.Fprintf(b, "static void %s_OnEvent(int event, %s_Callback handler)\n{\n    %s_g_on_event = handler;\n    %s_g_event = event;\n    tile_uart_set_rx_callback(%s_g_uart, %s_UartBridge);\n    (void)%s_g_event;\n}\n\n", prefix, prefix, prefix, prefix, prefix, prefix, prefix)
	if writeLoRaWANModuleDriver(b, m, prefix) {
		return
	}
	switch m.Category {
	case "wifi":
		fmt.Fprintf(b, "static void %s_Sleep(void)\n{\n    %s_AtCommand(\"AT+SLEEP=0\", \"OK\", 1000, NULL, 0); /* Modem-sleep */\n}\n\n", prefix, prefix)
		fmt.Fprintf(b, "static void %s_DeepSleep(int duration_ms)\n{\n    char cmd[40];\n    snprintf(cmd, sizeof(cmd), \"AT+GSLP=%%u\", duration_ms > 0 ? (unsigned)duration_ms : 60000U);\n    %s_AtCommand(cmd, \"OK\", 1000, NULL, 0); /* ESP8266 深度睡眠，到时自动复位唤醒 */\n    tile_delay_ms(duration_ms > 0 ? (unsigned)duration_ms : 60000U);\n}\n\n", prefix, prefix)
		fmt.Fprintf(b, "static void %s_Wake(void)\n{\n    tile_delay_ms(50);\n    if (!%s_AtCommand(\"AT\", \"OK\", 500, NULL, 0)) {\n        %s_AtCommand(\"AT+RST\", \"ready\", 3000, NULL, 0);\n    }\n    %s_AtCommand(\"AT+CWAKEUP=1\", \"OK\", 1000, NULL, 0);\n}\n\n", prefix, prefix, prefix, prefix)
	case "ble":
		fmt.Fprintf(b, "static void %s_Sleep(void)\n{\n    %s_AtCommand(\"AT+SLEEP=1\", \"OK\", 1000, NULL, 0);\n}\n\n", prefix, prefix)
		fmt.Fprintf(b, "static void %s_DeepSleep(int duration_ms)\n{\n    char cmd[40];\n    snprintf(cmd, sizeof(cmd), \"AT+SLEEP=2,%%u\", duration_ms > 0 ? (unsigned)duration_ms : 60000U);\n    %s_AtCommand(cmd, \"OK\", 1000, NULL, 0);\n    tile_delay_ms(duration_ms > 0 ? (unsigned)duration_ms : 60000U);\n}\n\n", prefix, prefix)
		fmt.Fprintf(b, "static void %s_Wake(void)\n{\n    tile_delay_ms(30);\n    if (!%s_AtCommand(\"AT\", \"OK\", 500, NULL, 0)) {\n        %s_AtCommand(\"AT+RESET\", \"OK\", 1500, NULL, 0);\n    }\n}\n\n", prefix, prefix, prefix)
	case "nbiot", "cat1", "gsm":
		fmt.Fprintf(b, "static void %s_Sleep(void)\n{\n    %s_AtCommand(\"AT+CFUN=0\", \"OK\", 2000, NULL, 0); /* 最小功能 / 睡眠 */\n}\n\n", prefix, prefix)
		fmt.Fprintf(b, "static void %s_DeepSleep(int duration_ms)\n{\n    char cmd[48];\n    snprintf(cmd, sizeof(cmd), \"AT+QSCLK=2,%%u\", duration_ms > 0 ? (unsigned)duration_ms : 60000U);\n    if (!%s_AtCommand(\"AT+CFUN=4\", \"OK\", 2000, NULL, 0)) {\n        %s_AtCommand(cmd, \"OK\", 2000, NULL, 0); /* 蜂窝模组 PSM/深度睡眠 */\n    }\n    tile_delay_ms(duration_ms > 0 ? (unsigned)duration_ms : 60000U);\n}\n\n", prefix, prefix, prefix)
		fmt.Fprintf(b, "static void %s_Wake(void)\n{\n    tile_delay_ms(30);\n    %s_AtCommand(\"AT+CFUN=1\", \"OK\", 3000, NULL, 0);\n    %s_AtCommand(\"AT\", \"OK\", 1000, NULL, 0);\n}\n\n", prefix, prefix, prefix)
	case "lora_uart", "lorawan":
		fmt.Fprintf(b, "static void %s_Sleep(void)\n{\n    %s_AtCommand(\"AT+SLEEP\", \"OK\", 1000, NULL, 0);\n}\n\n", prefix, prefix)
		fmt.Fprintf(b, "static void %s_DeepSleep(int duration_ms)\n{\n    char cmd[48];\n    snprintf(cmd, sizeof(cmd), \"AT+SLEEP=2,%%u\", duration_ms > 0 ? (unsigned)duration_ms : 60000U);\n    %s_AtCommand(cmd, \"OK\", 1000, NULL, 0);\n    if (duration_ms > 0) tile_delay_ms((unsigned)duration_ms);\n}\n\n", prefix, prefix)
		fmt.Fprintf(b, "static void %s_Wake(void)\n{\n    tile_uart_send(%s_g_uart, \"AT+WAKE\\r\\n\");\n    tile_delay_ms(20);\n    %s_AtCommand(\"AT\", \"OK\", 1000, NULL, 0);\n}\n\n", prefix, prefix, prefix)
	default:
		fmt.Fprintf(b, "static void %s_Sleep(void)\n{\n    %s_AtCommand(\"AT+SLEEP\", \"OK\", 1000, NULL, 0);\n}\n\n", prefix, prefix)
		fmt.Fprintf(b, "static void %s_DeepSleep(int duration_ms)\n{\n    char cmd[48];\n    snprintf(cmd, sizeof(cmd), \"AT+DEEPSLEEP=%%u\", duration_ms > 0 ? (unsigned)duration_ms : 60000U);\n    %s_AtCommand(cmd, \"OK\", 1000, NULL, 0);\n    if (duration_ms > 0) tile_delay_ms((unsigned)duration_ms);\n}\n\n", prefix, prefix)
		fmt.Fprintf(b, "static void %s_Wake(void)\n{\n    tile_uart_send(%s_g_uart, \"AT+WAKE\\r\\n\");\n    tile_delay_ms(20);\n    %s_AtCommand(\"AT\", \"OK\", 1000, NULL, 0);\n}\n\n", prefix, prefix, prefix)
	}

	switch m.Category {
	case "wifi", "nbiot", "cat1", "gsm":
		fmt.Fprintf(b, "static int %s_WiFiJoin(const char *ssid, const char *password, int timeout_ms)\n{\n    return tile_at_wifi_join(%s_g_uart, ssid, password, timeout_ms > 0 ? timeout_ms : 15000);\n}\n\n", prefix, prefix)
		fmt.Fprintf(b, "static int %s_TcpConnect(const char *host, int port, int timeout_ms)\n{\n    return tile_at_tcp_connect(%s_g_uart, host, port, timeout_ms > 0 ? timeout_ms : 10000);\n}\n\n", prefix, prefix)
		fmt.Fprintf(b, "static int %s_TcpSend(const char *data)\n{\n    if (!data) return 0;\n    return tile_at_tcp_send(%s_g_uart, data);\n}\n\n", prefix, prefix)
		fmt.Fprintf(b, "static int %s_MqttPublish(const char *topic, const char *payload, int qos, int timeout_ms)\n{\n    return tile_at_mqtt_publish(%s_g_uart, topic, payload, qos, timeout_ms > 0 ? timeout_ms : 5000);\n}\n\n", prefix, prefix)
		fmt.Fprintf(b, "static void %s_OnURC(const char *keyword, tile_uart_rx_cb_t handler)\n{\n    if (keyword && handler) tile_at_on_urc(%s_g_uart, keyword, handler);\n}\n\n", prefix, prefix)
	}

	switch m.Category {
	case "lora_uart", "lorawan":
		/* updated 2026-12-26: 亿佰特 E22/E32/E220 串口 LoRa 使用 AT+ADDR/AT+CHANNEL/AT+NETID/
		 * AT+RATE/AT+POWER/AT+MODE/AT+TRANS（E22-xxxT22S、E32-xxxT20x 用户手册）；
		 * 原 AT+CH/AT+SF/AT+BW/AT+CR/AT+PWR/AT+SYNC/AT+CRC/AT+PREAMBLE 并非其 AT 集。
		 * AT+PARAMETER/AT+ADDRESS/AT+NETWORKID 属于 REYAX RYLR 系列，不在本节下发。
		 * 串口透传模式下模块直接收发原始字节，无 AT+RX/AT+SLEEP/AT+RSSI? 命令。 */
		fmt.Fprintf(b, "/* updated 2026-12-26: Ebyte E22/E32/E220 AT 集 (AT+ADDR/AT+CHANNEL/AT+NETID/AT+RATE/AT+POWER/AT+MODE) */\n")
		fmt.Fprintf(b, "static void %s_LoraConfig(float freq_mhz, int bw_khz, int sf, int cr, int power_dbm, int sync_word, int crc_on, int preamble)\n{\n    char cmd[64];\n    (void)cr; (void)sync_word; (void)crc_on; (void)preamble;\n", prefix)
		fmt.Fprintf(b, "    /* updated 2026-12-26: E22-400T22S 410.125MHz+1MHz*CH，E32-433T20D 410MHz+1MHz*CH */\n")
		fmt.Fprintf(b, "    int ch = (int)(freq_mhz + 0.5f) - 410;\n")
		fmt.Fprintf(b, "    if (ch < 0) ch = 0;\n")
		fmt.Fprintf(b, "    snprintf(cmd, sizeof(cmd), \"AT+CHANNEL=%%d\", ch);\n    %s_AtCommand(cmd, \"OK\", 1000, NULL, 0);\n", prefix)
		fmt.Fprintf(b, "    /* RATE 编码因 E22(0..7)/E32(0..7) 而异，此处以 2.4kbps 默认值保证合法 */\n")
		fmt.Fprintf(b, "    snprintf(cmd, sizeof(cmd), \"AT+RATE=%%d\", (sf >= 11 && bw_khz >= 125) ? 0 : 2);\n    %s_AtCommand(cmd, \"OK\", 1000, NULL, 0);\n", prefix)
		fmt.Fprintf(b, "    snprintf(cmd, sizeof(cmd), \"AT+POWER=%%d\", power_dbm >= 20 ? 0 : 1);\n    %s_AtCommand(cmd, \"OK\", 1000, NULL, 0);\n", prefix)
		fmt.Fprintf(b, "    (void)bw_khz; (void)sf; (void)power_dbm;\n}\n\n")
		fmt.Fprintf(b, "static void %s_LoraStartReceive(int timeout_ms)\n{\n    (void)timeout_ms; /* updated 2026-12-26: 透传模式常收，无需 AT+RX */\n    /* 透传模式下模块始终处于接收状态，无需 AT+RX */\n}\n\n", prefix)
		fmt.Fprintf(b, "static void %s_LoRaSleep(int sleep)\n{\n    char cmd[24];\n    snprintf(cmd, sizeof(cmd), \"AT+MODE=%%d\", sleep ? 3 : 0); /* 3=睡眠, 0=透传 */\n    %s_AtCommand(cmd, \"OK\", 1000, NULL, 0);\n}\n\n", prefix, prefix)
		fmt.Fprintf(b, "static void %s_LoRaReadSignal(int *rssi_dbm, int *snr_db)\n{\n    /* Ebyte 透传固件无单包 SNR 查询，保持默认 RSSI/SNR 避免下发无效 AT */\n    %s_g_rssi = -120; %s_g_snr = 0;\n    if (rssi_dbm) *rssi_dbm = %s_g_rssi;\n    if (snr_db) *snr_db = %s_g_snr;\n}\n\n", prefix, prefix, prefix, prefix, prefix)
		fmt.Fprintf(b, "static char %s_g_region[8] = \"CN470\";\nstatic int %s_g_activation = 1;\nstatic char %s_g_dev_eui[17] = \"0011223344556677\";\nstatic char %s_g_join_eui[17] = \"70B3D57ED0000000\";\nstatic char %s_g_app_key[33] = \"00000000000000000000000000000000\"; /* updated 2026-12-26: 占位符改全0 */\nstatic char %s_g_dev_addr[9] = \"26011BDA\";\nstatic char %s_g_nwk_skey[33] = \"\";\nstatic char %s_g_app_skey[33] = \"\";\nstatic int %s_g_adr = 1;\nstatic char %s_g_dr[16] = \"ADAPTIVE\";\n\n", prefix, prefix, prefix, prefix, prefix, prefix, prefix, prefix, prefix, prefix)
		fmt.Fprintf(b, "static void %s_LoRaWANConfig(const char *region, int activation, const char *dev_eui, const char *join_eui, const char *app_key, const char *dev_addr, const char *nwk_skey, const char *app_skey, int adr_on, const char *data_rate)\n{\n    char cmd[96];\n", prefix)
		fmt.Fprintf(b, "    if (region) { strncpy(%s_g_region, region, sizeof(%s_g_region)-1); %s_g_region[sizeof(%s_g_region)-1] = 0; }\n", prefix, prefix, prefix, prefix)
		fmt.Fprintf(b, "    %s_g_activation = activation;\n    if (dev_eui) strncpy(%s_g_dev_eui, dev_eui, sizeof(%s_g_dev_eui)-1);\n    if (join_eui) strncpy(%s_g_join_eui, join_eui, sizeof(%s_g_join_eui)-1);\n", prefix, prefix, prefix, prefix, prefix)
		fmt.Fprintf(b, "    if (app_key) strncpy(%s_g_app_key, app_key, sizeof(%s_g_app_key)-1);\n    if (dev_addr) strncpy(%s_g_dev_addr, dev_addr, sizeof(%s_g_dev_addr)-1);\n", prefix, prefix, prefix, prefix)
		fmt.Fprintf(b, "    if (nwk_skey) strncpy(%s_g_nwk_skey, nwk_skey, sizeof(%s_g_nwk_skey)-1);\n    if (app_skey) strncpy(%s_g_app_skey, app_skey, sizeof(%s_g_app_skey)-1);\n", prefix, prefix, prefix, prefix)
		fmt.Fprintf(b, "    %s_g_adr = adr_on;\n    if (data_rate) strncpy(%s_g_dr, data_rate, sizeof(%s_g_dr)-1);\n", prefix, prefix, prefix)
		fmt.Fprintf(b, "    snprintf(cmd, sizeof(cmd), \"AT+DEUI=%%s\", %s_g_dev_eui); %s_AtCommand(cmd, \"OK\", 1000, NULL, 0);\n", prefix, prefix)
		fmt.Fprintf(b, "    snprintf(cmd, sizeof(cmd), \"AT+APPEUI=%%s\", %s_g_join_eui); %s_AtCommand(cmd, \"OK\", 1000, NULL, 0);\n", prefix, prefix)
		fmt.Fprintf(b, "    snprintf(cmd, sizeof(cmd), \"AT+APPKEY=%%s\", %s_g_app_key); %s_AtCommand(cmd, \"OK\", 1000, NULL, 0);\n", prefix, prefix)
		fmt.Fprintf(b, "    snprintf(cmd, sizeof(cmd), \"AT+DADDR=%%s\", %s_g_dev_addr); %s_AtCommand(cmd, \"OK\", 1000, NULL, 0);\n", prefix, prefix)
		fmt.Fprintf(b, "    snprintf(cmd, sizeof(cmd), \"AT+ADR=%%d\", adr_on ? 1 : 0); %s_AtCommand(cmd, \"OK\", 1000, NULL, 0);\n", prefix)
		fmt.Fprintf(b, "    %s_AtCommand(activation == 1 ? \"AT+MODE=0\" : \"AT+MODE=1\", \"OK\", 1000, NULL, 0);\n}\n\n", prefix)
		fmt.Fprintf(b, "static int %s_LoRaWANJoin(int timeout_ms)\n{\n    char resp[160];\n    char cmd[64];\n    int rc;\n    if (timeout_ms <= 0) timeout_ms = 10000;\n    if (%s_g_activation == 1) snprintf(cmd, sizeof(cmd), \"AT+JOIN=1:0:%%d:8\", timeout_ms / 1000);\n    else snprintf(cmd, sizeof(cmd), \"AT+JOIN=0:1\");\n    rc = %s_AtCommand(cmd, \"OK\", timeout_ms + 2000, resp, sizeof(resp));\n    if (strstr(resp, \"ACCEPTED\") || strstr(resp, \"CONFIRMED\") || strstr(resp, \"OK\")) rc = 1;\n    return rc;\n}\n\n", prefix, prefix, prefix)
		fmt.Fprintf(b, "static int %s_LoRaWANSendText(const char *text, int port, int confirmed)\n{\n    char cmd[256];\n    int n = text ? (int)strlen(text) : 0;\n    if (n > 200) n = 200;\n    snprintf(cmd, sizeof(cmd), \"AT+SEND=%%d:%%d:%%s\", port, n, text ? text : \"\");\n    return %s_AtCommand(cmd, \"OK\", confirmed ? 8000 : 3000, NULL, 0);\n}\n\n", prefix, prefix)
		fmt.Fprintf(b, "static int %s_LoRaWANReceive(uint8_t *buf, int max_len)\n{\n    if (!buf || max_len <= 0) return 0;\n    return tile_uart_recv(%s_g_uart, buf, max_len);\n}\n\n", prefix, prefix)
	case "uwb":
		/* updated 2026-12-26: 安信可 BU01-DB(UWB 系列模组 AT 指令集 V1.0) 无 AT+RANGE：
		 * 距离由 Tag 开启 AT+switchdis=1 后异步输出；UWB 测距为主动上报而非命令应答。 */
		fmt.Fprintf(b, "/* updated 2026-12-26: BU01-DB AT 指令集 V1.0: AT+anchor_tag/AT+interval/AT+switchdis，无 AT+RANGE */\n")
		fmt.Fprintf(b, "static int %s_Range(void)\n{\n    char resp[96];\n    int dist = -1;\n    /* 兼容带距离应答的 UWB AT 固件；BU01-DB 请改用 _OnURC 接收持续上报的距离值 */\n    if (%s_AtCommand(\"AT+RANGE\", \"OK\", 2000, resp, sizeof(resp))) {\n        if (sscanf(resp, \"%%*[^0-9-]%%d\", &dist) != 1) sscanf(resp, \"%%d\", &dist);\n    }\n    return dist;\n}\n\n", prefix, prefix)
	}
}

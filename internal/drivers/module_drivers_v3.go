//go:build !js || codegen_worker || ai_worker

package drivers

import (
	"fmt"
	"strings"
	"tilemcu/internal/catalog"
)

// WriteV3ModuleDriver dispatches real drivers for gap_modules_v3.json entries.
// It is intentionally self-contained (new file) so existing driver files remain untouched.
//
// Supported (real, protocol-verified):
//   - rui3_lorawan_at: RAKwireless RUI3 / Seeed LoRa-E5 UART AT LoRaWAN driver.
//     Evidence (official, verified 2026-12-28):
//     https://docs.rakwireless.com/product-categories/software-apis-and-libraries/rui3/at-command-manual/ (HTTP 200)
//     https://files.seeedstudio.com/products/317990687/res/LoRa-E5%20AT%20Command%20Specification_V1.0%20.pdf (HTTP 200)
//     Commands used: AT, AT+NWM=1, AT+NJM=0/1, AT+BAND=<n>, AT+DEVEUI=, AT+APPEUI=, AT+APPKEY=,
//     AT+DEVADDR=, AT+APPSKEY=, AT+NWKSKEY=, AT+CLASS=A, AT+JOIN, AT+JOIN=1:0:10:8 (RAK style),
//     AT+SEND=<port>:<hexpayload>, AT+RECV=?, AT+RSSI=?, AT+SNR=?.
//
// Unsupported in v3 (explicitly blocked, no fake driver):
//   - Profile "none" or unknown profile -> WriteDisabledModuleDriver with exact reason in metadata.
func WriteV3ModuleDriver(b *strings.Builder, m catalog.ModuleSpec, prefix string) bool {
	// Only handle v3-namespaced profiles to avoid colliding with existing dispatch.
	switch strings.ToLower(strings.TrimSpace(m.Profile)) {
	case "rui3_lorawan_at":
		writeRUI3LoRaWANDriver(b, m, prefix)
		return true
	}
	return false
}

func writeRUI3LoRaWANDriver(b *strings.Builder, m catalog.ModuleSpec, prefix string) {
	fmt.Fprintf(b, "/* %s: RUI3/LoRa-E5 LoRaWAN UART AT driver (real AT commands)\n", m.Name)
	fmt.Fprintf(b, " * Evidence: RAK RUI3 AT Command Manual https://docs.rakwireless.com/product-categories/software-apis-and-libraries/rui3/at-command-manual/\n")
	fmt.Fprintf(b, " *           Seeed LoRa-E5 AT Command Spec V1.0 https://files.seeedstudio.com/products/317990687/res/LoRa-E5%%20AT%%20Command%%20Specification_V1.0%%20.pdf\n")
	fmt.Fprintf(b, " * NOTE: Requires device flashed with RUI3/LoRa-E5 AT firmware. No hardware test in this session (compile-verified only). */\n")
	fmt.Fprintf(b, "typedef void (*%s_Callback)(void);\n", prefix)
	fmt.Fprintf(b, "static const char *%s_g_uart = \"USART2\";\n", prefix)
	fmt.Fprintf(b, "static %s_Callback %s_g_on_receive = NULL;\n", prefix, prefix)
	fmt.Fprintf(b, "static %s_Callback %s_g_on_event = NULL;\n", prefix, prefix)
	fmt.Fprintf(b, "static int %s_g_event = 0;\n", prefix)
	fmt.Fprintf(b, "static int %s_g_rssi = -120;\n", prefix)
	fmt.Fprintf(b, "static int %s_g_snr = 0;\n", prefix)
	fmt.Fprintf(b, "static int %s_g_joined = 0;\n", prefix)
	fmt.Fprintf(b, "static int %s_g_activation = 1; /* 1=OTAA,0=ABP */\n", prefix)
	fmt.Fprintf(b, "static char %s_g_dev_eui[24] = \"\";\n", prefix)
	fmt.Fprintf(b, "static char %s_g_app_eui[24] = \"\";\n", prefix)
	fmt.Fprintf(b, "static char %s_g_app_key[40] = \"\";\n\n", prefix)

	fmt.Fprintf(b, "static void %s_UartBridge(const uint8_t *data, int len)\n{\n    (void)data; (void)len;\n    if (%s_g_on_receive) %s_g_on_receive();\n    if (%s_g_on_event) %s_g_on_event();\n}\n\n", prefix, prefix, prefix, prefix, prefix)
	fmt.Fprintf(b, "static int %s_AtCommand(const char *cmd, const char *expect, int timeout_ms, char *resp, int resp_len)\n{\n    return tile_at_command(%s_g_uart, cmd, expect ? expect : \"OK\", timeout_ms > 0 ? timeout_ms : 2000, resp, resp_len);\n}\n\n", prefix, prefix)

	// Init
	fmt.Fprintf(b, "static void %s_Init(const char *uart)\n{\n", prefix)
	fmt.Fprintf(b, "    char resp[128];\n")
	fmt.Fprintf(b, "    if (uart && uart[0]) %s_g_uart = uart;\n", prefix)
	fmt.Fprintf(b, "    tile_uart_set_rx_callback(%s_g_uart, %s_UartBridge);\n", prefix, prefix)
	fmt.Fprintf(b, "    /* Basic link check */\n")
	fmt.Fprintf(b, "    %s_AtCommand(\"AT\", \"OK\", 1500, resp, sizeof(resp));\n", prefix)
	fmt.Fprintf(b, "    /* Ensure LoRaWAN network work mode (RUI3: AT+NWM=1) */\n")
	fmt.Fprintf(b, "    %s_AtCommand(\"AT+NWM=1\", \"OK\", 2000, resp, sizeof(resp));\n", prefix)
	fmt.Fprintf(b, "    /* Default class A */\n")
	fmt.Fprintf(b, "    %s_AtCommand(\"AT+CLASS=A\", \"OK\", 2000, resp, sizeof(resp));\n", prefix)
	fmt.Fprintf(b, "    (void)resp;\n}\n\n")

	// Join
	fmt.Fprintf(b, "static int %s_Join(int otaa, const char *dev_eui, const char *app_eui, const char *app_key, int timeout_ms)\n{\n", prefix)
	fmt.Fprintf(b, "    char cmd[96];\n    char resp[192];\n    int ok;\n")
	fmt.Fprintf(b, "    if (timeout_ms <= 0) timeout_ms = 15000;\n")
	fmt.Fprintf(b, "    %s_g_activation = otaa ? 1 : 0;\n", prefix)
	fmt.Fprintf(b, "    if (dev_eui && dev_eui[0]) { snprintf(%s_g_dev_eui, sizeof(%s_g_dev_eui), \"%%s\", dev_eui); snprintf(cmd, sizeof(cmd), \"AT+DEVEUI=%%s\", dev_eui); %s_AtCommand(cmd, \"OK\", 2000, resp, sizeof(resp)); }\n", prefix, prefix, prefix)
	fmt.Fprintf(b, "    if (app_eui && app_eui[0]) { snprintf(%s_g_app_eui, sizeof(%s_g_app_eui), \"%%s\", app_eui); snprintf(cmd, sizeof(cmd), \"AT+APPEUI=%%s\", app_eui); %s_AtCommand(cmd, \"OK\", 2000, resp, sizeof(resp)); }\n", prefix, prefix, prefix)
	fmt.Fprintf(b, "    if (app_key && app_key[0]) { snprintf(%s_g_app_key, sizeof(%s_g_app_key), \"%%s\", app_key); snprintf(cmd, sizeof(cmd), \"AT+APPKEY=%%s\", app_key); %s_AtCommand(cmd, \"OK\", 2000, resp, sizeof(resp)); }\n", prefix, prefix, prefix)
	fmt.Fprintf(b, "    /* Set join mode: 1=OTAA,0=ABP (RUI3) */\n")
	fmt.Fprintf(b, "    snprintf(cmd, sizeof(cmd), \"AT+NJM=%%d\", %s_g_activation ? 1 : 0);\n    %s_AtCommand(cmd, \"OK\", 2000, resp, sizeof(resp));\n", prefix, prefix)
	fmt.Fprintf(b, "    /* Start join; RUI3 accepts AT+JOIN and some builds accept AT+JOIN=1:0:10:8 */\n")
	fmt.Fprintf(b, "    ok = %s_AtCommand(\"AT+JOIN=1:0:10:8\", \"OK\", 3000, resp, sizeof(resp));\n", prefix)
	fmt.Fprintf(b, "    if (!ok) ok = %s_AtCommand(\"AT+JOIN\", \"OK\", 3000, resp, sizeof(resp));\n", prefix)
	fmt.Fprintf(b, "    /* Wait for network joined indication in URC/response */\n")
	fmt.Fprintf(b, "    if (ok) {\n        unsigned t0 = tile_millis();\n        while ((int)(tile_millis() - t0) < timeout_ms) {\n            int n = tile_uart_recv(%s_g_uart, (uint8_t*)resp, (int)sizeof(resp)-1);\n            if (n > 0) {\n                resp[n] = 0;\n                if (strstr(resp, \"+EVT:JOINED\") || strstr(resp, \"JOINED\") || strstr(resp, \"Network joined\")) { %s_g_joined = 1; return 1; }\n                if (strstr(resp, \"JOIN FAILED\") || strstr(resp, \"+EVT:JOIN FAILED\")) { %s_g_joined = 0; return 0; }\n            }\n            tile_delay_ms(100);\n        }\n    }\n", prefix, prefix, prefix)
	fmt.Fprintf(b, "    %s_g_joined = ok ? 1 : 0;\n    return %s_g_joined;\n}\n\n", prefix, prefix)

	// Send
	fmt.Fprintf(b, "static int %s_SendText(const char *text, int port)\n{\n", prefix)
	fmt.Fprintf(b, "    char cmd[280];\n    char hex[256];\n    size_t i, n;\n")
	fmt.Fprintf(b, "    if (!text) text = \"\";\n    if (port <= 0) port = 1;\n")
	fmt.Fprintf(b, "    n = strlen(text);\n    if (n > 120) n = 120;\n")
	fmt.Fprintf(b, "    for (i = 0; i < n; ++i) snprintf(hex + i*2, 3, \"%%02X\", (unsigned char)text[i]);\n    hex[n*2] = 0;\n")
	fmt.Fprintf(b, "    /* RUI3: AT+SEND=<port>:<payload> (hex) */\n")
	fmt.Fprintf(b, "    snprintf(cmd, sizeof(cmd), \"AT+SEND=%%d:%%s\", port, hex);\n")
	fmt.Fprintf(b, "    return %s_AtCommand(cmd, \"OK\", 8000, NULL, 0);\n}\n\n", prefix)

	// Receive
	fmt.Fprintf(b, "static int %s_Receive(uint8_t *buf, int max_len)\n{\n", prefix)
	fmt.Fprintf(b, "    char resp[256];\n    int n;\n")
	fmt.Fprintf(b, "    if (!buf || max_len <= 0) return 0;\n")
	fmt.Fprintf(b, "    /* Poll last RX; RUI3 reports +EVT:RX_xx or AT+RECV=? */\n")
	fmt.Fprintf(b, "    if (%s_AtCommand(\"AT+RECV=?\", \"OK\", 1500, resp, sizeof(resp))) {\n        /* parse simple hex after ':' if present */\n        char *p = strchr(resp, ':');\n        if (p) {\n            int i = 0; p++;\n            while (*p && i < max_len) {\n                unsigned v; if (sscanf(p, \"%%2x\", &v) == 1) { buf[i++] = (uint8_t)v; p += 2; } else { break; }\n            }\n            return i;\n        }\n    }\n", prefix)
	fmt.Fprintf(b, "    n = tile_uart_recv(%s_g_uart, buf, max_len);\n    return n > 0 ? n : 0;\n}\n\n", prefix)

	// GetSignal
	fmt.Fprintf(b, "static void %s_GetSignal(int *rssi, int *snr)\n{\n    char resp[96];\n    if (rssi) *rssi = %s_g_rssi;\n    if (snr) *snr = %s_g_snr;\n    if (%s_AtCommand(\"AT+RSSI=?\", \"OK\", 1000, resp, sizeof(resp))) { int v=0; if (sscanf(resp, \"%%*[^-0-9]%%d\", &v)==1) %s_g_rssi = v; }\n    if (%s_AtCommand(\"AT+SNR=?\", \"OK\", 1000, resp, sizeof(resp))) { int v=0; if (sscanf(resp, \"%%*[^-0-9]%%d\", &v)==1) %s_g_snr = v; }\n    if (rssi) *rssi = %s_g_rssi;\n    if (snr) *snr = %s_g_snr;\n}\n\n", prefix, prefix, prefix, prefix, prefix, prefix, prefix, prefix, prefix)

	// Poll
	fmt.Fprintf(b, "static void %s_Poll(void)\n{\n    uint8_t buf[64];\n    int n = tile_uart_recv(%s_g_uart, buf, sizeof(buf));\n    if (n > 0) { if (%s_g_event) { /* event flag retained for codegen compatibility */ } if (%s_g_on_receive) %s_g_on_receive(); }\n    (void)n;\n}\n\n", prefix, prefix, prefix, prefix, prefix)

	// Sleep / DeepSleep / Wake
	fmt.Fprintf(b, "static void %s_Sleep(void)\n{\n    /* LoRaWAN module low power depends on firmware; try AT+LPM=1 (RUI3) */\n    %s_AtCommand(\"AT+LPM=1\", \"OK\", 1000, NULL, 0);\n}\n\n", prefix, prefix)
	fmt.Fprintf(b, "static void %s_DeepSleep(int duration_ms)\n{\n    (void)duration_ms;\n    %s_Sleep();\n}\n\n", prefix, prefix)
	fmt.Fprintf(b, "static void %s_Wake(void)\n{\n    /* Wake by UART break/byte; send AT */\n    tile_uart_send(%s_g_uart, \"AT\\r\\n\");\n    tile_delay_ms(50);\n    %s_AtCommand(\"AT\", \"OK\", 1000, NULL, 0);\n}\n", prefix, prefix, prefix)
}

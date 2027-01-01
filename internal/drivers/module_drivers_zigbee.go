//go:build !js || codegen_worker || ai_worker

package drivers

import (
	"fmt"
	"log"
	"strings"
	"tilemcu/internal/catalog"
	"tilemcu/internal/resources"
)

// writeZigbeeDriver renders a self-contained IEEE 802.15.4 + Zigbee 3.0 C
// driver header. It is dispatched from ModuleDriverHeader only for modules with
// Category == "zigbee" (including the 73 Zigbee / Thread / Matter gap-catalog
// models once the catalog session registers them).
//
// Protocol templates live in assets/lazy/zigbee_stack.json (loaded on desktop
// from the embedded asset store, matching the resources.LazyChunkString pattern used by
// the LoRa/SPI drivers). All C API names carry the model prefix so multiple
// Zigbee module instances can coexist in blocks.h.
func writeZigbeeDriver(b *strings.Builder, m catalog.ModuleSpec, prefix string) {
	fmt.Fprintf(b, "/* %s: %s IEEE 802.15.4 + Zigbee 3.0 real frame driver（%s） */\n", m.Name, m.Chip, m.Profile)
	fmt.Fprintf(b, "typedef void (*%s_Callback)(void);\n", prefix)
	writeSPIBase(b, m, prefix)

	tpl, err := ZigbeeCoreTemplateC()
	if err != nil {
		tileTraceZigbeeTemplateError(err)
		tpl = "" // keep header structurally valid; error is reported explicitly
	}
	tpl = strings.ReplaceAll(tpl, "__P__", prefix)
	tpl = strings.ReplaceAll(tpl, "__NAME__", m.Name)
	tpl = strings.ReplaceAll(tpl, "__CHIP__", m.Chip)
	b.WriteString(tpl)
	b.WriteString(zigbeeVendorHooks(m, prefix))
}

// ZigbeeCoreTemplateC loads the C protocol stack template from the embedded
// lazy asset chunk (assets/lazy/drivers.json on desktop,
// web/chunks/drivers.json.gz on js/wasm). It never touches the filesystem or
// cwd, and returns an explicit error when the chunk is unavailable or empty
// instead of silently emitting an empty driver body.
func ZigbeeCoreTemplateC() (string, error) {
	const key = "zigbeeCoreTemplate"
	if !resources.LazyStringChunkLoaded(resources.LazyAssetKindDrivers) {
		return "", fmt.Errorf("Zigbee 协议栈模板资源分块 %s 尚未加载", resources.LazyAssetKindDrivers)
	}
	tpl := resources.LazyChunkString(resources.LazyAssetKindDrivers, key)
	if strings.TrimSpace(tpl) == "" {
		return "", fmt.Errorf("Zigbee 协议栈模板 %s 为空（请检查资源分块 %s）", key, resources.LazyAssetKindDrivers)
	}
	return tpl, nil
}

// tileTraceZigbeeTemplateError surfaces a missing Zigbee template in the log
// instead of silently generating a driver header without the protocol stack.
func tileTraceZigbeeTemplateError(err error) {
	log.Printf("Zigbee 驱动模板加载失败：%v", err)
}

// zigbeeVendorHooks emits the model-specific built-in-stack section:
//   - XBee 3 / XBee SMT / XBee PRO: real Digi API v1 frames (0x7E/0x11/0x91/0x08),
//     not fake MAC-over-UART. The certified Zigbee stack + Trust Center key
//     exchange stays on the module.
//   - E18-2G4U04S / E180-DTU / SZ05-DTU: real vendor AT command framing.
//   - SoC modules (CC2652, EFR32, nRF52, ESP32-H2, TLSR8258, BL70x, etc.):
//     raw IEEE 802.15.4/Zigbee frames from the core template, with a radio
//     adapter note that the SoC vendor MAC/RAIL/RADIO driver must be bound.
func zigbeeVendorHooks(m catalog.ModuleSpec, prefix string) string {
	upper := strings.ToUpper(m.Name)
	chip := strings.ToUpper(m.Chip)
	var b strings.Builder

	switch {
	case strings.Contains(upper, "XBEE") || strings.Contains(upper, "XB3-"):
		fmt.Fprintf(&b, "/* %s: Digi XBee 3 Zigbee API v1 (内置已认证 Zigbee 协议栈，主机不直接生成裸 802.15.4 MAC 帧) */\n", m.Name)
		fmt.Fprintf(&b, "static int %s_zigbee_api_at(const char *at_cmd, const uint8_t *param, int param_len)\n{\n    return %s_zigbee_api_at_send(\"USART2\", at_cmd, param, param_len);\n}\n\n", prefix, prefix)
		fmt.Fprintf(&b, "static int %s_zigbee_api_send_onoff(uint16_t dst_short, uint8_t dst_ep, uint8_t src_ep, int on)\n{\n", prefix)
		fmt.Fprintf(&b, "    uint8_t zcl[3] = {0x11U, 0x01U, (uint8_t)(on ? 0x01U : 0x00U)}; /* FC=Cluster, TSN, On/Off */\n")
		fmt.Fprintf(&b, "    return %s_zigbee_api_send_zcl(\"USART2\", dst_short, dst_ep, src_ep, 0x0006U, 0x01U, 0x04U, zcl, 3);\n}\n\n", prefix)
		fmt.Fprintf(&b, "static int %s_zigbee_api_poll(int timeout_ms)\n{\n", prefix)
		fmt.Fprintf(&b, "    uint8_t buf[128];\n    int n, waited = 0;\n")
		fmt.Fprintf(&b, "    if (timeout_ms <= 0) timeout_ms = 100;\n")
		fmt.Fprintf(&b, "    while (waited < timeout_ms) {\n        n = tile_uart_recv(\"USART2\", buf, (int)sizeof(buf));\n")
		fmt.Fprintf(&b, "        if (n > 18) {\n            %s_zigbee_zcl_t zcl;\n", prefix)
		fmt.Fprintf(&b, "            if (%s_zigbee_api_parse_rx(buf, n, &zcl) && %s_g_zb_zcl_handler) %s_g_zb_zcl_handler(&zcl);\n", prefix, prefix, prefix)
		fmt.Fprintf(&b, "        }\n        tile_delay_ms(1);\n        waited++;\n    }\n    return 0;\n}\n\n")
		fmt.Fprintf(&b, "static void %s_ZigbeeUartBridge(const uint8_t *data, int len)\n{\n    (void)data; (void)len;\n    if (%s_g_on_receive) %s_g_on_receive();\n    if (%s_g_on_event) %s_g_on_event();\n}\n\n", prefix, prefix, prefix, prefix, prefix)
		fmt.Fprintf(&b, "static void %s_OnReceive(%s_Callback handler)\n{\n    %s_g_on_receive = handler;\n    tile_uart_set_rx_callback(\"USART2\", %s_ZigbeeUartBridge);\n}\n\n", prefix, prefix, prefix, prefix)
		fmt.Fprintf(&b, "static void %s_OnEvent(int event, %s_Callback handler)\n{\n    %s_g_on_event = handler;\n    %s_g_event = event;\n    tile_uart_set_rx_callback(\"USART2\", %s_ZigbeeUartBridge);\n    (void)%s_g_event;\n}\n\n", prefix, prefix, prefix, prefix, prefix, prefix)

	case strings.Contains(upper, "E18-2G4U04S") || strings.Contains(upper, "E180-DTU") || strings.Contains(upper, "SZ05-DTU"):
		fmt.Fprintf(&b, "/* %s: 内置 Zigbee 串口协议栈模组（真实厂商 AT 帧，不伪装裸 MAC） */\n", m.Name)
		fmt.Fprintf(&b, "static int %s_zigbee_at(const char *cmd)\n{\n    return %s_zigbee_at_send(\"USART2\", cmd);\n}\n\n", prefix, prefix)
		fmt.Fprintf(&b, "static int %s_zigbee_at_join(int timeout_ms)\n{\n", prefix)
		fmt.Fprintf(&b, "    char cmd[32];\n    snprintf(cmd, sizeof(cmd), \"AT+JOIN=%%d\", timeout_ms > 0 ? timeout_ms : 10000);\n")
		fmt.Fprintf(&b, "    return %s_zigbee_at(cmd);\n}\n\n", prefix)
		fmt.Fprintf(&b, "static void %s_ZigbeeUartBridge(const uint8_t *data, int len)\n{\n    (void)data; (void)len;\n    if (%s_g_on_receive) %s_g_on_receive();\n    if (%s_g_on_event) %s_g_on_event();\n}\n\n", prefix, prefix, prefix, prefix, prefix)
		fmt.Fprintf(&b, "static void %s_OnReceive(%s_Callback handler)\n{\n    %s_g_on_receive = handler;\n    tile_uart_set_rx_callback(\"USART2\", %s_ZigbeeUartBridge);\n}\n\n", prefix, prefix, prefix, prefix)
		fmt.Fprintf(&b, "static void %s_OnEvent(int event, %s_Callback handler)\n{\n    %s_g_on_event = handler;\n    %s_g_event = event;\n    tile_uart_set_rx_callback(\"USART2\", %s_ZigbeeUartBridge);\n    (void)%s_g_event;\n}\n\n", prefix, prefix, prefix, prefix, prefix, prefix)

	default:
		fmt.Fprintf(&b, "/* %s (%s): 裸 802.15.4 MAC 帧驱动；实际射频需绑定芯片厂商 MAC/RAIL/RADIO 驱动%s */\n",
			m.Name, m.Chip, zigbeeVendorNote(chip))
		fmt.Fprintf(&b, "static void %s_OnReceive(%s_Callback handler)\n{\n    %s_g_on_receive = handler;\n    tile_exti_attach(%s_g_irq, TILE_EDGE_FALLING, %s_IrqHandler);\n}\n\n", prefix, prefix, prefix, prefix, prefix)
		fmt.Fprintf(&b, "static void %s_OnEvent(int event, %s_Callback handler)\n{\n    %s_g_on_event = handler;\n    %s_g_event = event;\n    tile_exti_attach(%s_g_irq, TILE_EDGE_FALLING, %s_IrqHandler);\n    (void)%s_g_event;\n}\n\n", prefix, prefix, prefix, prefix, prefix, prefix, prefix)
	}
	return b.String()
}

func zigbeeVendorNote(chip string) string {
	switch {
	case strings.Contains(chip, "CC2652") || strings.Contains(chip, "CC2530") || strings.Contains(chip, "CC2538") || strings.Contains(chip, "CC2674"):
		return "（TI Z-Stack MAC / CM3 CMSIS）"
	case strings.Contains(chip, "EFR32"):
		return "（Silicon Labs EmberZNet / RAIL）"
	case strings.Contains(chip, "NRF52840") || strings.Contains(chip, "NRF52833") || strings.Contains(chip, "NRF5340") || strings.Contains(chip, "NRF54L15"):
		return "（nRF IEEE 802.15.4 RADIO + SoftDevice/Thread）"
	case strings.Contains(chip, "ESP32-H2"):
		return "（esp-zigbee-sdk / esp-ieee802154）"
	case strings.Contains(chip, "TLSR8258") || strings.Contains(chip, "TLSR8278") || strings.Contains(chip, "TLSR9218") || strings.Contains(chip, "TLSR9518"):
		return "（Telink TLSR 2.4G MAC）"
	case strings.Contains(chip, "BL70") || strings.Contains(chip, "BL61"):
		return "（Bouffalo BL 2.4G MAC）"
	case strings.Contains(chip, "CC2530") || strings.Contains(chip, "JN5169") || strings.Contains(chip, "JN5189"):
		return "（厂商 Zigbee 协议栈）"
	}
	return ""
}

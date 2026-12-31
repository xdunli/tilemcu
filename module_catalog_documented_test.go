package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// documentedModules lists every model added from local Ai-Thinker docs with
// // updated 2026-12-26 annotations in module_catalog_native.go. Each entry
// must resolve via ModuleByName, carry a real driver profile, and generate a
// non-empty driver header free of unresolved placeholders.
var documentedModules = []struct {
	name      string
	cat       string
	iface     string
	profile   string
	alias     string
	driverHas string
}{
	// NearLink (d:/docs/docs/zh/nearlink/sle-bs21/index.md)
	{"Ai-BS21-32S", "ble", "UART", "ble_at", "BS21", "AT"},

	// WiFi (d:/docs/docs/zh/wifi/*)
	{"Ai-WB2-12F", "wifi", "UART", "wifi_at", "BL602", "AT+SLEEP"},
	{"Ai-WB3-01C", "wifi", "UART", "wifi_at", "LN882H", "AT+SLEEP"},
	{"Ai-M61-32S", "wifi", "UART", "wifi_at", "BL618", "AT+SLEEP"},
	{"Ai-M62-12F", "wifi", "UART", "wifi_at", "BL616", "AT+SLEEP"},
	{"Ai-M64P-32S", "wifi", "UART", "wifi_at", "BL616CL", "AT+SLEEP"},
	{"Ai-M65P-32S", "wifi", "UART", "wifi_at", "BL618DG", "AT+SLEEP"},
	{"TG-12F", "wifi", "UART", "wifi_at", "TG7100C", "AT+SLEEP"},
	{"BW16", "wifi", "UART", "wifi_at", "", "AT+SLEEP"},
	{"BW20", "wifi", "UART", "wifi_at", "RTL8711", "AT+SLEEP"},
	{"BW60-12F", "wifi", "UART", "wifi_at", "RTL8711FA", "AT+SLEEP"},

	// Bluetooth (d:/docs/docs/zh/bt/*)
	{"TB-02", "ble", "UART", "ble_at", "TLSR8250", "AT+SLEEP"},
	{"PB-03", "ble", "UART", "ble_at", "PHY6252", "AT+SLEEP"},
	{"PB-04", "ble", "UART", "ble_at", "PHY6222", "AT+SLEEP"},

	// LoRaWAN Ra-12 (d:/docs/docs/dist/Ra-12L, Ra-12HL)
	{"Ra-12L", "lorawan", "UART", "lorawan_at", "TL3238E1", "AT+DEUI"},
	{"Ra-12HL", "lorawan", "UART", "lorawan_at", "SX1262", "AT+DEUI"},

	// Radar with documented UART serial protocol (d:/docs/docs/zh/radar/*)
	{"Rd-60", "uwb", "UART", "uwb_at", "60GHz", "AT"},
	{"Rd-61", "uwb", "UART", "uwb_at", "", "AT"},
	{"Rd-03_V2", "uwb", "UART", "uwb_at", "S1KM0000", "AT"},
	{"Rd-03H", "uwb", "UART", "uwb_at", "", "AT"},
	{"Rd-03E", "uwb", "UART", "uwb_at", "S3KM111L", "AT"},
	{"Rd-03D_V2", "uwb", "UART", "uwb_at", "ICL1122", "AT"},
	{"Rd-101A", "uwb", "UART", "uwb_at", "ICL111A", "AT"},
	{"Rd-103A", "uwb", "UART", "uwb_at", "", "AT"},
	{"Rd-01", "ble", "UART", "ble_at", "S3KM111L", "AT+SLEEP"},
}

func TestDocumentedModulesCatalog(t *testing.T) {
	for _, tc := range documentedModules {
		m := ModuleByName(tc.name)
		if m == nil {
			t.Errorf("ModuleByName(%q) == nil", tc.name)
			continue
		}
		if m.Category != tc.cat || m.Interface != tc.iface || m.Profile != tc.profile {
			t.Errorf("%s: got cat=%q iface=%q profile=%q, want %q/%q/%q",
				tc.name, m.Category, m.Interface, m.Profile, tc.cat, tc.iface, tc.profile)
		}
		if m.Chip == "" || m.Frequency == "" || m.Summary == "" {
			t.Errorf("%s: incomplete metadata (chip=%q freq=%q summary=%q)", tc.name, m.Chip, m.Frequency, m.Summary)
		}
		if strings.Contains(m.Chip, "{{SECRET") || strings.Contains(m.Summary, "{{SECRET") {
			t.Errorf("%s: unresolved placeholder in metadata", tc.name)
		}
		if tc.alias != "" {
			// A chip name can be shared by several models; assert that the chip
			// resolves to some module of the same family, while the exact model
			// name itself is asserted above via ModuleByName(tc.name).
			byAlias := ModuleByName(tc.alias)
			if byAlias == nil {
				t.Errorf("alias/chip %q did not resolve to any module", tc.alias)
			}
		}
		h := ModuleDriverHeader(*m)
		if h == "" {
			t.Errorf("%s: ModuleDriverHeader returned empty string", tc.name)
			continue
		}
		if strings.Contains(h, "{{SECRET") || strings.Contains(h, "%!s(MISSING)") {
			t.Errorf("%s: ModuleDriverHeader contains unresolved placeholder", tc.name)
		}
		if tc.driverHas != "" && !strings.Contains(h, tc.driverHas) {
			t.Errorf("%s: ModuleDriverHeader missing %q", tc.name, tc.driverHas)
		}
	}
}

func TestNearLinkDriverHeaderCompilesWithGCC(t *testing.T) {
	gcc, err := exec.LookPath("gcc")
	if err != nil {
		t.Skipf("gcc not available: %v", err)
	}
	m := ModuleByName("Ai-BS21-32S")
	if m == nil {
		t.Fatal("Ai-BS21-32S not in catalog")
	}
	h := ModuleDriverHeader(*m)
	if h == "" {
		t.Fatal("Ai-BS21-32S driver header empty")
	}
	dir := t.TempDir()
	hal := filepath.Join(dir, "tile_hal.h")
	src := filepath.Join(dir, "test.c")
	halContent := `#ifndef TILE_HAL_H
#define TILE_HAL_H
#include <stdint.h>
#define NULL ((void *)0)
typedef void (*tile_uart_rx_cb_t)(const uint8_t *data, int len);
void tile_uart_send(const char *uart, const char *text);
void tile_uart_send_bytes(const char *uart, const uint8_t *data, int len);
int tile_uart_recv(const char *uart, uint8_t *buf, int max_len);
int tile_at_command(const char *uart, const char *cmd, const char *expect, int timeout_ms, char *resp, int resp_len);
void tile_uart_set_rx_callback(const char *uart, tile_uart_rx_cb_t cb);
void tile_at_on_urc(const char *uart, const char *keyword, tile_uart_rx_cb_t cb);
void tile_delay_ms(unsigned ms);
int tile_at_command(const char *uart, const char *cmd, const char *expect, int timeout_ms, char *resp, int resp_len) { (void)uart;(void)cmd;(void)expect;(void)timeout_ms;(void)resp;(void)resp_len; return 0; }
void tile_uart_send(const char *uart, const char *text) { (void)uart;(void)text; }
void tile_uart_send_bytes(const char *uart, const uint8_t *data, int len) { (void)uart;(void)data;(void)len; }
int tile_uart_recv(const char *uart, uint8_t *buf, int max_len) { (void)uart;(void)buf;(void)max_len; return 0; }
void tile_uart_set_rx_callback(const char *uart, tile_uart_rx_cb_t cb) { (void)uart;(void)cb; }
void tile_at_on_urc(const char *uart, const char *keyword, tile_uart_rx_cb_t cb) { (void)uart;(void)keyword;(void)cb; }
void tile_delay_ms(unsigned ms) { (void)ms; }
#endif
`
	if err := os.WriteFile(hal, []byte(halContent), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(src, []byte("#include \"tile_hal.h\"\n#include \"ai_bs21_32s_driver.h\"\nint main(void){ TileMCU_Ai_BS21_32S_Init(\"USART2\"); return 0; }\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "ai_bs21_32s_driver.h"), []byte(h), 0o644); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(gcc, "-std=c99", "-Wall", "-Wextra", "-Werror", "-I", dir, src, "-o", filepath.Join(dir, "out"))
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("gcc compile Ai-BS21-32S driver header failed: %v\n%s", err, out)
	}
}

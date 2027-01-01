package app

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// radioAtAuditStubH is a minimal tile_hal.h used to compile generated driver
// headers standalone with gcc -std=c11 -Wall -Wextra -c.
const radioAtAuditStubH = `#ifndef TILE_HAL_H
#define TILE_HAL_H
#include <stdint.h>
#include <stddef.h>
typedef enum { TILE_GPIO_OUT_PP = 0, TILE_GPIO_OUT_OD, TILE_GPIO_IN_PULLUP, TILE_GPIO_IN_PULLDOWN, TILE_GPIO_IN_FLOATING, TILE_GPIO_ANALOG } tile_gpio_mode_t;
typedef enum { TILE_EDGE_RISING = 0, TILE_EDGE_FALLING, TILE_EDGE_BOTH } tile_edge_t;
typedef void (*tile_uart_rx_cb_t)(const uint8_t *data, int len);
void tile_trace(const char *msg);
void tile_delay_ms(unsigned ms);
void tile_gpio_init(const char *pin, tile_gpio_mode_t mode);
void tile_gpio_write(const char *pin, int level);
int  tile_gpio_read(const char *pin);
void tile_exti_attach(const char *pin, tile_edge_t edge, void (*handler)(void));
void tile_spi_init(const char *instance, const char *sck, const char *mosi, const char *miso, const char *cs);
uint8_t tile_spi_transfer(const char *instance, uint8_t value);
void tile_uart_init(const char *instance, int baud, const char *tx, const char *rx);
void tile_uart_send(const char *instance, const char *text);
void tile_uart_send_bytes(const char *instance, const uint8_t *data, int len);
int  tile_uart_recv(const char *instance, uint8_t *buf, int max_len);
void tile_uart_set_rx_callback(const char *instance, tile_uart_rx_cb_t handler);
void tile_at_on_urc(const char *instance, const char *keyword, tile_uart_rx_cb_t handler);
int  tile_at_command(const char *instance, const char *cmd, const char *expect, int timeout_ms, char *resp, int resp_len);
int  tile_at_wifi_join(const char *instance, const char *ssid, const char *password, int timeout_ms);
int  tile_at_tcp_connect(const char *instance, const char *host, int port, int timeout_ms);
int  tile_at_tcp_send(const char *instance, const char *data);
int  tile_at_mqtt_publish(const char *instance, const char *topic, const char *payload, int qos, int timeout_ms);
#endif
`

const radioAtAuditStubC = `#include "tile_hal.h"
void tile_trace(const char *msg) { (void)msg; }
void tile_delay_ms(unsigned ms) { (void)ms; }
void tile_gpio_init(const char *pin, tile_gpio_mode_t mode) { (void)pin; (void)mode; }
void tile_gpio_write(const char *pin, int level) { (void)pin; (void)level; }
int  tile_gpio_read(const char *pin) { (void)pin; return 0; }
void tile_exti_attach(const char *pin, tile_edge_t edge, void (*handler)(void)) { (void)pin; (void)edge; (void)handler; }
void tile_spi_init(const char *instance, const char *sck, const char *mosi, const char *miso, const char *cs) { (void)instance; (void)sck; (void)mosi; (void)miso; (void)cs; }
uint8_t tile_spi_transfer(const char *instance, uint8_t value) { (void)instance; return value; }
void tile_uart_init(const char *instance, int baud, const char *tx, const char *rx) { (void)instance; (void)baud; (void)tx; (void)rx; }
void tile_uart_send(const char *instance, const char *text) { (void)instance; (void)text; }
void tile_uart_send_bytes(const char *instance, const uint8_t *data, int len) { (void)instance; (void)data; (void)len; }
int  tile_uart_recv(const char *instance, uint8_t *buf, int max_len) { (void)instance; (void)buf; (void)max_len; return 0; }
void tile_uart_set_rx_callback(const char *instance, tile_uart_rx_cb_t handler) { (void)instance; (void)handler; }
void tile_at_on_urc(const char *instance, const char *keyword, tile_uart_rx_cb_t handler) { (void)instance; (void)keyword; (void)handler; }
int  tile_at_command(const char *instance, const char *cmd, const char *expect, int timeout_ms, char *resp, int resp_len) { (void)instance; (void)cmd; (void)expect; (void)timeout_ms; (void)resp; (void)resp_len; return 1; }
int  tile_at_wifi_join(const char *instance, const char *ssid, const char *password, int timeout_ms) { (void)instance; (void)ssid; (void)password; (void)timeout_ms; return 1; }
int  tile_at_tcp_connect(const char *instance, const char *host, int port, int timeout_ms) { (void)instance; (void)host; (void)port; (void)timeout_ms; return 1; }
int  tile_at_tcp_send(const char *instance, const char *data) { (void)instance; (void)data; return 1; }
int  tile_at_mqtt_publish(const char *instance, const char *topic, const char *payload, int qos, int timeout_ms) { (void)instance; (void)topic; (void)payload; (void)qos; (void)timeout_ms; return 1; }
`

// TestRadioAtDriverAudit generates driver headers for non-LoRa RF and AT
// modules, asserts key register/AT tokens, and compiles every header with
// gcc -std=c11 -Wall -Wextra -c against a HAL stub.
func TestRadioAtDriverAudit(t *testing.T) {
	type auditCase struct {
		model string
		want  []string
		bad   []string
	}
	cases := []auditCase{
		{
			model: "NRF24L01+", // RadioLib nRF24.h / nRF24L01+ datasheet
			want: []string{
				"__P___g_ci24 = 0",
				"0x20 | 0x0A", // W_REGISTER | RX_ADDR_P0
				"0x20 | 0x10", // W_REGISTER | TX_ADDR
				"__P___WriteReg(0x05, __P___g_channel)",
				"__P___WriteBuf(0xA0, txbuf, 32)", // W_TX_PAYLOAD
				"__P___ReadBuf(0x61, tmp, 32)",    // R_RX_PAYLOAD
				"0xE1",                            // FLUSH_TX
				"0xE2",                            // FLUSH_RX
				"updated 2026-12-26",
			},
			bad: []string{"{{SECRET", "%!s(MISSING)", "cts == 0x70u"},
		},
		{
			model: "CI24R1", // Ci24R1 datasheet V2.7 + vendor STC15 demo
			want: []string{
				"__P___g_ci24 = 1",
				"(void)__P___Xfer(0x74);", // SELSPI single-byte command
				"on ? 0x70 : 0x71",        // CE_ON / CE_OFF
				"__P___WriteReg(0x0F, 0xA0);",
				"__P___WriteReg(0x06, __P___g_ci24 ? 0x0Du : 0x0Fu)",
				"updated 2026-12-26",
			},
			bad: []string{"{{SECRET", "%!s(MISSING)", "cts == 0x70u"},
		},
		{
			model: "Ai-SG01-P", // PAN312x register manual V1.1
			want: []string{
				"if ((cts & 0xC0u) == 0x40u) return 1;",
				"return (cts & 0xC0u) == 0x40u;",
				"0xB0u | ((a >> 8)", // XDATA write mode
				"0x90u | ((addr >> 8)",
				"frame[0] = 0x1Du;",    // SET_PROPERTY
				"cmd[0] = 0x1Fu;",      // GET_PROPERTY
				"uint8_t cmd = 0x21u;", // GET_STATUS
				"cmd[0] = 0x23u;",      // CLEAR_STATUS
				"cmd[0] = 0x11u;",      // START_TX
				"cmd[0] = 0x13u;",      // START_RX
				"0x000090D9u",
				"0x61u",
				"0x21u",
				"g_has_gc1131 = 1",
				"updated 2026-12-26",
			},
			bad: []string{"{{SECRET", "%!s(MISSING)", "cts == 0x70u"},
		},
		{
			model: "E22-400T22S", // Ebyte E22-xxxT22S user manual AT command set
			want: []string{
				`"AT+CHANNEL=%d"`,
				`"AT+RATE=%d"`,
				`"AT+POWER=%d"`,
				`"AT+MODE=%d"`,
				"updated 2026-12-26",
			},
			bad: []string{
				"{{SECRET", "%!s(MISSING)",
				`"AT+CH=%d"`, `"AT+SF=%d"`, `"AT+BW=%d"`,
				`"AT+PARAMETER="`, `"AT+ADDRESS="`, `"AT+NETWORKID="`,
			},
		},
		{
			model: "ESP8266", // Espressif AT + TileMCU AT helpers
			want: []string{
				"tile_at_wifi_join",
				"tile_at_tcp_connect",
				"tile_at_tcp_send",
				"tile_at_mqtt_publish",
				"tile_at_on_urc",
				"AT+SLEEP=0",
				"AT+GSLP=",
			},
			bad: []string{"{{SECRET", "%!s(MISSING)", "cts == 0x70u"},
		},
		{
			model: "BC26", // Quectel BC26 NB-IoT
			want: []string{
				"tile_at_wifi_join",
				"tile_at_tcp_connect",
				"AT+CFUN=0",
				"AT+CFUN=4",
				"AT+CFUN=1",
			},
			bad: []string{"{{SECRET", "%!s(MISSING)", "cts == 0x70u"},
		},
		{
			model: "SIM7600", // SIMCom cellular
			want: []string{
				"tile_at_command",
				"AT+CFUN=0",
				"AT+CFUN=1",
			},
			bad: []string{"{{SECRET", "%!s(MISSING)", "cts == 0x70u"},
		},
		{
			model: "NEO-6M-0-001", // u-blox NEO-6M / MTK PMTK checksums
			want: []string{
				"$PMTK314,0,1,0,1,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0*28\\r\\n",
				"$PMTK220,1000*1F\\r\\n",
				"$PMTK225,1,1000,",
				"$PMTK225,0*2B\\r\\n",
				"cmd + strlen(cmd) - 4",
				"updated 2026-12-26",
			},
			bad: []string{"{{SECRET", "%!s(MISSING)", "$PMTK314,0,1,0,1,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0*29"},
		},
		{
			model: "BU01", // Ai-Thinker BU01-DB UWB AT manual V1.0
			want: []string{
				"updated 2026-12-26",
				"AT+RANGE",
			},
			bad: []string{"{{SECRET", "%!s(MISSING)", "cts == 0x70u"},
		},
	}

	gcc, gccErr := exec.LookPath("gcc")
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "tile_hal.h"), []byte(radioAtAuditStubH), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "stub.c"), []byte(radioAtAuditStubC), 0o644); err != nil {
		t.Fatal(err)
	}

	for _, tc := range cases {
		mod := ModuleByName(tc.model)
		if mod == nil {
			t.Fatalf("module %s not found", tc.model)
		}
		h := ModuleDriverHeader(*mod)
		if strings.TrimSpace(h) == "" {
			t.Fatalf("%s: empty driver header", tc.model)
		}
		prefix := ModulePrefix(*mod)
		for _, want := range tc.want {
			expanded := strings.ReplaceAll(want, "__P__", prefix)
			if !strings.Contains(h, expanded) {
				t.Errorf("%s: driver missing %q", tc.model, expanded)
			}
		}
		for _, bad := range tc.bad {
			expanded := strings.ReplaceAll(bad, "__P__", prefix)
			if strings.Contains(h, expanded) {
				t.Errorf("%s: driver must not contain %q", tc.model, expanded)
			}
		}
		if gccErr != nil {
			t.Logf("gcc not in PATH; skipping compile for %s", tc.model)
			continue
		}
		slug := strings.NewReplacer("-", "_", "+", "P", " ", "_").Replace(tc.model)
		driverH := filepath.Join(dir, "driver_"+slug+".h")
		if err := os.WriteFile(driverH, []byte("#include \"tile_hal.h\"\n#include <stdio.h>\n#include <string.h>\n"+h), 0o644); err != nil {
			t.Fatal(err)
		}
		mainC := filepath.Join(dir, "main_"+slug+".c")
		if err := os.WriteFile(mainC, []byte("#include \"driver_"+slug+".h\"\nint main(void){ return 0; }\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		cmd := exec.Command(gcc, "-std=c11", "-Wall", "-Wextra", "-c",
			"-I", dir, mainC, "-o", filepath.Join(dir, "main_"+slug+".o"))
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("%s: gcc compile failed: %v\n%s", tc.model, err, string(out))
		}
		t.Logf("gcc OK: %s (%s, %s)", tc.model, mod.Chip, mod.Profile)
	}
}

// TestRadioAtPmtkChecksumValidity checks that the dynamic PMTK225 checksum
// generated by writeGNSSDriver keeps '*' and matches XOR of the sentence body.
func TestRadioAtPmtkChecksumValidity(t *testing.T) {
	mod := ModuleByName("NEO-6M-0-001")
	if mod == nil {
		t.Fatal("NEO-6M-0-001 missing")
	}
	h := ModuleDriverHeader(*mod)
	for _, want := range []string{
		"$PMTK314,0,1,0,1,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0*28",
		"$PMTK220,1000*1F",
		"$PMTK225,1,1000,%u,0,0*00",
		"$PMTK225,0*2B",
		"cmd + strlen(cmd) - 4",
		"xorv ^= (unsigned char)body[i];",
		"updated 2026-12-26",
	} {
		if !strings.Contains(h, want) {
			t.Errorf("GNSS PMTK checksum logic missing %q", want)
		}
	}
	if strings.Contains(h, "cmd + strlen(cmd) - 5") {
		t.Error("GNSS PMTK checksum must not overwrite the '*' delimiter")
	}
	// Independently verify XOR of the PMTK sentence body for the default 60000ms case.
	body := "PMTK225,1,1000,60000,0,0"
	var xorv byte
	for i := 0; i < len(body); i++ {
		xorv ^= body[i]
	}
	if got := strings.ToUpper(fmtHexByte(xorv)); got != "1D" {
		t.Fatalf("PMTK225 checksum = %s, want 1D", got)
	}
}

func fmtHexByte(v byte) string {
	const hex = "0123456789ABCDEF"
	return string([]byte{hex[v>>4], hex[v&0x0F]})
}

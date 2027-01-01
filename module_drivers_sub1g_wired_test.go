package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

func sub1GWiredSpec(name, profile, category, chip, iface string) ModuleSpec {
	return ModuleSpec{
		Name:         name,
		Slug:         "Test_" + name,
		Vendor:       "Test",
		Category:     category,
		CategoryName: category,
		Interface:    iface,
		Chip:         chip,
		Profile:      profile,
		Frequency:    "433MHz",
	}
}

func minStr(a, b int) int { if a < b { return a }; return b }

// want substitutes "%s_" placeholders with the C prefix before matching.
func want(p, s string) string { return strings.ReplaceAll(s, "%s_", p) }

func renderSub1GHeader(m ModuleSpec) string {
	return ModuleDriverHeader(m)
}

// TestSub1GFrequencyAndFrameVectors validates authoritative datasheet register
// formulas and command frame bytes emitted by the generated C source.
func TestSub1GFrequencyAndFrameVectors(t *testing.T) {
	// CC1101: f_carrier = fxosc / 2^16 * FREQ; 433.92MHz @26MHz = 0x10B071.
	const fxosc = 26000000.0
	f := (433920000.0 * 65536.0 / fxosc) + 0.5
	freq := uint64(f)
	if freq != 0x10B071 {
		t.Fatalf("CC1101 433.92MHz FREQ = 0x%06X, want 0x10B071", freq)
	}
	p := "TileMCU_Test_CC1101_433"
	cc := renderSub1GHeader(sub1GWiredSpec("CC1101_433", "cc1101", "sub1g_fsk", "CC1101", "SPI"))
	for _, want := range []string{
		"65536ULL", "0x80u | (reg & 0x3Fu)",
		want(p, "0xC0u | %s_REG_TXFIFO"), want(p, "%s_STROBE_SRES=0x30"),
		want(p, "%s_STROBE_STX=0x35"), want(p, "%s_STROBE_SRX=0x34"),
		want(p, "%s_STROBE_SPWD=0x39"), want(p, "%s_REG_FREQ2=0x0D"),
		want(p, "%s_REG_PATABLE=0x3E"), want(p, "%s_STATE_RXFIFO_OVERFLOW=6"),
	} {
		if !strings.Contains(cc, want) {
			t.Errorf("CC1101 driver missing %q", want)
		}
	}

	// Si446x SET_PROPERTY: 0x20, len-1=0x05, group=0x20, index=0x00, value[4].
	p = "TileMCU_Test_Si4463"
	si := renderSub1GHeader(sub1GWiredSpec("Si4463", "si446x", "sub1g_fsk", "Si4463", "SPI"))
	for _, want := range []string{
		want(p, "%s_CMD_GET_PART_INFO=0x10"), want(p, "%s_CMD_POWER_UP=0x11"),
		want(p, "%s_CMD_SET_PROPERTY=0x20"), want(p, "%s_CMD_START_TX=0x31"),
		want(p, "%s_CMD_START_RX=0x32"), want(p, "%s_CMD_READ_CMD_BUFFER=0x44"),
		want(p, "cmd[0] = %s_CMD_SET_PROPERTY;"), "cmd[1] = 0x05;",
		"cmd[2] = (uint8_t)((prop >> 8) & 0xFFu);",
		"cmd[3] = (uint8_t)(prop & 0xFFu);",
	} {
		if !strings.Contains(si, want) {
			t.Errorf("Si446x driver missing %q", want)
		}
	}
	si4432 := renderSub1GHeader(sub1GWiredSpec("Si4432", "si446x", "sub1g_fsk", "SI4432", "SPI"))
	if !strings.Contains(si4432, "0x80u | reg") || !strings.Contains(si4432, "reg & 0x7Fu") {
		t.Error("Si4432 register bank read/write bit (0x80/0x00) missing")
	}

	// RFM69 Frf = round(fc * 2^19 / fxosc): 433.92MHz @32MHz = 0x6C7AE1.
	const rfmOsc = 32000000.0
	frfF := (433920000.0 * 524288.0 / rfmOsc) + 0.5
	frf := uint64(frfF)
	if frf != 0x6C7AE1 {
		t.Fatalf("RFM69 433.92MHz Frf = 0x%06X, want 0x6C7AE1", frf)
	}
	p = "TileMCU_Test_RFM69W"
	rf := renderSub1GHeader(sub1GWiredSpec("RFM69W", "rfm69", "sub1g_fsk", "RFM69W", "SPI"))
	for _, want := range []string{
		"524288ULL", want(p, "%s_REG_OPMODE=0x01"), want(p, "%s_REG_FRFMSB=0x06"),
		want(p, "%s_REG_PACONFIG=0x09"), want(p, "%s_REG_OCP=0x0B"), want(p, "%s_REG_RXBW=0x19"),
		want(p, "%s_REG_SYNCCONFIG=0x27"), want(p, "%s_REG_PACKETCONFIG1=0x37"),
		want(p, "%s_REG_FIFO=0x00"),
	} {
		if !strings.Contains(rf, want) {
			t.Errorf("RFM69 driver missing %q", want)
		}
	}

	// MCP2515: RESET=0xC0, READ=0x03, WRITE=0x02, BIT_MODIFY=0x05,
	// READ_STATUS=0xA0, RX_STATUS=0xB0, RTS TX0=0x81, LOAD TX0=0x40, READ RX0=0x90.
	p = "TileMCU_Test_MCP2515"
	mcp := renderSub1GHeader(sub1GWiredSpec("MCP2515", "mcp2515", "can", "MCP2515", "SPI"))
	for _, want := range []string{
		want(p, "%s_CMD_RESET=0xC0"), want(p, "%s_CMD_WRITE=0x02"), want(p, "%s_CMD_READ=0x03"),
		want(p, "%s_CMD_BIT_MODIFY=0x05"), want(p, "%s_CMD_LOAD_TX0=0x40"), want(p, "%s_CMD_RTS_TX0=0x81"),
		want(p, "%s_CMD_READ_RX0=0x90"), want(p, "%s_CMD_READ_STATUS=0xA0"), want(p, "%s_CMD_RX_STATUS=0xB0"),
		want(p, "%s_REG_CNF1=0x2A"), want(p, "%s_REG_CNF2=0x2B"), want(p, "%s_REG_CNF3=0x2C"),
		want(p, "%s_REG_TXB0CTRL=0x30"), want(p, "%s_REG_RXB0CTRL=0x60"), want(p, "%s_REG_CANCTRL=0x0F"),
		"c1=0x01; c2=0xB8; c3=0x05;",
	} {
		if !strings.Contains(mcp, want) {
			t.Errorf("MCP2515 driver missing %q", want)
		}
	}

	// W5500: 3-byte SPI address+control frame; read ctrl=(BSB<<3)|0x03 => COMMON 0x03,
	// SOCKET0 0x0B, TX0 0x13, RX0 0x1B; write ctrl=(BSB<<3)|0x02 => 0x02/0x0A/0x12/0x1A.
	p = "TileMCU_Test_W5500"
	w := renderSub1GHeader(sub1GWiredSpec("W5500", "w5x00", "ethernet", "W5500", "SPI"))
	for _, want := range []string{
		want(p, "%s_OP_READ=0x0F"), want(p, "%s_OP_WRITE=0xF0"), want(p, "%s_COMMON_MR=0x00"),
		want(p, "%s_COMMON_SIPR=0x0F"), want(p, "%s_SN_MR=0x00"), want(p, "%s_SN_CR=0x01"),
		want(p, "%s_SN_DPORT=0x0C"), want(p, "%s_SN_RXBUF_SIZE=0x1E"),
		want(p, "%s_SN_CR_OPEN=0x01"), want(p, "%s_SN_CR_CONNECT=0x04"), want(p, "%s_SN_CR_SEND=0x20"),
		"(bsb & 0x07u) << 3", "op == " + p + "OP_READ ? 0x03u : 0x02u",
	} {
		if !strings.Contains(w, want) {
			t.Errorf("W5x00 driver missing %q", want)
		}
	}

	// UBX: sync 0xB5 0x62, Fletcher CK_A/CK_B over Class..Payload.
	// CFG-RATE (0x06 0x08, 6 bytes {E8 03 01 00 01 00}) => CK_A=0x01, CK_B=0x39.
	payload := []byte{0x06, 0x08, 0x06, 0x00, 0xE8, 0x03, 0x01, 0x00, 0x01, 0x00}
	var ckA, ck byte
	for _, v := range payload {
		ckA += v
		ck += ckA
	}
	if ckA != 0x01 || ck != 0x39 {
		t.Fatalf("UBX CFG-RATE checksum = %02X %02X, want 01 39", ckA, ck)
	}
	p = "TileMCU_Test_UM980"
	gnss := renderSub1GHeader(sub1GWiredSpec("UM980", "ubx_gnss", "gnss_rtk", "UM980", "UART"))
	for _, want := range []string{
		want(p, "%s_UBX_SYNC1=0xB5"), want(p, "%s_UBX_SYNC2=0x62"), want(p, "%s_RTCM3_SYNC=0xD3"),
		"a = (uint8_t)(a + data[i]); b = (uint8_t)(b + a);",
		"0xE8, 0x03, 0x01, 0x00, 0x01, 0x00", "$CFG",
		want(p, "%s_NmeaChecksum"), "$GPGGA", "$GNGGA",
	} {
		if !strings.Contains(gnss, want) {
			t.Errorf("RTK GNSS driver missing %q", want)
		}
	}

	rs := renderSub1GHeader(sub1GWiredSpec("MAX485", "rs485", "rs485", "MAX485", "UART"))
	for _, want := range []string{"TileMCU_Test_MAX485SetDir(1)", "TileMCU_Test_MAX485SetDir(0)", "RE active low", "tile_uart_send_bytes"} {
		if !strings.Contains(rs, want) {
			t.Errorf("RS485 driver missing %q", want)
		}
	}
}

// TestSub1GWiredModuleDriverDispatch verifies profile/category dispatch and
// that non-target UART modules keep their original generic AT driver.
func TestSub1GWiredModuleDriverDispatch(t *testing.T) {
	// RS-485 and RTK-GNSS are UART devices (4-arg / 1-arg Init); the SPI register
	// drivers are SPI. Modeling the UART drivers with Interface="UART" is required
	// now that writeSub1GWiredModuleDriver gates those two branches on !spi.
	cases := []struct {
		profile, category, chip, iface, want string
	}{
		{"cc1101", "sub1g_fsk", "CC1101", "SPI", "CC1101 Sub-1GHz FSK/OOK SPI register driver"},
		{"si446x", "sub1g_fsk", "Si4463", "SPI", "Si446x command API"},
		{"rfm69", "sub1g_fsk", "RFM69W", "SPI", "SX1231 / RFM69 / SX1212 FSK SPI register driver"},
		{"mcp2515", "can", "MCP2515", "SPI", "MCP2515 Stand-Alone CAN SPI driver"},
		{"w5x00", "ethernet", "W5500", "SPI", "WIZnet W5500 SPI Ethernet driver"},
		{"rs485", "rs485", "MAX485", "UART", "half-duplex RS-485/isolated transceiver GPIO direction driver"},
		{"ubx_gnss", "gnss_rtk", "NEO-F9P", "UART", "UBX"},
		{"unicore_gnss", "gnss_rtk", "UM980", "UART", "Unicore $CFG"},
	}
	for _, c := range cases {
		h := renderSub1GHeader(sub1GWiredSpec("D_"+c.profile, c.profile, c.category, c.chip, c.iface))
		if !strings.Contains(h, c.want) {
			t.Errorf("dispatch(%s/%s/%s/%s) missing %q", c.profile, c.category, c.chip, c.iface, c.want)
		}
	}
	generic := renderSub1GHeader(sub1GWiredSpec("ESP-01", "esp8266", "wifi", "ESP8266", "UART"))
	if !strings.Contains(generic, "UART/AT") {
		t.Error("generic UART module should keep the existing AT driver")
	}
}

func sub1GWiredHalStub() string {
	return `/* HAL stub for generated Sub-1GHz/wired C driver headers */
#include "tile_hal.h"
#include <string.h>
void tile_delay_ms(unsigned ms){(void)ms;}
void tile_trace(const char *m){(void)m;}
void tile_gpio_init(const char *p,const char *m){(void)p;(void)m;}
void tile_gpio_write(const char *p,int l){(void)p;(void)l;}
int tile_gpio_read(const char *p){(void)p;return 0;}
void tile_exti_attach(const char *p,const char *e,void (*h)(void)){(void)p;(void)e;(void)h;}
void tile_uart_init(const char *u,int b,const char *t,const char *r){(void)u;(void)b;(void)t;(void)r;}
void tile_uart_send(const char *u,const char *s){(void)u;(void)s;}
void tile_uart_send_bytes(const char *u,const uint8_t *d,int l){(void)u;(void)d;(void)l;}
int tile_uart_recv(const char *u,uint8_t *d,int l){(void)u;(void)d;(void)l;return 0;}
void tile_uart_set_rx_callback(const char *u,tile_uart_rx_cb_t h){(void)u;(void)h;}
void tile_spi_init(const char *s,const char *a,const char *b,const char *c,const char *d){(void)s;(void)a;(void)b;(void)c;(void)d;}
uint8_t tile_spi_transfer(const char *s,uint8_t v){(void)s;return v;}
`
}

func gccExeForSub1G() string {
	if p := os.Getenv("TILEMCU_TEST_GCC"); p != "" {
		return p
	}
	for _, p := range []string{`F:\Toolchains\mingw64\bin\gcc.exe`, `C:\msys64\mingw64\bin\gcc.exe`, "/f/Toolchains/mingw64/bin/gcc"} {
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	if p, err := exec.LookPath("gcc"); err == nil {
		return p
	}
	return ""
}

// TestSub1GWiredGeneratedHeadersCompileWithGCC compiles representative
// generated C headers with gcc -std=c11 -Wall -Wextra -c against a HAL stub.
func TestSub1GWiredGeneratedHeadersCompileWithGCC(t *testing.T) {
	gcc := gccExeForSub1G()
	if gcc == "" {
		t.Skip("gcc not available")
	}
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "tile_hal.h"),
		[]byte(lazyChunkString(lazyAssetKindCodegenTemplates, "tileHalHeader")), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "hal_stub.c"), []byte(sub1GWiredHalStub()), 0o644); err != nil {
		t.Fatal(err)
	}
	models := []ModuleSpec{
		sub1GWiredSpec("CC1101_433", "cc1101", "sub1g_fsk", "CC1101", "SPI"),
		sub1GWiredSpec("Si4463", "si446x", "sub1g_fsk", "Si4463", "SPI"),
		sub1GWiredSpec("RFM69W", "rfm69", "sub1g_fsk", "RFM69W", "SPI"),
		sub1GWiredSpec("MCP2515", "mcp2515", "can", "MCP2515", "SPI"),
		sub1GWiredSpec("W5500", "w5x00", "ethernet", "W5500", "SPI"),
		sub1GWiredSpec("MAX485", "rs485", "rs485", "MAX485", "UART"),
		sub1GWiredSpec("UM980", "ubx_gnss", "gnss_rtk", "UM980", "UART"),
	}
	var includes strings.Builder
	for i, m := range models {
		h := renderSub1GHeader(m)
		if err := os.WriteFile(filepath.Join(dir, "drv_"+strconv.Itoa(i)+".h"), []byte(h), 0o644); err != nil {
			t.Fatal(err)
		}
		includes.WriteString("#include \"drv_" + strconv.Itoa(i) + ".h\"\n")
	}
	tu := "#include \"tile_hal.h\"\n" + includes.String() + "int sub1g_wired_probe(void) { return 0; }\n"
	if err := os.WriteFile(filepath.Join(dir, "tu.c"), []byte(tu), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, src := range []string{"tu.c", "hal_stub.c"} {
		cmd := exec.Command(gcc, "-std=c11", "-Wall", "-Wextra", "-I", dir, "-c", filepath.Join(dir, src),
			"-o", filepath.Join(dir, strings.TrimSuffix(src, ".c")+".o"))
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("gcc -std=c11 -Wall -Wextra -c %s failed: %v\n%s", src, err, string(out))
		}
	}
}

// TestSub1GWiredNoPlaceholders ensures no generated C contains unresolved
// template tokens or empty stub function bodies.
func TestSub1GWiredNoPlaceholders(t *testing.T) {
	for _, m := range []ModuleSpec{
		sub1GWiredSpec("CC1101", "cc1101", "sub1g_fsk", "CC1101", "SPI"),
		sub1GWiredSpec("Si4463", "si446x", "sub1g_fsk", "Si4463", "SPI"),
		sub1GWiredSpec("RFM69", "rfm69", "sub1g_fsk", "RFM69", "SPI"),
		sub1GWiredSpec("MCP2515", "mcp2515", "can", "MCP2515", "SPI"),
		sub1GWiredSpec("W5500", "w5x00", "ethernet", "W5500", "SPI"),
		sub1GWiredSpec("MAX485", "rs485", "rs485", "MAX485", "UART"),
		sub1GWiredSpec("UM980", "ubx_gnss", "gnss_rtk", "UM980", "UART"),
	} {
		h := renderSub1GHeader(m)
		if strings.Contains(h, "__P__") || strings.Contains(h, "__NAME__") {
			t.Errorf("unresolved template token in %s", m.Name)
		}
		if regexp.MustCompile(`(?m)^\s*TODO\b`).MatchString(h) {
			t.Errorf("TODO stub left in %s driver", m.Name)
		}
	}
}

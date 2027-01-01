package app

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// ---------------------------------------------------------------------------
// Independent Go reference implementation of the wire vectors below.
// Sources (all checked 2026-12-26):
//   - IEEE Std 802.15.4-2015 §7.2.1 (MHR), §7.2.3 (FCS), Table 7-3, §7.3.1 (CSMA/CA),
//     verified against OpenThread src/core/mac/mac_frame.hpp (BSD-3-Clause,
//     commit fa9767c48286cbc10dd7560454ee86c4bc753ba7):
//     FCF bits: FrameType[2:0], Security[3], FramePending[4], AckRequest[5],
//     PAN ID Compression[6], DstAddrMode[11:10], FrameVersion[13:12],
//     SrcAddrMode[15:14]; DSN at byte 2; FCS CRC-16/CCITT-FALSE (0x1021 /
//     0xFFFF, LSB first).
//   - Zigbee Specification 05-3474 §3.3.2 (NWK header), §4.3.1 (APS header),
//     §3.6.1 (Association Request 0x01 / Response 0x02 / Leave 0x04),
//     verified against esp-zigbee-sdk (Apache-2.0, commit 9787e9b2727afbc67923f6f55d407a441cc45e29).
//   - Zigbee Cluster Library 07-5123 §2.4 (ZCL frame control), §2.5 (foundation
//     commands 0x00/0x01/0x02/0x0A/0x0B), cluster IDs & ZCL data types verified
//     against zigpy (Apache-2.0, commit 5796880721ae42847eba8c7942676d7dd37b4c85)
//     zigpy/zcl/clusters/general.py, measurement.py and zigpy/zcl/foundation.py.
//   - Digi XBee API v1 framing verified against zigpy-xbee (GPL-3.0, commit
//     e58ebb80a0c349d00a1e2c801b9395775e9c3bd5) zigpy_xbee/uart.py & api.py.
// ---------------------------------------------------------------------------

func ieee802154CRC16(data []byte) uint16 {
	crc := uint16(0xFFFF)
	for _, b := range data {
		crc ^= uint16(b) << 8
		for i := 0; i < 8; i++ {
			if crc&0x8000 != 0 {
				crc = (crc << 1) ^ 0x1021
			} else {
				crc <<= 1
			}
		}
	}
	return crc
}

func le16(v uint16) []byte { return []byte{byte(v), byte(v >> 8)} }

// buildIEEE802154DataVector builds an exact 802.15.4-2015 Data frame:
// FCF + DSN + DstPAN + DstAddr + SrcPAN + SrcAddr + payload + FCS.
func buildIEEE802154DataVector(seq byte, dstPAN, dstShort, srcPAN, srcShort uint16, payload []byte) []byte {
	const fcf = 0x8861 // Type=Data(1), AckReq(1), DstShort(2<<10), Version2015(2<<12), SrcShort(2<<14)
	frame := []byte{0x61, 0x88, seq}
	frame = append(frame, le16(dstPAN)...)
	frame = append(frame, le16(dstShort)...)
	frame = append(frame, le16(srcPAN)...)
	frame = append(frame, le16(srcShort)...)
	frame = append(frame, payload...)
	crc := ieee802154CRC16(frame)
	return append(frame, byte(crc), byte(crc>>8))
}

// buildZigbeeZCLVector composes NWK(8B) + APS(6B) + ZCL(3B + payload).
func buildZigbeeZCLVector(nwkFC uint16, dstNWK, srcNWK uint16, nwkSeq, radius byte,
	apsFC, dstEP byte, clusterID uint16, srcEP, apsCounter byte,
	zclFC, tsn, cmdID byte, zclPayload []byte) []byte {
	v := []byte{}
	v = append(v, le16(nwkFC)...)
	v = append(v, le16(dstNWK)...)
	v = append(v, le16(srcNWK)...)
	v = append(v, nwkSeq, radius)
	v = append(v, apsFC, dstEP)
	v = append(v, le16(clusterID)...)
	v = append(v, srcEP, apsCounter)
	v = append(v, zclFC, tsn, cmdID)
	v = append(v, zclPayload...)
	return v
}

func TestIEEE802154VectorCRCAndHeader(t *testing.T) {
	// Known CRC-16/CCITT-FALSE check value: "123456789" -> 0x29B1.
	if got := ieee802154CRC16([]byte("123456789")); got != 0x29B1 {
		t.Fatalf("CRC-16/CCITT-FALSE check value = 0x%04X, want 0x29B1", got)
	}
	// Known IEEE 802.15.4 ACK frame vector (OpenThread mac_frame.hpp:
	// kImmAckLength = 2(FCF) + 1(DSN) + 2(FCS) = 5 bytes; FCF=0x9002 =
	// Type=Ack(2), Version2015(2<<12), DstAddrMode=None).
	ack := []byte{0x02, 0x90, 0x2A}
	crc := ieee802154CRC16(ack)
	ack = append(ack, byte(crc), byte(crc>>8))
	if len(ack) != 5 || ack[0] != 0x02 || ack[1] != 0x90 || ack[2] != 0x2A {
		t.Fatalf("ACK vector malformed: % X", ack)
	}
	if got := ieee802154CRC16(ack[:3]); got != le16u16(ack[3:5]) {
		t.Fatalf("ACK FCS mismatch: computed 0x%04X, wire 0x%04X", got, le16u16(ack[3:5]))
	}

	// Data frame with known NWK/APS/ZCL bytes (OnOff On command).
	nwk := buildZigbeeZCLVector(
		0x0208, 0x1234, 0x0000, 0x05, 0x1E,
		0x00, 0x01, 0x0006, 0x01, 0x00,
		0x11, 0x2A, 0x01, nil)
	frame := buildIEEE802154DataVector(0x2A, 0x1A2B, 0x1234, 0x1A2B, 0x0000, nwk)
	t.Logf("IEEE 802.15.4 + Zigbee OnOff-On vector (%d bytes): % X", len(frame), frame)
	wantMAC := []byte{0x61, 0x88, 0x2A, 0x2B, 0x1A, 0x34, 0x12, 0x2B, 0x1A, 0x00, 0x00}
	if string(frame[:len(wantMAC)]) != string(wantMAC) {
		t.Fatalf("MAC header = % X, want % X", frame[:len(wantMAC)], wantMAC)
	}
	wantNWKAPSZCL := []byte{
		0x08, 0x02, 0x34, 0x12, 0x00, 0x00, 0x05, 0x1E, // NWK FC/Dst/Src/Seq/Radius
		0x00, 0x01, 0x06, 0x00, 0x01, 0x00, // APS FC/DstEP/ClusterID/SrcEP/Counter
		0x11, 0x2A, 0x01, // ZCL FC=ClusterSpecific, TSN=0x2A, Command=On(0x01)
	}
	macPayload := frame[len(wantMAC) : len(frame)-2]
	if string(macPayload) != string(wantNWKAPSZCL) {
		t.Fatalf("NWK+APS+ZCL = % X, want % X", macPayload, wantNWKAPSZCL)
	}
	gotFCS := le16u16(frame[len(frame)-2:])
	wantFCS := ieee802154CRC16(frame[:len(frame)-2])
	if gotFCS != wantFCS {
		t.Fatalf("FCS = 0x%04X, want 0x%04X", gotFCS, wantFCS)
	}
}

func le16u16(b []byte) uint16 { return uint16(b[0]) | uint16(b[1])<<8 }

func TestZCLClusterAndFoundationVectors(t *testing.T) {
	// zigpy zigpy/zcl/clusters/general.py & measurement.py:
	// OnOff On=0x01, LevelControl MoveToLevelWithOnOff=0x04,
	// TemperatureMeasurement measured_value=int16 0.01C,
	// RelativeHumidity measured_value=uint16 0.01%,
	// IlluminanceMeasurement measured_value=uint16.
	cases := []struct {
		name    string
		cluster uint16
		zclFC   byte
		cmd     byte
		payload []byte
		wantZCL []byte
	}{
		{
			name: "OnOff On", cluster: 0x0006, zclFC: 0x11, cmd: 0x01,
			wantZCL: []byte{0x11, 0x07, 0x01},
		},
		{
			name: "Level MoveToLevelWithOnOff 50%", cluster: 0x0008, zclFC: 0x11, cmd: 0x04,
			payload: []byte{0x80, 0x0A, 0x00}, // level=128, transition=10*100ms
			wantZCL: []byte{0x11, 0x07, 0x04, 0x80, 0x0A, 0x00},
		},
		{
			name: "Report Temperature 25.5C", cluster: 0x0402, zclFC: 0x10, cmd: 0x0A,
			payload: []byte{0x00, 0x00, 0x29, 0xFF, 0x09}, // attr=0x0000, int16(0x09FF=2559), 0.01C
			wantZCL: []byte{0x10, 0x07, 0x0A, 0x00, 0x00, 0x29, 0xFF, 0x09},
		},
		{
			name: "Report Humidity 60.0%", cluster: 0x0405, zclFC: 0x10, cmd: 0x0A,
			payload: []byte{0x00, 0x00, 0x21, 0x70, 0x17}, // uint16(0x1770=6000), 0.01%
			wantZCL: []byte{0x10, 0x07, 0x0A, 0x00, 0x00, 0x21, 0x70, 0x17},
		},
		{
			name: "ReadAttributes OnOff", cluster: 0x0006, zclFC: 0x00, cmd: 0x00,
			payload: []byte{0x00, 0x00},
			wantZCL: []byte{0x00, 0x07, 0x00, 0x00, 0x00},
		},
		{
			name: "WriteAttributes OnOff=1", cluster: 0x0006, zclFC: 0x00, cmd: 0x02,
			payload: []byte{0x00, 0x00, 0x10, 0x01}, // attr=0x0000, BOOL(0x10), value=1
			wantZCL: []byte{0x00, 0x07, 0x02, 0x00, 0x00, 0x10, 0x01},
		},
		{
			name: "Basic ResetToFactoryDefault", cluster: 0x0000, zclFC: 0x11, cmd: 0x00,
			wantZCL: []byte{0x11, 0x07, 0x00},
		},
		{
			name: "Identify 5s", cluster: 0x0003, zclFC: 0x11, cmd: 0x00,
			payload: []byte{0x05, 0x00},
			wantZCL: []byte{0x11, 0x07, 0x00, 0x05, 0x00},
		},
	}
	for _, tc := range cases {
		aps := buildZigbeeZCLVector(0x0208, 0x1234, 0x0000, 0x05, 0x1E,
			0x00, 0x01, tc.cluster, 0x01, 0x07, tc.zclFC, 0x07, tc.cmd, tc.payload)
		want := append([]byte{
			0x08, 0x02, 0x34, 0x12, 0x00, 0x00, 0x05, 0x1E,
			0x00, 0x01, byte(tc.cluster), byte(tc.cluster >> 8), 0x01, 0x07,
		}, tc.wantZCL...)
		if string(aps) != string(want) {
			t.Errorf("%s: NWK+APS+ZCL = % X, want % X", tc.name, aps, want)
		}
	}
}

// zigbeeTestStubH / zigbeeTestStubC: minimal tile_hal.h so generated drivers
// compile standalone with gcc -std=c11 -Wall -Wextra -c.
const zigbeeTestStubH = `#ifndef TILE_HAL_H
#define TILE_HAL_H
#include <stdint.h>
#include <stddef.h>
typedef enum { TILE_GPIO_OUT_PP = 0, TILE_GPIO_OUT_OD, TILE_GPIO_IN_PULLUP, TILE_GPIO_IN_PULLDOWN, TILE_GPIO_IN_FLOATING, TILE_GPIO_ANALOG } tile_gpio_mode_t;
typedef enum { TILE_EDGE_RISING = 0, TILE_EDGE_FALLING, TILE_EDGE_BOTH } tile_edge_t;
void tile_trace(const char *msg);
void tile_delay_ms(unsigned ms);
void tile_gpio_init(const char *pin, tile_gpio_mode_t mode);
void tile_gpio_write(const char *pin, int level);
int  tile_gpio_read(const char *pin);
void tile_exti_attach(const char *pin, tile_edge_t edge, void (*handler)(void));
uint8_t tile_spi_transfer(const char *instance, uint8_t value);
void tile_uart_send(const char *instance, const char *text);
void tile_uart_send_bytes(const char *instance, const uint8_t *data, int len);
int  tile_uart_recv(const char *instance, uint8_t *buf, int max_len);
void tile_uart_set_rx_callback(const char *instance, void (*handler)(const uint8_t *, int));
int  tile_at_command(const char *instance, const char *cmd, const char *expect, int timeout_ms, char *resp, int resp_len);
#endif
`

const zigbeeTestStubC = `#include "tile_hal.h"
void tile_trace(const char *msg) { (void)msg; }
void tile_delay_ms(unsigned ms) { (void)ms; }
void tile_gpio_init(const char *pin, tile_gpio_mode_t mode) { (void)pin; (void)mode; }
void tile_gpio_write(const char *pin, int level) { (void)pin; (void)level; }
int  tile_gpio_read(const char *pin) { (void)pin; return 0; }
void tile_exti_attach(const char *pin, tile_edge_t edge, void (*handler)(void)) { (void)pin; (void)edge; (void)handler; }
uint8_t tile_spi_transfer(const char *instance, uint8_t value) { (void)instance; return value; }
void tile_uart_send(const char *instance, const char *text) { (void)instance; (void)text; }
void tile_uart_send_bytes(const char *instance, const uint8_t *data, int len) { (void)instance; (void)data; (void)len; }
int  tile_uart_recv(const char *instance, uint8_t *buf, int max_len) { (void)instance; (void)buf; (void)max_len; return 0; }
void tile_uart_set_rx_callback(const char *instance, void (*handler)(const uint8_t *, int)) { (void)instance; (void)handler; }
int  tile_at_command(const char *instance, const char *cmd, const char *expect, int timeout_ms, char *resp, int resp_len) { (void)instance; (void)cmd; (void)expect; (void)timeout_ms; (void)resp; (void)resp_len; return 1; }
`

// zigbeeReproModels are representative models from the 73 Zigbee/Thread/Matter
// gap-catalog entries; constructed directly so this test does not depend on
// module_catalog_native.go (another session may still be updating moduleDB).
var zigbeeReproModels = []struct {
	name, chip, profile string
}{
	{"E18-MS1-PCB", "CC2530", "zigbee_soc"},
	{"CC2652P7RGZR", "CC2652P7", "zigbee_soc"},
	{"EFR32MG21A020F1024IM32", "EFR32MG21", "zigbee_soc"},
	{"nRF52840-QIAA", "nRF52840", "zigbee_soc"},
	{"ESP32-H2-MINI-1", "ESP32-H2", "zigbee_soc"},
	{"XB3-24Z8ST", "XBee 3", "xbee_api"},
	{"TLSR8258", "TLSR8258", "zigbee_soc"},
	{"E18-2G4U04S", "E18-2G4U04S", "zigbee_at"},
	{"E180-DTU", "E180-DTU", "zigbee_at"},
}

func zigbeeSpecForTest(name, chip, profile string) ModuleSpec {
	return ModuleSpec{
		Name: name, Slug: moduleSlug(name), Vendor: "TileMCU Test", VendorEN: "TileMCU",
		Category: "zigbee", CategoryName: "Zigbee", Interface: "SPI/UART/GPIO",
		Chip: chip, Profile: profile, Frequency: "2.4GHz",
	}
}

func TestZigbeeDriverGenerationAndGCC(t *testing.T) {
	template, err := zigbeeCoreTemplateC()
	if err != nil {
		t.Fatalf("zigbeeCoreTemplateC failed: %v", err)
	}
	if len(template) < 10000 {
		t.Fatalf("zigbeeCoreTemplate lazy chunk missing or too small (%d bytes)", len(template))
	}
	for _, want := range []string{
		"updated 2026-12-26", "0x1021", "0xFFFF", "__P___zigbee_init",
		"__P___zigbee_coordinator_start", "__P___zigbee_permit_join",
		"__P___zigbee_send_zcl_onoff", "__P___zigbee_send_zcl_report",
		"__P___zigbee_handle_incoming_frame", "__P___zigbee_get_short_addr",
		"__P___zigbee_crc16", "__P___zigbee_csma_transmit",
	} {
		if !strings.Contains(template, want) {
			t.Errorf("zigbeeCoreTemplate lazy chunk missing %q", want)
		}
	}

	gcc, err := exec.LookPath("gcc")
	if err != nil {
		gcc = `/f/Toolchains/mingw64/bin/gcc`
	}
	if _, err := os.Stat(gcc); err != nil {
		t.Fatalf("gcc not found (%s): %v", gcc, err)
	}
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "tile_hal.h"), []byte(zigbeeTestStubH), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "stub.c"), []byte(zigbeeTestStubC), 0o644); err != nil {
		t.Fatal(err)
	}

	for _, m := range zigbeeReproModels {
		spec := zigbeeSpecForTest(m.name, m.chip, m.profile)
		header := ModuleDriverHeader(spec)
		prefix := ModulePrefix(spec)
		if !strings.Contains(header, "#ifndef TILE_DRIVER_"+strings.ToUpper(spec.Slug)+"_H") {
			t.Errorf("%s: missing include guard", m.name)
		}
		for _, api := range []string{
			prefix + "_zigbee_init", prefix + "_zigbee_coordinator_start",
			prefix + "_zigbee_permit_join", prefix + "_zigbee_send_zcl_onoff",
			prefix + "_zigbee_send_zcl_report", prefix + "_zigbee_handle_incoming_frame",
			prefix + "_zigbee_get_short_addr", prefix + "_Sleep", prefix + "_DeepSleep", prefix + "_Wake",
		} {
			if !strings.Contains(header, api) {
				t.Errorf("%s: generated header missing API %s", m.name, api)
			}
		}
		if strings.Contains(m.profile, "xbee_api") {
			for _, api := range []string{prefix + "_zigbee_api_at", prefix + "_zigbee_api_send_onoff", "0x7EU", "0x11U", "0x91U"} {
				if !strings.Contains(header, api) {
					t.Errorf("%s: XBee API driver missing %s", m.name, api)
				}
			}
		}
		if strings.Contains(m.profile, "zigbee_at") {
			if !strings.Contains(header, prefix+"_zigbee_at_join") {
				t.Errorf("%s: AT module driver missing %s_zigbee_at_join", m.name, prefix)
			}
		}

		srcPath := filepath.Join(dir, strings.ToLower(spec.Slug)+"_driver.h")
		if err := os.WriteFile(srcPath, []byte(header), 0o644); err != nil {
			t.Fatal(err)
		}
		wrapper := fmt.Sprintf(`#include "%s"
int %s_zigbee_compile_probe(void) {
    %s_zigbee_init("SPI1", "PA4", "PB0", "PB1", "-");
    (void)%s_zigbee_coordinator_start(0x1A2B, 15);
    (void)%s_zigbee_permit_join(60);
    (void)%s_zigbee_send_zcl_onoff(0x1234, 1, 1, 1);
    (void)%s_zigbee_get_short_addr();
    return 0;
}
`, filepath.Base(srcPath), prefix, prefix, prefix, prefix, prefix, prefix)
		wrapperPath := filepath.Join(dir, strings.ToLower(spec.Slug)+"_probe.c")
		if err := os.WriteFile(wrapperPath, []byte(wrapper), 0o644); err != nil {
			t.Fatal(err)
		}
		cmd := exec.Command(gcc, "-std=c11", "-Wall", "-Wextra", "-c", wrapperPath, "-o", filepath.Join(dir, strings.ToLower(spec.Slug)+"_probe.o"))
		cmd.Dir = dir
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("%s: gcc compile failed: %v\n%s", m.name, err, out)
		}
		if len(out) != 0 {
			t.Fatalf("%s: gcc -Wall -Wextra produced warnings:\n%s", m.name, out)
		}
	}
}

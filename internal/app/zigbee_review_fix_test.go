package app

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// TestZigbeeCoreTemplateFromLazyChunk verifies the Zigbee C protocol template is
// served through the same embedded lazy-chunk mechanism as the other drivers,
// including when the working directory is not the project root.
func TestZigbeeCoreTemplateFromLazyChunk(t *testing.T) {
	got, err := zigbeeCoreTemplateC()
	if err != nil {
		t.Fatalf("zigbeeCoreTemplateC failed: %v", err)
	}
	if len(got) < 10000 {
		t.Fatalf("zigbeeCoreTemplate lazy chunk missing or too small (%d bytes)", len(got))
	}
	if got != lazyChunkString(lazyAssetKindDrivers, "zigbeeCoreTemplate") {
		t.Fatal("zigbeeCoreTemplateC did not return the drivers lazy chunk template")
	}
	for _, want := range []string{"__P___zigbee_send_zcl", "__P___zigbee_api_parse_rx", "__P___zigbee_crc16"} {
		if !strings.Contains(got, want) {
			t.Errorf("zigbeeCoreTemplate missing %q", want)
		}
	}
	for _, marker := range []string{"7.2.1.6", "7.2.1.1", "7.2.1.10"} {
		if strings.Contains(got, marker) {
			t.Errorf("zigbeeCoreTemplate still contains polluted clause marker %q", marker)
		}
	}
	if !strings.Contains(got, "IEEE 802.15.4-2015 §7.2.1 (MHR)") || !strings.Contains(got, "§7.2.3 (FCS)") {
		t.Error("zigbeeCoreTemplate missing corrected IEEE 802.15.4-2015 clause numbers")
	}

	// Confirm the browser chunk carries the same template key.
	chunkGz := "web/chunks/drivers.json.gz"
	raw, err := os.ReadFile(chunkGz)
	if err != nil {
		t.Fatalf("read %s: %v", chunkGz, err)
	}
	zr, err := gzip.NewReader(bytes.NewReader(raw))
	if err != nil {
		t.Fatalf("gzip reader %s: %v", chunkGz, err)
	}
	plain, err := io.ReadAll(zr)
	_ = zr.Close()
	if err != nil {
		t.Fatalf("decompress %s: %v", chunkGz, err)
	}
	var payload map[string]string
	if err := json.Unmarshal(plain, &payload); err != nil {
		t.Fatalf("unmarshal %s: %v", chunkGz, err)
	}
	if payload["zigbeeCoreTemplate"] != got {
		t.Fatalf("%s lacks the current zigbeeCoreTemplate", chunkGz)
	}
}

// TestZigbeeDriverTemplateIndependentOfCWD ensures code generation succeeds
// when os.ReadFile("assets/lazy/zigbee_stack.json") would fail.
func TestZigbeeDriverTemplateIndependentOfCWD(t *testing.T) {
	prev, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	if err := os.Chdir(dir); err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := os.Chdir(prev); err != nil {
			t.Error(err)
		}
	}()

	spec := zigbeeSpecForTest("XB3-24Z8ST", "XBee 3", "xbee_api")
	header := ModuleDriverHeader(spec)
	prefix := ModulePrefix(spec)
	if !strings.Contains(header, prefix+"_zigbee_crc16") {
		t.Fatal("Zigbee driver header generated from a different cwd lacks the protocol stack")
	}
	if !strings.Contains(header, prefix+"_zigbee_api_parse_rx") {
		t.Fatal("Zigbee driver header generated from a different cwd lacks XBee API parser")
	}
}

// TestZigbeeRouteNextBoundary checks that the dead route_next function was
// removed and that send_zcl documents its star/one-hop routing boundary.
func TestZigbeeRouteNextBoundary(t *testing.T) {
	tpl, err := zigbeeCoreTemplateC()
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(tpl, "__P___zigbee_route_next") {
		t.Error("dead __P___zigbee_route_next remains in the C template")
	}
	idx := strings.Index(tpl, "/* Routing boundary: star/one-hop only.")
	if idx < 0 {
		t.Fatal("__P___zigbee_send_zcl routing boundary comment not found")
	}
	next := strings.Index(tpl, "/* --- Public TileMCU Zigbee API --- */")
	if next < 0 {
		t.Fatal("public API section not found")
	}
	sendFn := tpl[idx:next]
	if !strings.Contains(sendFn, "star/one-hop") || !strings.Contains(sendFn, "AODV route discovery") {
		t.Error("__P___zigbee_send_zcl does not document its star/one-hop routing boundary")
	}
}

// TestZigbeeXBee91ExplicitRxVector decodes an unescaped Digi XBee API v1 0x91
// Explicit Rx Indicator frame against the generated C parser.
// Frame layout (XBee API v1): 0x91 + srcEUI64(8) + srcNWK(2 BE) + srcEP(1) +
// dstEP(1) + cluster(2 BE) + profile(2 BE) + receiveOptions(1) + ZCL(>=3).
func TestZigbeeXBee91ExplicitRxVector(t *testing.T) {
	frame := []byte{
		0x91,
		0x00, 0x11, 0x22, 0x33, 0x44, 0x55, 0x66, 0x77, // src EUI64
		0x12, 0x34, // src NWK 16-bit
		0x01,       // source endpoint
		0x02,       // destination endpoint
		0x00, 0x06, // cluster ID OnOff
		0x01, 0x04, // profile ID Home Automation
		0x01,             // receive options
		0x11, 0x2A, 0x01, // ZCL FC=Cluster, TSN=0x2A, On/Off On
	}
	var sum byte
	for _, b := range frame[1:] {
		sum += b
	}
	frame = append(frame, 0xFF-sum)

	tpl, err := zigbeeCoreTemplateC()
	if err != nil {
		t.Fatal(err)
	}
	apiPos := strings.Index(tpl, "static int __P___zigbee_api_parse_rx(")
	if apiPos < 0 {
		t.Fatal("XBee API parser missing from template")
	}
	parser := tpl[apiPos:]
	if end := strings.Index(parser, "/* ---- Standard TileMCU module driver surface"); end >= 0 {
		parser = parser[:end]
	}
	if !strings.Contains(parser, "len < 21") {
		t.Error("0x91 parser initial length check should require at least 21 bytes (1+17+3)")
	}
	if !strings.Contains(parser, "p += 3; /* profile ID(2) + receive options(1) */") {
		t.Error("0x91 parser should skip 3 bytes after cluster ID, not 4")
	}
	if strings.Contains(parser, "reserved(1)") {
		t.Error("0x91 parser still mentions non-existent reserved byte")
	}

	// Execute the real generated C parser with a tiny HAL stub + harness so the
	// vector tests the shipped code, not just its source text.
	frameBytes := make([]string, len(frame))
	for i, b := range frame {
		frameBytes[i] = fmt.Sprintf("0x%02XU", b)
	}
	const harness = `
#include "tile_hal.h"
#include <stdio.h>
#include "xbee_driver.h"

int main(void) {
    static const uint8_t frame[] = {FRAME_BYTES};
    zb_zcl_t zcl;
    int ok = xb_zigbee_api_parse_rx(frame, (int)sizeof(frame), &zcl);
    if (!ok) { printf("parse failed\n"); return 1; }
    printf("%u %u %u %u %u %u %u %u",
        (unsigned)zcl.src_short, (unsigned)zcl.src_ep, (unsigned)zcl.dst_ep,
        (unsigned)zcl.cluster_id, (unsigned)zcl.fc, (unsigned)zcl.tsn,
        (unsigned)zcl.cmd_id, (unsigned)zcl.data_len);
    for (int i = 0; i < zcl.data_len; ++i) printf(" %02X", (unsigned)zcl.data[i]);
    printf("\n");
    return 0;
}
`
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
	spec := zigbeeSpecForTest("XB3-24Z8ST", "XBee 3", "xbee_api")
	header := ModuleDriverHeader(spec)
	prefix := ModulePrefix(spec)
	if err := os.WriteFile(filepath.Join(dir, "xbee_driver.h"), []byte(header), 0o644); err != nil {
		t.Fatal(err)
	}
	src := strings.ReplaceAll(harness, "FRAME_BYTES", strings.Join(frameBytes, ", "))
	src = strings.ReplaceAll(src, "zb_zcl_t", prefix+"_zigbee_zcl_t")
	src = strings.ReplaceAll(src, "xb_zigbee_api_parse_rx", prefix+"_zigbee_api_parse_rx")
	if err := os.WriteFile(filepath.Join(dir, "main.c"), []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	exe := filepath.Join(dir, "vector.exe")
	build := exec.Command(gcc, "-std=c11", "-Wall", "-Wextra", filepath.Join(dir, "main.c"), filepath.Join(dir, "stub.c"), "-o", exe)
	build.Dir = dir
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("gcc compile 0x91 vector failed: %v\n%s", err, out)
	}
	out, err := exec.Command(exe).CombinedOutput()
	if err != nil {
		t.Fatalf("run 0x91 vector failed: %v\n%s", err, out)
	}
	want := "4660 1 2 6 17 42 1 1 92"
	if got := strings.TrimSpace(string(out)); got != want {
		t.Fatalf("0x91 parsed = %q, want %q", got, want)
	}
}

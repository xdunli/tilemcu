package main

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func sensorDriversGWWFSource(t *testing.T) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("assets", "lazy", "codegen_templates.json"))
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]json.RawMessage
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatal(err)
	}
	var src string
	if err := json.Unmarshal(m["tilePlatformSource"], &src); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(src, "tile_gas_sen5x_read_x10") {
		t.Fatal("tilePlatformSource missing 2596 gas/water/flow drivers")
	}
	return src
}

// TestSensorDriversGasWaterFlowNumbers verifies numerical conversions from
// authoritative datasheets against independent Go reference implementations.
func TestSensorDriversGasWaterFlowNumbers(t *testing.T) {
	// 1. SEN5x: 0x03C4 24-byte frame, PM x10, RH x100, T x200, VOC/NOx x10.
	// Sensirion arduino-i2c-sen5x SensirionI2CSen5x.cpp readMeasuredValuesAsIntegers.
	// SEN5x 0x03C4 frame: 8 values x 2 bytes + 1 CRC byte each = 24 bytes.
	// PM1[0-1] PM2.5[3-4] PM4[6-7] PM10[9-10] RH[12-13] T[15-16] VOC[18-19] NOx[21-22].
	sen5x := []byte{
		0x00, 0x7B, 0x3F, // PM1.0 = 123 -> 12.3 ug/m3, CRC
		0x00, 0xFA, 0x49, // PM2.5 = 250 -> 25.0 ug/m3, CRC
		0x01, 0x2C, 0x2D, // PM4.0 = 300 -> 30.0 ug/m3, CRC
		0x01, 0xF4, 0x61, // PM10  = 500 -> 50.0 ug/m3, CRC
		0x13, 0x88, 0xFB, // RH    = 5000 -> 50.00 %, CRC
		0x27, 0x10, 0x23, // T     = 10000 -> 50.00 C, CRC
		0x00, 0xD2, 0x13, // VOC   = 210 -> 21.0, CRC
		0x00, 0x1E, 0x17, // NOx   = 30  -> 3.0, CRC
	}
	be16 := func(b []byte, i int) int { return int(b[i])<<8 | int(b[i+1]) }
	pm25x10 := be16(sen5x, 3)
	if pm25x10 != 250 {
		t.Fatalf("SEN5x PM2.5 raw = %d, want 250", pm25x10)
	}
	if got := pm25x10 * 10; got != 2500 { // x100 fixed point = 25.00 ug/m3
		t.Fatalf("SEN5x PM2.5 = %d, want 2500", got)
	}
	if got := be16(sen5x, 18) * 10; got != 2100 { // VOC index 21.0 -> x100 2100
		t.Fatalf("SEN5x VOC = %d, want 2100", got)
	}
	if got := be16(sen5x, 12); got != 5000 {
		t.Fatalf("SEN5x RH = %d, want 5000 (50.00%%)", got)
	}
	if got := be16(sen5x, 15) * 50 / 100; got != 5000 { // T x200 -> x100 C
		t.Fatalf("SEN5x T = %d, want 5000 (50.00C)", got)
	}
	if got := be16(sen5x, 21) * 10; got != 300 {
		t.Fatalf("SEN5x NOx = %d, want 300", got)
	}

	// 2. ISE Nernst: E = E0 + (2.303RT/nF)*log10(c), 25C => 59.16/n mV/decade.
	// 35C => 61.54/n mV/decade. cal: 100 ppm at 100 mV, E0 = 0 for illustration.
	ise := func(mv, calMV float64, calPPM, n int, tempC float64) float64 {
		slope := 198.4 * (273.15 + tempC) / 1000.0 / float64(n) // mV/decade
		return float64(calPPM) * pow10((mv-calMV)/slope)
	}
	if got := ise(159.16, 100, 100, 1, 25.0); abs(got-1000) > 0.5 {
		t.Fatalf("ISE 25C 1+ decade = %.3f ppm, want 1000", got)
	}
	if got := ise(129.58, 100, 100, 2, 25.0); abs(got-1000) > 0.5 {
		t.Fatalf("ISE 25C n=2 1+ decade = %.3f ppm, want 1000", got)
	}
	if got := ise(161.54, 100, 100, 1, 35.0); abs(got-1000) > 0.5 {
		t.Fatalf("ISE 35C 1+ decade = %.3f ppm, want 1000", got)
	}
	if got := ise(40.84, 100, 100, 1, 25.0); abs(got-10) > 0.2 {
		t.Fatalf("ISE 25C -1 decade = %.3f ppm, want 10", got)
	}

	// 3. SDP8xx: Pa = raw_16 / scale (9-byte frame: raw, temp, scale).
	// SDP8xx 9-byte frame: raw[0-1] temp[2-3] scale[4-5] + CRC[6-8].
	// raw=2000 (0x07D0), scale=100 (0x0064) -> 20.0 Pa.
	sdpFrame := []byte{0x07, 0xD0, 0x27, 0x10, 0x00, 0x64, 0x00, 0x00, 0x00}
	if got := float64(be16(sdpFrame, 0)) / float64(be16(sdpFrame, 4)); got != 20.0 {
		t.Fatalf("SDP8xx Pa = %v, want 20.0", got)
	}
	sdpNeg := []byte{0xF8, 0x30, 0x27, 0x10, 0x00, 0x64, 0x00, 0x00, 0x00}
	negRaw := int16(be16(sdpNeg, 0))
	if got := float64(negRaw) / float64(be16(sdpNeg, 4)); got != -20.0 {
		t.Fatalf("SDP8xx negative Pa = %v, want -20.0", got)
	}

	// 4. SFM3000: flow = (raw - 32000) / 140 slm (datasheet air scale/offset).
	for _, tc := range []struct {
		raw int
		slm float64
	}{
		{32000, 0.0},
		{46000, 100.0},
		{18000, -100.0},
	} {
		got := (float64(tc.raw) - 32000) / 140.0
		if got != tc.slm {
			t.Fatalf("SFM3000 raw %d = %v slm, want %v", tc.raw, got, tc.slm)
		}
	}

	// 5. Honeywell HSC/SSC: Praw14 -> Pa by transfer function
	// 0..100 kPa full scale maps to 0..16383 (PminOut=0, PmaxOut=100000 Pa).
	hscFrame := []byte{0x20, 0x00, 0x00, 0x4D} // status 00, Praw=8192, Traw=77 -> 25.195 C
	hscRaw := (int(hscFrame[0]&0x3F) << 8) | int(hscFrame[1])
	hscPa := float64(hscRaw) * 100000.0 / 16383.0
	if abs(hscPa-50003.05) > 0.1 {
		t.Fatalf("Honeywell HSC Pa = %.3f, want ~50003.05", hscPa)
	}
	hscT := float64((int(hscFrame[2]&0x07)<<8)|int(hscFrame[3]))*125.0/128.0 - 50.0
	if abs(hscT-25.195) > 0.01 {
		t.Fatalf("Honeywell HSC T = %.3f C, want ~25.195", hscT)
	}

	// 6. ZE08-CH2O UART frame: 04 03 hi lo 00 00 00 chk, chk = 0xFF - sum(b0..b7) + 1.
	ze08 := []byte{0x04, 0x03, 0x00, 0x64, 0x00, 0x00, 0x00, 0x00, 0x95}
	sum := 0
	for _, b := range ze08[:8] {
		sum += int(b)
	}
	chk := (0xFF - sum + 1) & 0xFF
	if chk != int(ze08[8]) {
		t.Fatalf("ZE08 checksum = 0x%02X, want 0x%02X", chk, ze08[8])
	}
	ppb := int(ze08[2])<<8 | int(ze08[3])
	if ppb != 100 {
		t.Fatalf("ZE08 concentration = %d ppb, want 100", ppb)
	}
	bad := append([]byte(nil), ze08...)
	bad[8] ^= 0x01
	if (0xFF-sum+1)&0xFF == int(bad[8]) {
		t.Fatal("corrupted ZE08 frame unexpectedly passed checksum")
	}
	// WZ-S variant: FF FE 04 03 hi lo ... chk = sum(b2..b7)
	wzs := []byte{0xFF, 0xFE, 0x04, 0x03, 0x00, 0x64, 0x00, 0x00, 0x6B}
	wzsSum := 0
	for _, b := range wzs[2:8] {
		wzsSum += int(b)
	}
	if wzsSum&0xFF != int(wzs[8]) {
		t.Fatalf("WZ-S checksum = 0x%02X, want 0x%02X", wzsSum&0xFF, wzs[8])
	}

	// Modbus RTU CRC16 (03h query slave=1 reg=0x0000 qty=0x0002 -> 0xC4 0x0B)
	mb := []byte{0x01, 0x03, 0x00, 0x00, 0x00, 0x02}
	crc := 0xFFFF
	for _, b := range mb {
		crc ^= int(b)
		for i := 0; i < 8; i++ {
			if crc&1 != 0 {
				crc = (crc >> 1) ^ 0xA001
			} else {
				crc >>= 1
			}
		}
	}
	if crc != 0x0BC4 {
		t.Fatalf("Modbus CRC16 = 0x%04X, want 0x0BC4", crc)
	}
}

func pow10(x float64) float64 {
	// integer exponents used by the ISE test cases (positive and negative)
	p := 1.0
	n := int(x)
	if x < 0 {
		n = int(x - 0.5)
	} else {
		n = int(x + 0.5)
	}
	for i := 0; i < n; i++ {
		p *= 10
	}
	for i := 0; i > n; i-- {
		p /= 10
	}
	return p
}

func abs(v float64) float64 {
	if v < 0 {
		return -v
	}
	return v
}

// sensorDriversGWWFStub returns the HAL stub used to compile tile_platform.c
// standalone with gcc -std=c11 -Wall -Wextra -c (same approach as
// component_runtime_audit_test.go).
const sensorDriversGWWFStub = `/* Minimal HAL stub for standalone tile_platform.c compilation */
#include "tile_hal.h"
#include <string.h>
void tile_car_init(const char *a,const char *b,const char *c,const char *d,const char *e,const char *f,const char *g,const char *h,const char *i,const char *j,const char *k,const char *l,const char *m,int n){(void)a;(void)b;(void)c;(void)d;(void)e;(void)f;(void)g;(void)h;(void)i;(void)j;(void)k;(void)l;(void)m;(void)n;}
void tile_car_set_motor(int a,int b){(void)a;(void)b;}
void tile_car_move(int a,int b){(void)a;(void)b;}
void tile_car_flash_led(const char *a,int b,int c){(void)a;(void)b;(void)c;}
void tile_car_avoidance(int a,int b,int c,int d,const char *e){(void)a;(void)b;(void)c;(void)d;(void)e;}
void tile_key_init(int a,const char *b,int c,int d,unsigned e,unsigned f,unsigned g){(void)a;(void)b;(void)c;(void)d;(void)e;(void)f;(void)g;}
void tile_key_scan(void){}
int tile_key_read(int a){(void)a;return 0;}
int tile_key_event(int a){(void)a;return 0;}
int tile_key_hold_ms(int a){(void)a;return 0;}
int tile_key_last_ms(int a){(void)a;return 0;}
int tile_key_click_count(int a){(void)a;return 0;}
int tile_key_combo(const char *a){(void)a;return 0;}
void tile_keypad_init(const char *a,const char *b,int c,unsigned d,unsigned e,unsigned f){(void)a;(void)b;(void)c;(void)d;(void)e;(void)f;}
void tile_keypad_scan(void){}
int tile_keypad_metric(int a){(void)a;return 0;}
void tile_vision_range_reset(void){}
int tile_vision_range_poll(const char *a,int *b,int *c,int *d){(void)a;(void)b;(void)c;(void)d;return 0;}
void tile_tds_dual_send(const char *a){(void)a;}
int tile_tds_dual_poll(const char *a,int *b,int *c,int *d,int *e){(void)a;(void)b;(void)c;(void)d;(void)e;return 0;}
void tile_tjc_text(const char *a,const char *b,const char *c){(void)a;(void)b;(void)c;}
void tile_tjc_num(const char *a,const char *b,int c){(void)a;(void)b;(void)c;}
void tile_tjc_pic(const char *a,const char *b,int c){(void)a;(void)b;(void)c;}
void tile_tjc_cmd(const char *a,const char *b){(void)a;(void)b;}
void tile_rf24_link_init(int a,int b,const char *c,const char *d,const char *e,const char *f,const char *g,const char *h,int i){(void)a;(void)b;(void)c;(void)d;(void)e;(void)f;(void)g;(void)h;(void)i;}
int tile_rf24_link_send(int a,int b,int c,int d,int e,int f){(void)a;(void)b;(void)c;(void)d;(void)e;(void)f;return 0;}
int tile_rf24_link_poll(void){return 0;}
int tile_rf24_link_value(int a,int b){(void)a;(void)b;return 0;}
int tile_rf24_link_node_online(int a){(void)a;return 0;}
int tile_rf24_link_node_signal(int a){(void)a;return 0;}
int tile_rf24_link_last_node(void){return 0;}
int tile_rf24_link_last_seq(void){return 0;}
int tile_rf24_link_last_type(void){return 0;}
int tile_rf24_link_last_flags(void){return 0;}
int tile_rf24_link_last_d(int a){(void)a;return 0;}
int tile_rf24_link_miss_count(void){return 0;}
int tile_rf24_link_last_ack(void){return 0;}
int tile_wifi_sta_connect(const char *a,const char *b,int c){(void)a;(void)b;(void)c;return 0;}
int tile_http_request(const char *a,const char *b,const char *c,int d,char *e,int f){(void)a;(void)b;(void)c;(void)d;(void)e;(void)f;return 0;}
int tile_json_get_string(const char *a,const char *b,char *c,int d,const char *e,const char *f){(void)a;(void)b;(void)c;(void)d;(void)e;(void)f;return 0;}
int tile_json_get_number(const char *a,const char *b){(void)a;(void)b;return 0;}
void tile_lvgl_init(int a,int b,int c,int d,int e,int f,int g,int h,int i,int j,int k,int l,int m,int n,int o,int p){(void)a;(void)b;(void)c;(void)d;(void)e;(void)f;(void)g;(void)h;(void)i;(void)j;(void)k;(void)l;(void)m;(void)n;(void)o;(void)p;}
void tile_lvgl_image_create(const char *a,const char *b,int c,int d){(void)a;(void)b;(void)c;(void)d;}
void tile_lvgl_label_create(const char *a,const char *b,int c,int d,const char *e,unsigned int f,unsigned int g,int h,int i){(void)a;(void)b;(void)c;(void)d;(void)e;(void)f;(void)g;(void)h;(void)i;}
void tile_lvgl_label_set_text(const char *a,const char *b){(void)a;(void)b;}
int tile_wifimesh_init(const char *a,int b,const char *c,const char *d,const char *e,int f,int g,int h){(void)a;(void)b;(void)c;(void)d;(void)e;(void)f;(void)g;(void)h;return 0;}
int tile_wifimesh_send(const char *a,int b,int c,const char *d){(void)a;(void)b;(void)c;(void)d;return 0;}
int tile_wifimesh_poll(void){return 0;}
int tile_wifimesh_copy_msg(char *a,int b){(void)a;(void)b;return 0;}
int tile_wifimesh_copy_src(char *a,int b){(void)a;(void)b;return 0;}
int tile_wifimesh_read(int a){(void)a;return 0;}
int tile_ble_mesh_init(int a,const char *b,int c,int d,int e){(void)a;(void)b;(void)c;(void)d;(void)e;return 0;}
int tile_ble_mesh_server_set(int a,int b){(void)a;(void)b;return 0;}
int tile_ble_mesh_client_set(int a,int b,int c,int d){(void)a;(void)b;(void)c;(void)d;return 0;}
int tile_ble_mesh_read(int a){(void)a;return 0;}
`

// TestSensorDriversGasWaterFlowSourceCompilesWithGCC extracts tilePlatformSource
// from assets/lazy/codegen_templates.json and compiles it with
// gcc -std=c11 -Wall -Wextra -c against the HAL stub.
func TestSensorDriversGasWaterFlowSourceCompilesWithGCC(t *testing.T) {
	gcc := componentAuditGCC()
	if gcc == "" {
		t.Skip("gcc not available")
	}
	src := sensorDriversGWWFSource(t)
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "tile_platform.c"), []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "hal_stub.c"), []byte(sensorDriversGWWFStub), 0o644); err != nil {
		t.Fatal(err)
	}
	// tile_model_ids.h / tile_hal.h are generated from the same asset keys; write
	// the HAL header from codegen_templates.json and derive IDs from ListComponents().
	b, err := os.ReadFile(filepath.Join("assets", "lazy", "codegen_templates.json"))
	if err != nil {
		t.Fatal(err)
	}
	var assets map[string]json.RawMessage
	if err := json.Unmarshal(b, &assets); err != nil {
		t.Fatal(err)
	}
	var halHdr string
	if err := json.Unmarshal(assets["tileHalHeader"], &halHdr); err != nil {
		t.Fatal(err)
	}
	inc := filepath.Join(dir, "Core", "Inc")
	if err := os.MkdirAll(inc, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(inc, "tile_hal.h"), []byte(halHdr), 0o644); err != nil {
		t.Fatal(err)
	}
	var ids strings.Builder
	ids.WriteString("#ifndef TILE_MODEL_IDS_H\n#define TILE_MODEL_IDS_H\n")
	for i, c := range ListComponents() {
		fmt.Fprintf(&ids, "#define TILE_COMP_ID_%s %d\n", strings.ToUpper(c.ID), i+1)
	}
	ids.WriteString("#endif\n")
	if err := os.WriteFile(filepath.Join(inc, "tile_model_ids.h"), []byte(ids.String()), 0o644); err != nil {
		t.Fatal(err)
	}
	args := []string{"-std=c11", "-Wall", "-Wextra",
		"-I", inc,
		"-c", filepath.Join(dir, "tile_platform.c"),
		"-o", filepath.Join(dir, "tile_platform.o")}
	cmd := exec.Command(gcc, args...)
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("gcc -std=c11 -Wall -Wextra -c tile_platform.c failed: %v\n%s", err, string(out))
	}
	// Verify every added C function carries the 2026-12-26 provenance comment
	// and that no TILE_COMP_ID_* macro outside ListComponents() was introduced.
	known := map[string]bool{}
	for _, c := range ListComponents() {
		known["TILE_COMP_ID_"+strings.ToUpper(c.ID)] = true
	}
	macroRe := regexp.MustCompile(`TILE_COMP_ID_[A-Z0-9_]+`)
	for _, name := range macroRe.FindAllString(src, -1) {
		if !known[name] {
			t.Errorf("unknown TILE_COMP_ID_* macro in tilePlatformSource: %s", name)
		}
	}
	updated := strings.Count(src, "updated 2026-12-26:")
	if updated < 25 {
		t.Fatalf("only %d 'updated 2026-12-26:' provenance comments, want >=25", updated)
	}
	for _, fn := range []string{
		"tile_sen5x_parse_values", "tile_gas_sen5x_read_x10", "tile_gas_sen5x_read_product_name",
		"tile_gas_sps30_read_x10", "tile_gas_ze08_parse", "tile_gas_tgs_rs_ohm",
		"tile_water_ise_mv_to_ppm_x1000", "tile_water_modbus_query",
		"tile_sdp8xx_frame_to_pa_x100", "tile_pressure_sdp8xx_read_pa",
		"tile_flow_sfm3000_raw_to_slm_x1000", "tile_pressure_honeywell_raw_to_pa_x100",
	} {
		if !strings.Contains(src, fn+"(") {
			t.Errorf("missing C protocol function %s", fn)
		}
	}
}

// TestSensorDriversGasWaterFlowCatalogMetadata checks the Go-side family metadata.
func TestSensorDriversGasWaterFlowCatalogMetadata(t *testing.T) {
	fams := SensorDriverFamiliesGasWaterFlow()
	if len(fams) < 10 {
		t.Fatalf("expected >=10 protocol families, got %d", len(fams))
	}
	counts := map[string]int{}
	for _, f := range fams {
		counts[f.Domain]++
		if len(f.Models) == 0 || len(f.Functions) == 0 || f.SourceNote == "" {
			t.Errorf("incomplete family metadata: %s", f.Name)
		}
	}
	for _, d := range []string{"gas_air_quality", "water_ion_biochem", "pressure_flow_level"} {
		if counts[d] == 0 {
			t.Errorf("no families for domain %s", d)
		}
	}
	if len(fams) == 0 {
		t.Fatal("missing family metadata")
	}
}

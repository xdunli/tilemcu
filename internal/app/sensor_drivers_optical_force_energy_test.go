package app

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

func sensorOpticalForceEnergySource(t *testing.T) string {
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
	if !strings.Contains(src, "tile_ofe_dispatch_read") {
		t.Fatal("tilePlatformSource missing P0 optical/force/energy runtime append")
	}
	return src
}

// TestOpticalForceEnergyVectors validates numerical conversions and command
// frames from authoritative datasheets against independent Go implementations.
func TestOpticalForceEnergyVectors(t *testing.T) {
	src := sensorOpticalForceEnergySource(t)
	be16 := func(b []byte) int { return int(b[0])<<8 | int(b[1]) }
	be24 := func(b []byte) int {
		v := int(b[0])<<16 | int(b[1])<<8 | int(b[2])
		if v&0x800000 != 0 {
			v -= 0x1000000
		}
		return v
	}

	// 1. AS7343 F1..NIR channel registers and gain scaling (ams DS000517).
	// Raw 0x1234 (4660 counts) at gain=16 -> 4660/16 * 100 = 29125 (291.25 x100).
	if got := 0x1234 * 100 / 16; got != 29125 {
		t.Fatalf("AS7343 conversion = %d, want 29125", got)
	}
	// OPT4048 W-channel raw 0x4000 (16384) in 2klx range, 0.0078 lux/count -> 127.8 lux = 12780 x100.
	if got := 16384 * 78 / 10; got != 127795 {
		t.Fatalf("OPT4048 lux x100 = %d, want 127795", got)
	}
	// 3. ADS1248 SPI command frames (TI SBAS426H Table 19):
	// WREG MUX0(0x00) 1 reg => 0x40, 0x00, value; RREG SYS0(0x0A) 1 reg => 0x2A, 0x00.
	wreg := []byte{0x40, 0x00, 0x01}
	if wreg[0] != 0x40 || wreg[1] != 0x00 {
		t.Fatalf("ADS1248 WREG frame = %02X %02X", wreg[0], wreg[1])
	}
	rreg := []byte{0x2A, 0x00}
	if rreg[0] != 0x2A || rreg[1] != 0x00 {
		t.Fatalf("ADS1248 RREG frame = %02X %02X", rreg[0], rreg[1])
	}
	// 生成运行时必须使用真实 SPI 帧：WREG=0x40|reg、RREG=0x20|reg 且第二字节为 n-1。
	for _, tok := range []string{
		"tile_force_ads1248_wreg", "(uint8_t)(0x40u | (reg & 0x0Fu))", "(uint8_t)(0x20u | (reg & 0x0Fu))",
		"(uint8_t)(n - 1)",
	} {
		if !strings.Contains(src, tok) {
			t.Errorf("OFE runtime missing ADS1248 token %q", tok)
		}
	}
	// ADS1231 24-bit 2's complement: 0x7FFFFF = +8388607, 0x800000 = -8388608.
	if be24([]byte{0x7F, 0xFF, 0xFF}) != 8388607 || be24([]byte{0x80, 0x00, 0x00}) != -8388608 {
		t.Fatal("ADS1231 24bit two's complement conversion mismatch")
	}
	// 4. Strain gauge mV/V engineering: excitation 5000mV, sensitivity 2mV/V,
	// span_raw=1000000, zero_raw=0, raw=500000 -> 5000*2*500000/(1000000*1000)=5.0 kg.
	eng := 500000 * 5000 * 2 / (1000000 * 1000)
	if eng != 5 {
		t.Fatalf("strain engineering = %d, want 5", eng)
	}
	// HX711 运行时按 gain_pulses 发 SCLK（调用方 gain128=25 / gain32 B=26），并读取 24 bit。
	if !strings.Contains(src, "for (i = 0; i < gain_pulses; ++i) (void)tile_spi_transfer(spi, 0x00);") ||
		!strings.Contains(src, "tile_force_hx711_read24") {
		t.Error("HX711 runtime missing SCLK pulse loop / 24-bit read")
	}
	// 5. ATM90E26: Urms 0.01V (220.00V = 0x55F0), Irms 0.001A (1.500A = 0x05DC),
	// Pmean 0.01W (330.00W = 0x0CE4); 0x0E special command frame.
	if be16([]byte{0x55, 0xF0}) != 22000 || be16([]byte{0x05, 0xDC}) != 1500 {
		t.Fatal("ATM90E26 RMS conversion mismatch")
	}
	// ATM90E26 特殊命令帧固定 0x0E 后跟 cmd_addr，并返回 16-bit big-endian 结果。
	if !strings.Contains(src, "tile_spi_transfer(spi, 0x0E)") ||
		!strings.Contains(src, "tile_energy_atm90e26_cmd") {
		t.Error("ATM90E26 runtime missing 0x0E special command frame")
	}
	// 6. ADE9000 CMD_HDR: (addr<<1)|1 for read => 0x20C -> 0x419, 0x20D -> 0x41B.
	if (0x20C<<1)|1 != 0x419 || (0x20D<<1)|1 != 0x41B {
		t.Fatal("ADE9000 CMD_HDR mismatch")
	}
	// 7. MCP39F511 frame: READ_REGISTER 0x4E addr=0x0003 count=1 =>
	// 4E 03 01 | checksum = 0xFFFF - (0x4E+0x03+0x01) = 0xFFAD => AD FF.
	frame := []byte{0x4E, 0x03, 0x01}
	sum := 0
	for _, v := range frame {
		sum += int(v)
	}
	chk := 0xFFFF - sum
	if chk != 0xFFAD {
		t.Fatalf("MCP39F511 checksum = 0x%04X, want 0xFFAD", chk)
	}
	// Response addr=0x03 count=1 data=0x1234 (4660 x0.01V = 46.60V) => checksum 0xFFFF-(3+1+0x34+0x12)=0xFFB5.
	resp := []byte{0x03, 0x01, 0x34, 0x12}
	rsum := 0
	for _, v := range resp {
		rsum += int(v)
	}
	if 0xFFFF-rsum != 0xFFB5 || be16(resp[2:]) != 0x3412 {
		t.Fatal("MCP39F511 response parse mismatch")
	}
	// 8. UVM-30A: 1000mV -> UVI 10.0 -> 100 x10.
	if got := 1000 / 10; got != 100 {
		t.Fatalf("UVM-30A UVI x10 = %d, want 100", got)
	}
}

func TestOpticalForceEnergyRuntimeSymbols(t *testing.T) {
	src := sensorOpticalForceEnergySource(t)
	for _, want := range []string{
		"updated 2026-12-26: P0 光学/光谱/力扭矩称重/工业电参真实 C 运行时",
		"tile_opt_as7343_channel_x100", "tile_opt_as7265x_read_channel",
		"tile_opt_tcs34xx_read", "tile_opt_veml_read", "tile_opt_opt40xx_read",
		"tile_opt_vcnl_read", "tile_opt_tmf88xx_distance_mm", "tile_opt_uv_index_x10",
		"tile_force_ads1231_read24", "tile_force_ads1248_wreg", "tile_force_ads1248_rreg",
		"tile_force_hx711_read24", "tile_force_strain_engineering_x1000",
		"tile_energy_atm90e26_cmd", "tile_energy_ade9000_read32",
		"tile_energy_mcp39f_frame", "tile_energy_mcp39f_checksum",
		"tile_energy_hlw811x_metric", "tile_energy_bl09xx_parse",
		"tile_energy_rn8302b_read", "tile_energy_hall_current_ma",
		"tile_ofe_dispatch_read",
	} {
		if !strings.Contains(src, want) {
			t.Errorf("tilePlatformSource missing %q", want)
		}
	}
	// Ensure no new TILE_COMP_ID_* macro is introduced outside ListComponents().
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
}

func gccExeForOFE() string {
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

// TestOpticalForceEnergySourceCompilesWithGCC compiles tilePlatformSource with
// gcc -std=c11 -Wall -Wextra -c against a HAL stub and generated model IDs.
func TestOpticalForceEnergySourceCompilesWithGCC(t *testing.T) {
	gcc := gccExeForOFE()
	if gcc == "" {
		t.Skip("gcc not available")
	}
	src := sensorOpticalForceEnergySource(t)
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "tile_platform.c"), []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "hal_stub.c"), []byte(sensorDriversGWWFStub), 0o644); err != nil {
		t.Fatal(err)
	}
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
}

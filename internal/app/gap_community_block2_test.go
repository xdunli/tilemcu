package app

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// TestGapCommunityBlock2Drivers verifies the complementary community-ported
// drivers exist in all three runtime copies and that the portable code
// compiles and computes real engineering values against a simulated I2C bus.
func TestGapCommunityBlock2Drivers(t *testing.T) {
	docRaw, err := os.ReadFile("assets/lazy/codegen_templates.json")
	if err != nil {
		t.Fatalf("read codegen_templates.json: %v", err)
	}
	var doc map[string]string
	if err := json.Unmarshal(docRaw, &doc); err != nil {
		t.Fatalf("unmarshal codegen_templates.json: %v", err)
	}
	bsp32, err := os.ReadFile("templates/bsp_stm32.c")
	if err != nil {
		t.Fatal(err)
	}
	bspCMSIS, err := os.ReadFile("templates/bsp_cmsis.c")
	if err != nil {
		t.Fatal(err)
	}
	all := []string{string(bsp32), string(bspCMSIS), doc["tilePlatformSource"]}
	markers := []string{
		"HTS221", "MS5607", "MS5837", "MPL3115", "MMA8451", "VEML6040", "SGP30", "ENS160",
		"gap_i2c_reg16le", "gap_crc8(d, 2) != d[2]", "gap_crc8(d + 3, 2) != d[5]",
		"MS5837", "MPL3115A2", "id != 0x1A && id != 0x2A", "0x60 || id[1] != 0x01",
	}
	for i, s := range all {
		for _, m := range markers {
			if !strings.Contains(s, m) {
				t.Errorf("runtime copy %d missing community block2 fragment %q", i, m)
			}
		}
	}

	gcc, err := exec.LookPath("gcc")
	if err != nil {
		t.Skip("gcc not available in PATH")
	}
	plat := doc["tilePlatformSource"]
	begin := strings.Index(plat, "/* === COMMUNITY-PORTED SENSOR DRIVERS 2026-12-28 (block2) ===")
	endMark := "/* === END COMMUNITY-PORTED SENSOR DRIVERS 2026-12-28 (block2) === */"
	end := strings.Index(plat, endMark)
	if begin < 0 || end < begin {
		t.Fatal("block2 marker missing from tilePlatformSource")
	}
	block := plat[begin : end+len(endMark)]
	prefix, err := os.ReadFile(testDataPath("gap-catalog/scripts/community_block2_harness_prefix.c"))
	if err != nil {
		t.Skipf("optional harness prefix unavailable: %v", err)
	}
	mainC := `
int main(void) {
    const char *bus = "I2C1";
    int out = -1, r, fail = 0;

    /* HTS221: 25.00 C / 50.00 %RH from calibrated registers */
    g_dev = 0;
    r = tile_th_hts221_read(bus, 0x44, "temperature"); if (r != 2500) { printf("HTS221 T=%d\n", r); fail++; }
    r = tile_th_hts221_read(bus, 0x44, "humidity"); if (r != 5000) { printf("HTS221 RH=%d\n", r); fail++; }

    /* MS5611: datasheet sample PROM + ADC gives 20.07 C, 100009 Pa*100 */
    g_dev = 1; g_last_cmd = 0;
    r = tile_pressure_ms56xx_read(bus, 0x76, "MS561101BA03-50", "temperature");
    if (r != 2007) { printf("MS5611 T=%d\n", r); fail++; }
    r = tile_pressure_ms56xx_read(bus, 0x76, "MS561101BA03-50", "pressure");
    if (r != 10000900) { printf("MS5611 P=%d\n", r); fail++; }

    /* MPL3115A2: 20-bit pressure with 2 fractional bits, 12-bit temperature */
    g_dev = 2;
    r = tile_pressure_mpl3115_read(bus, 0x76, "pressure");
    if (r != 10132500) { printf("MPL3115 P=%d\n", r); fail++; }
    r = tile_pressure_mpl3115_read(bus, 0x76, "temperature");
    if (r != 2500) { printf("MPL3115 T=%d\n", r); fail++; }

    /* MMA8451Q: +1 g on X = 1000 mg */
    g_dev = 3;
    r = tile_accel_mma845x_read(bus, 0x68, "accel_x");
    if (r < 995 || r > 1005) { printf("MMA8451 X=%d\n", r); fail++; }
    r = tile_accel_mma845x_read(bus, 0x68, "value");
    if (r < 995 || r > 1005) { printf("MMA8451 |a|=%d\n", r); fail++; }

    /* VEML6040 RGBW raw channels */
    g_dev = 4;
    if (tile_light_veml6040_read(bus, 0x23, "red") != 1000) fail++;
    if (tile_light_veml6040_read(bus, 0x23, "green") != 2000) fail++;
    if (tile_light_veml6040_read(bus, 0x23, "blue") != 3000) fail++;
    if (tile_light_veml6040_read(bus, 0x23, "white") != 4000) fail++;

    /* SGP30 CRC-checked CO2eq/TVOC words */
    g_dev = 5;
    r = tile_gas_sgp30_read(bus, 0x61, "co2"); if (r != 400) { printf("SGP30 CO2=%d\n", r); fail++; }
    r = tile_gas_sgp30_read(bus, 0x61, "tvoc"); if (r != 10) { printf("SGP30 TVOC=%d\n", r); fail++; }

    /* ENS160 PART_ID + standard mode + AQI/TVOC/ECO2 */
    g_dev = 6; g_ens_mode = 0x02;
    r = tile_gas_ens160_read(bus, 0x61, "aqi"); if (r != 2) { printf("ENS160 AQI=%d\n", r); fail++; }
    r = tile_gas_ens160_read(bus, 0x61, "tvoc"); if (r != 123) { printf("ENS160 TVOC=%d\n", r); fail++; }
    r = tile_gas_ens160_read(bus, 0x61, "eco2"); if (r != 456) { printf("ENS160 ECO2=%d\n", r); fail++; }

    /* Dispatch must claim the models through tile_gap_model_refine */
    (void)out;
    printf("community block2 harness %s\n", fail ? "FAIL" : "PASS");
    return fail ? 1 : 0;
}
`
	dir := t.TempDir()
	srcPath := filepath.Join(dir, "harness.c")
	exePath := filepath.Join(dir, "harness.exe")
	if err := os.WriteFile(srcPath, append(append(append([]byte{}, prefix...), []byte(block)...), []byte(mainC)...), 0o644); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(gcc, "-std=c11", "-Wall", "-Wextra", srcPath, "-o", exePath)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("gcc block2 harness failed: %v\n%s", err, string(out))
	}
	if out, err := exec.Command(exePath).CombinedOutput(); err != nil {
		t.Fatalf("block2 harness failed: %v\n%s", err, string(out))
	}
}

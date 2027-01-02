package app

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// TestGapCommunityBlock4Drivers verifies the block4 community-ported drivers
// exist in all three runtime copies and compile/run against a simulated I2C bus.
func TestGapCommunityBlock4Drivers(t *testing.T) {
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
		"COMMUNITY-PORTED SENSOR DRIVERS 2026-12-28 (block4)",
		"2026-12-28 block4:",
		"LTR-308", "LTR-F216A", "APDS-9306", "AGS02MA", "TMAG5273", "BMM150",
		"light_ltrf216a_read", "gas_ags02ma_read", "mag_tmag5273_read", "mag_bmm150_read",
	}
	for i, s := range all {
		for _, m := range markers {
			if !strings.Contains(s, m) {
				t.Errorf("runtime copy %d missing community block4 fragment %q", i, m)
			}
		}
	}

	gcc, err := exec.LookPath("gcc")
	if err != nil {
		t.Skip("gcc not available in PATH")
	}
	plat := doc["tilePlatformSource"]
	begin := strings.Index(plat, "/* === COMMUNITY-PORTED SENSOR DRIVERS 2026-12-28 (block4) ===")
	endMark := "/* === END COMMUNITY-PORTED SENSOR DRIVERS 2026-12-28 (block4) === */"
	end := strings.Index(plat, endMark)
	if begin < 0 || end < begin {
		t.Fatal("block4 marker missing from tilePlatformSource")
	}
	block := plat[begin : end+len(endMark)]
	prefix, err := os.ReadFile(testDataPath("gap-catalog/scripts/community_block4_harness_prefix.c"))
	if err != nil {
		t.Skipf("optional harness prefix unavailable: %v", err)
	}
	mainC := `
int main(void) {
    const char *bus = "I2C1";
    int r, fail = 0;
    g_dev = 0;
    r = tile_light_ltrf216a_read(bus, 0x23, "LTR-308ALS-01", "lux"); if (r != 20000) { printf("LTR308 lux=%d\n", r); fail++; }
    g_dev = 1;
    r = tile_light_ltrf216a_read(bus, 0x23, "LTR-F216A", "lux"); if (r != 15000) { printf("LTRF216A lux=%d\n", r); fail++; }
    g_dev = 2;
    r = tile_light_ltrf216a_read(bus, 0x23, "APDS-9306-065", "lux"); if (r != 14685) { printf("APDS9306-065 lux=%d\n", r); fail++; }
    g_dev = 3;
    r = tile_gas_ags02ma_read(bus, 0x61, "tvoc"); if (r != 400) { printf("AGS02MA tvoc=%d\n", r); fail++; }
    g_dev = 4;
    r = tile_mag_tmag5273_read(bus, 0, "TMAG5273A1QDBVR", "x"); if (r != 100) { printf("TMAG A1 x=%d\n", r); fail++; }
    r = tile_mag_tmag5273_read(bus, 0, "TMAG5273A1QDBVR", "y"); if (r != -200) { printf("TMAG A1 y=%d\n", r); fail++; }
    r = tile_mag_tmag5273_read(bus, 0, "TMAG5273A1QDBVR", "z"); if (r != 300) { printf("TMAG A1 z=%d\n", r); fail++; }
    r = tile_mag_tmag5273_read(bus, 0, "TMAG5273A1QDBVR", "temp"); if (r != 2500) { printf("TMAG A1 temp=%d\n", r); fail++; }
    r = tile_mag_tmag5273_read(bus, 0, "TMAG5273A1QDBVR", "ut"); if (r != 12200) { printf("TMAG A1 ut=%d\n", r); fail++; }
    r = tile_mag_tmag5273_read(bus, 0, "TMAG5273A1QDBVR", "angle"); if (r != 1800) { printf("TMAG A1 angle=%d\n", r); fail++; }
    r = tile_mag_tmag5273_read(bus, 0, "TMAG5273A1QDBVR", "magnitude"); if (r != 85) { printf("TMAG A1 mag=%d\n", r); fail++; }
    g_dev = 5;
    r = tile_mag_tmag5273_read(bus, 0, "TMAG5273A2QDBVR", "ut"); if (r != 40600) { printf("TMAG A2 ut=%d\n", r); fail++; }
    g_dev = 6;
    r = tile_mag_bmm150_read(bus, 0x1E, "x"); if (r != 0) { printf("BMM150 x=%d\n", r); fail++; }
    r = tile_mag_bmm150_read(bus, 0x1E, "z"); if (r != 0) { printf("BMM150 z=%d\n", r); fail++; }
    printf("community block4 harness %s\n", fail ? "FAIL" : "PASS");
    return fail ? 1 : 0;
}
`
	dir := t.TempDir()
	srcPath := filepath.Join(dir, "harness.c")
	exePath := filepath.Join(dir, "harness.exe")
	src := append([]byte{}, prefix...)
	src = append(src, []byte(block)...)
	src = append(src, []byte(mainC)...)
	if err := os.WriteFile(srcPath, src, 0o644); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(gcc, "-std=c11", "-Wall", "-Wextra", srcPath, "-o", exePath)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("gcc block4 harness failed: %v\n%s", err, string(out))
	}
	if out, err := exec.Command(exePath).CombinedOutput(); err != nil {
		t.Fatalf("block4 harness failed: %v\n%s", err, string(out))
	}
}

package app

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestP0BSPParity guards the protocol-level P0 fixes: raw multi-byte I2C
// primitives, gap dispatch in STM32 and CMSIS BSPs, CH32V hardware hooks, and
// the T7 active-chip runtime on real hardware BSPs (not only tilePlatform).
func TestP0BSPParity(t *testing.T) {
	files := map[string]string{}
	for key, path := range map[string]string{
		"templates/bsp_stm32.c": "templates/bsp_stm32.c",
		"templates/bsp_cmsis.c": "templates/bsp_cmsis.c",
		"arch_ch32v.go":         filepath.Join("internal", "codegen", "arch_ch32v.go"),
	} {
		b, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("read %s: %v", path, err)
		}
		files[key] = string(b)
	}
	common := []string{
		"bsp_i2c_write_raw",
		"bsp_i2c_read_bytes",
		"bsp_i2c_read_reg_bytes",
		"BSP-GAP-SENSOR-DRIVER-CORE",
		"BSP-T7-ACTIVE-CHIP-RUNTIME",
		"bsp_t7_active_chip_init",
		"bsp_t7_active_chip_read",
		"bsp_t7_active_chip_write",
	}
	for _, p := range []string{"templates/bsp_stm32.c", "templates/bsp_cmsis.c"} {
		for _, tok := range common {
			if !strings.Contains(files[p], tok) {
				t.Errorf("%s missing %q", p, tok)
			}
		}
	}
	// CMSIS BSP must actually wire gap families into init/read and must not
	// leave them falling through to the ADC1 default fallback.
	if !strings.Contains(files["templates/bsp_cmsis.c"], "bsp_gap_dispatch_init(driver_id)") ||
		!strings.Contains(files["templates/bsp_cmsis.c"], "return bsp_gap_dispatch_read(driver_id, md, ch)") {
		t.Error("bsp_cmsis.c does not dispatch gap families to the gap driver core")
	}
	if !strings.Contains(files["templates/bsp_cmsis.c"], "bsp_hw_i2c_read_reg_bytes") ||
		!strings.Contains(files["templates/bsp_cmsis.c"], "bsp_hw_i2c_write_raw") {
		t.Error("bsp_cmsis.c missing raw I2C weak hooks")
	}
	// CH32V real hardware hooks must implement the raw multi-byte I2C calls.
	for _, tok := range []string{
		"int bsp_hw_i2c_read_bytes(",
		"int bsp_hw_i2c_read_reg_bytes(",
		"void bsp_hw_i2c_write_raw(",
	} {
		if !strings.Contains(files["arch_ch32v.go"], tok) {
			t.Errorf("arch_ch32v.go missing %q", tok)
		}
	}
}

// TestP0S17ImageSensorStaysHonest ensures s17 does not advertise readable
// image acquisition when the BSP only returns a placeholder zero.
func TestP0S17ImageSensorStaysHonest(t *testing.T) {
	b, err := os.ReadFile("assets/lazy/gap_sensors.json")
	if err != nil {
		t.Fatalf("read gap_sensors.json: %v", err)
	}
	var rows []struct {
		ID           string `json:"ID"`
		CanRead      bool   `json:"CanRead"`
		CanInit      bool   `json:"CanInit"`
		ReadChannels string `json:"ReadChannels"`
	}
	if err := json.Unmarshal(b, &rows); err != nil {
		t.Fatalf("parse gap_sensors.json: %v", err)
	}
	found := false
	for _, r := range rows {
		if r.ID != "gap_parts_s17" {
			continue
		}
		found = true
		if r.CanRead || r.CanInit || strings.TrimSpace(r.ReadChannels) != "" {
			t.Errorf("gap_parts_s17 must be honest placeholder: CanRead=%v CanInit=%v ReadChannels=%q", r.CanRead, r.CanInit, r.ReadChannels)
		}
	}
	if !found {
		t.Fatal("gap_parts_s17 missing from gap_sensors.json")
	}
}

// TestP0GapSensorCatalogExplicitTable guards the final P0 sensor-coverage fix:
// every model in the 32 gap sensor families is present in an explicit catalog
// table, so unmatched models return honest 0 instead of a family-level guess.
func TestP0GapSensorCatalogExplicitTable(t *testing.T) {
	b, err := os.ReadFile("assets/lazy/gap_sensors.json")
	if err != nil {
		t.Fatalf("read gap_sensors.json: %v", err)
	}
	var rows []struct {
		Models string `json:"Models"`
	}
	if err := json.Unmarshal(b, &rows); err != nil {
		t.Fatalf("parse gap_sensors.json: %v", err)
	}
	seen := map[string]bool{}
	for _, r := range rows {
		for _, m := range strings.Split(r.Models, " / ") {
			m = strings.TrimSpace(m)
			if m != "" {
				seen[m] = true
			}
		}
	}
	if len(seen) < 1500 {
		t.Fatalf("gap_sensors models=%d, want >=1500", len(seen))
	}
	for _, path := range []string{"templates/bsp_stm32.c", "templates/bsp_cmsis.c"} {
		src, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("read %s: %v", path, err)
		}
		text := string(src)
		if !strings.Contains(text, "bsp_gap_catalog_known(md)") {
			t.Errorf("%s: bsp_gap_model_refine does not consult explicit catalog table", path)
		}
		for m := range seen {
			if !strings.Contains(text, "\""+m+"\"") {
				t.Errorf("%s: explicit catalog table missing model %q", path, m)
				break
			}
		}
	}
	plat, err := os.ReadFile("assets/lazy/codegen_templates.json")
	if err != nil {
		t.Fatalf("read codegen_templates.json: %v", err)
	}
	if !strings.Contains(string(plat), "tile_gap_catalog_known(md)") {
		t.Error("tilePlatformSource missing tile_gap_catalog_known")
	}
	// Broad families must not silently reroute to a neighbour family driver.
	for _, bad := range []string{"tile_gap_1wire_read(ch)", "tile_imu_read_x100(ch)", "tile_gap_als_lux(", "tile_opt_vcnl_read(", "tile_energy_hall_current_ma("} {
		base := funcBody(string(plat), "static int tile_gap_family_base(int driver_id")
		if strings.Contains(base, bad) {
			t.Errorf("tile_gap_family_base still contains broad approximation %q", bad)
		}
	}
}

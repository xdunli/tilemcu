package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// writeFullTilePlatformForTest replaces a generated project's pruned
// tile_platform.c with the full runtime template for tests that intentionally
// exercise every gap family's internal static dispatch helpers.
func writeFullTilePlatformForTest(t *testing.T, genDir string) {
	t.Helper()
	full := lazyChunkString(lazyAssetKindCodegenTemplates, "tilePlatformSource")
	if err := os.WriteFile(filepath.Join(genDir, "Core", "Src", "tile_platform.c"), []byte(full), 0o644); err != nil {
		t.Fatal(err)
	}
}

func addComponentInitBlock(p *Project, component, model, pin string) {
	main := p.Main()
	b := p.AddBlock(main, "component.init", 0, 0)
	if b == nil {
		return
	}
	b.Params["component"] = component
	b.Params["model"] = model
	b.Params["pin"] = pin
	applyComponentInitDefaults(b, component)
}

func TestDFPCMSISBSPPrunedForProject(t *testing.T) {
	// GD32F103C8T6 is exported through the vendor DFP path, which used to emit
	// the complete bsp_cmsis.c template for every project. A single-sensor
	// project must not carry the gap/T7 driver catalog.
	p := NewProject("dfp-prune-dht", "GD32F103C8T6")
	p.Settings.TargetPlatform = "makefile"
	addComponentInitBlock(p, "dht", "DHT11", "PA0")
	gp := GenerateProjectForTarget(p)
	if !gp.RealSDK {
		t.Fatalf("expected real DFP SDK, warnings=%v", gp.Warnings)
	}
	bsp := generatedFileContent(gp, "Core/Src/bsp_cmsis.c")
	if bsp == "" {
		t.Fatal("DFP export missing Core/Src/bsp_cmsis.c")
	}
	if len(bsp) >= len(bspCMSISSource)/2 {
		t.Fatalf("DFP bsp_cmsis.c was not pruned: before=%d after=%d", len(bspCMSISSource), len(bsp))
	}
	if !cBracesOutsideLiteralsBalanced(bsp) {
		t.Fatal("pruned DFP bsp_cmsis.c has unbalanced braces")
	}
	for _, want := range []string{"void bsp_component_init_model(", "int bsp_component_read_model(", "void bsp_component_write_model("} {
		if !strings.Contains(bsp, want) {
			t.Fatalf("pruned DFP bsp_cmsis.c missing %q", want)
		}
	}
	for _, unwanted := range []string{"bsp_gap_sensor_", "bsp_t7_active_chip_", "bsp_gap_catalog_models", "case BSP_COMP_ID_T7_EEPROM:"} {
		if strings.Contains(bsp, unwanted) {
			t.Fatalf("pruned DFP bsp_cmsis.c still contains unused driver/catalog %q", unwanted)
		}
	}

	// A gap-family component keeps the gap implementation (and matching catalog)
	// while still dropping T7 drivers.
	gapProj := NewProject("dfp-prune-gap", "GD32F103C8T6")
	gapProj.Settings.TargetPlatform = "makefile"
	addComponentInitBlock(gapProj, "gap_parts_s25", "NTC", "PA0")
	gapBSP := generatedFileContent(GenerateProjectForTarget(gapProj), "Core/Src/bsp_cmsis.c")
	if !strings.Contains(gapBSP, "bsp_gap_sensor_read") || !strings.Contains(gapBSP, "bsp_gap_catalog_models") {
		t.Fatal("DFP gap component project must keep gap sensor implementation and catalog")
	}
	if strings.Contains(gapBSP, "bsp_t7_active_chip_") {
		t.Fatal("DFP gap component project should not keep unused T7 drivers")
	}

	// A T7 component keeps only the T7 implementation.
	t7Proj := NewProject("dfp-prune-t7", "GD32F103C8T6")
	t7Proj.Settings.TargetPlatform = "makefile"
	addComponentInitBlock(t7Proj, "t7_eeprom", "AT24C02", "PB6,PB7")
	t7BSP := generatedFileContent(GenerateProjectForTarget(t7Proj), "Core/Src/bsp_cmsis.c")
	if !strings.Contains(t7BSP, "bsp_t7_active_chip_init(") {
		t.Fatal("DFP T7 component project must keep T7 active-chip implementation")
	}
	if strings.Contains(t7BSP, "bsp_gap_sensor_") || strings.Contains(t7BSP, "bsp_gap_catalog_models") {
		t.Fatal("DFP T7 component project should not keep unused gap drivers/catalog")
	}
}

func TestArchGCCBSPSoftPrunedForProject(t *testing.T) {
	full := renameArchPortableSymbols(bspRiscvSoftSource)
	if len(renameArchPortableSymbols(bspRiscvSoftSource)) < 4096 {
		t.Fatal("missing bsp_riscv_soft.c template asset")
	}
	p := NewProject("arch-prune-dht", "CH32V203C8T6")
	p.Settings.TargetPlatform = "mounriver"
	addComponentInitBlock(p, "dht", "DHT11", "PA0")
	gp := GenerateProjectForTarget(p)
	bsp := generatedFileContent(gp, "Core/Src/bsp_soft.c")
	if bsp == "" {
		t.Fatal("arch GCC export missing Core/Src/bsp_soft.c")
	}
	if len(bsp) >= len(full)/2 {
		t.Fatalf("bsp_soft.c was not pruned: before=%d after=%d", len(full), len(bsp))
	}
	if !cBracesOutsideLiteralsBalanced(bsp) {
		t.Fatal("pruned bsp_soft.c has unbalanced braces")
	}
	for _, unwanted := range []string{"bsp_lvgl_init", "bsp_scope_capture", "bsp_wifimesh_init", "bsp_car_init"} {
		if strings.Contains(bsp, unwanted) {
			t.Fatalf("pruned bsp_soft.c still contains unused software layer %q", unwanted)
		}
	}
	if !strings.Contains(bsp, "void bsp_wave_tick_hook(void)") {
		t.Fatal("pruned bsp_soft.c dropped tick hook still called by bsp_arch.c")
	}
}

func findGeneratedBySuffix(gp *GeneratedProject, suffix string) string {
	if gp == nil {
		return ""
	}
	for _, f := range gp.Files {
		if strings.HasSuffix(strings.ReplaceAll(f.Path, "\\", "/"), suffix) {
			return f.Content
		}
	}
	return ""
}

func TestESP8266ArduinoBSPComponentsPruned(t *testing.T) {
	p := NewProject("esp-prune-dht", "ESP8266EX")
	p.Settings.TargetPlatform = "arduino"
	addComponentInitBlock(p, "dht", "DHT11", "GPIO2")
	gp := GenerateProjectForTarget(p)
	bsp := findGeneratedBySuffix(gp, "/bsp_components.c")
	if bsp == "" {
		t.Fatal("ESP8266 Arduino export missing bsp_components.c")
	}
	if len(bsp) >= len(bspCMSISSource)/2 {
		t.Fatalf("ESP8266 Arduino bsp_components.c was not pruned: before=%d after=%d", len(bspCMSISSource), len(bsp))
	}
	if !cBracesOutsideLiteralsBalanced(bsp) {
		t.Fatal("pruned ESP8266 bsp_components.c has unbalanced braces")
	}
	for _, unwanted := range []string{"case BSP_COMP_ID_IMU:", "bsp_t7_active_chip_", "bsp_gap_catalog_models"} {
		if strings.Contains(bsp, unwanted) {
			t.Fatalf("pruned ESP8266 bsp_components.c still contains unused driver %q", unwanted)
		}
	}
}

func TestESPIDFBSPComponentsPruned(t *testing.T) {
	p := NewProject("esp-idf-prune-dht", "ESP32-S3")
	p.Settings.TargetPlatform = "makefile"
	addComponentInitBlock(p, "dht", "DHT11", "GPIO4")
	gp := GenerateProjectForTarget(p)
	bsp := findGeneratedBySuffix(gp, "Core/Src/bsp_components.c")
	if bsp == "" {
		// ESP-IDF uses esp-idf target naming; keep a clear failure listing files.
		var paths []string
		for _, f := range gp.Files {
			paths = append(paths, f.Path)
		}
		t.Fatalf("ESP-IDF export missing Core/Src/bsp_components.c; files=%v", paths)
	}
	if len(bsp) >= len(bspCMSISSource)/2 {
		t.Fatalf("ESP-IDF bsp_components.c was not pruned: before=%d after=%d", len(bspCMSISSource), len(bsp))
	}
	if !cBracesOutsideLiteralsBalanced(bsp) {
		t.Fatal("pruned ESP-IDF bsp_components.c has unbalanced braces")
	}
	for _, unwanted := range []string{"case BSP_COMP_ID_IMU:", "bsp_t7_active_chip_", "bsp_gap_catalog_models"} {
		if strings.Contains(bsp, unwanted) {
			t.Fatalf("pruned ESP-IDF bsp_components.c still contains unused driver %q", unwanted)
		}
	}
	hooks := findGeneratedBySuffix(gp, "Core/Src/esp_idf_bsp_hooks.c")
	if hooks == "" || !strings.Contains(hooks, "bsp_hw_gpio_present") || !strings.Contains(hooks, "bsp_hw_spi_transfer") {
		t.Fatal("ESP-IDF export missing hardware hook implementations")
	}
	port := findGeneratedBySuffix(gp, "Core/Src/esp_idf_port.c")
	if strings.Contains(port, "void bsp_platform_init(void)") && strings.Contains(bsp, "void bsp_platform_init(void)") {
		t.Fatal("ESP-IDF bsp_components.c duplicates esp_idf_port.c platform init")
	}
}

func TestTilePlatformPrunedForProject(t *testing.T) {
	full := lazyChunkString(lazyAssetKindCodegenTemplates, "tilePlatformSource")
	if full == "" {
		t.Fatal("missing tilePlatformSource template asset")
	}

	p := NewProject("tile-prune-dht", "STM32F103C8T6")
	addComponentInitBlock(p, "dht", "DHT11", "PA0")
	plat := generatedFileContent(GenerateProject(p), "Core/Src/tile_platform.c")
	if plat == "" {
		t.Fatal("generated project missing Core/Src/tile_platform.c")
	}
	if len(plat) >= len(full)/2 {
		t.Fatalf("tile_platform.c was not pruned: before=%d after=%d", len(full), len(plat))
	}
	if !cBracesOutsideLiteralsBalanced(plat) {
		t.Fatal("pruned tile_platform.c has unbalanced braces")
	}
	for _, want := range []string{"case TILE_COMP_ID_DHT:", "void tile_component_init_model(", "int tile_component_read_model(", "void tile_component_write_model("} {
		if !strings.Contains(plat, want) {
			t.Fatalf("pruned tile_platform.c missing %q", want)
		}
	}
	for _, unwanted := range []string{"case TILE_COMP_ID_IMU:", "tile_gap_sensor_", "tile_t7_active_chip_", "tile_gap_catalog_models"} {
		if strings.Contains(plat, unwanted) {
			t.Fatalf("pruned tile_platform.c still contains unused driver/catalog %q", unwanted)
		}
	}

	gapProj := NewProject("tile-prune-gap", "STM32F103C8T6")
	addComponentInitBlock(gapProj, "gap_parts_s25", "NTC", "PA0")
	gapPlat := generatedFileContent(GenerateProject(gapProj), "Core/Src/tile_platform.c")
	if !strings.Contains(gapPlat, "tile_gap_sensor_read") || !strings.Contains(gapPlat, "tile_gap_catalog_models") {
		t.Fatal("tile_platform.c gap component project must keep gap sensor implementation and catalog")
	}
	if strings.Contains(gapPlat, "tile_t7_active_chip_") {
		t.Fatal("tile_platform.c gap component project should not keep unused T7 drivers")
	}

	t7Proj := NewProject("tile-prune-t7", "STM32F103C8T6")
	addComponentInitBlock(t7Proj, "t7_eeprom", "AT24C02", "PB6,PB7")
	t7Plat := generatedFileContent(GenerateProject(t7Proj), "Core/Src/tile_platform.c")
	if !strings.Contains(t7Plat, "tile_t7_active_chip_init(") {
		t.Fatal("tile_platform.c T7 component project must keep T7 active-chip implementation")
	}
	if strings.Contains(t7Plat, "tile_gap_sensor_") || strings.Contains(t7Plat, "tile_gap_catalog_models") {
		t.Fatal("tile_platform.c T7 component project should not keep unused gap drivers/catalog")
	}

	// Explicit TILE_COMP_ID_* references in custom C code keep only that arm.
	withIMU := NewProject("tile-prune-custom", "STM32F103C8T6")
	withIMU.ExtraSources = map[string]string{
		"Core/Src/user_extra.c": "void f(void) { (void)tile_component_read_model(TILE_COMP_ID_IMU, \"\", \"\"); }",
	}
	imuPlat := generatedFileContent(GenerateProject(withIMU), "Core/Src/tile_platform.c")
	if !strings.Contains(imuPlat, "case TILE_COMP_ID_IMU:") || strings.Contains(imuPlat, "case TILE_COMP_ID_DHT:") {
		t.Fatal("custom TILE_COMP_ID_IMU reference should keep only IMU arm in tile_platform.c")
	}
}

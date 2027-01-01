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

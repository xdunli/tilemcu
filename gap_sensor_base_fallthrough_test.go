package main

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
)

// TestP0GapCatalogFallsThroughToHonestFamilyBase guards a regression where
// bsp_gap_model_refine() returned "handled, value 0" for every catalog model
// that did not match a model-specific branch. Because every gap catalog model
// is in the explicit table, that swallowed all valid family bases (SHT4x/AHT/
// HDC/SHT3x/TMP/LM75 temperature-humidity sensors, GPIO switch families, ADC
// divider families), so those sensors silently read 0. Catalog models that do
// not match a per-model branch must return "not handled" (0) from refine so
// bsp_gap_family_base() can apply its honest per-family policy: real driver
// for valid families, explicit unsupported 0 for mixed/broad families.
func TestP0GapCatalogFallsThroughToHonestFamilyBase(t *testing.T) {
	sources := map[string]string{
		"templates/bsp_stm32.c": "",
		"templates/bsp_cmsis.c": "",
	}
	for p := range sources {
		b, err := os.ReadFile(p)
		if err != nil {
			t.Fatalf("read %s: %v", p, err)
		}
		sources[p] = string(b)
	}
	raw, err := os.ReadFile("assets/lazy/codegen_templates.json")
	if err != nil {
		t.Fatalf("read codegen_templates.json: %v", err)
	}
	var doc map[string]string
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatalf("parse codegen_templates.json: %v", err)
	}
	plat := doc["tilePlatformSource"]
	if plat == "" {
		t.Fatal("tilePlatformSource missing")
	}

	for p, text := range sources {
		refine := funcBody(text, "static int bsp_gap_model_refine(")
		if refine == "" {
			t.Fatalf("%s: bsp_gap_model_refine body not found", p)
		}
		if strings.Contains(refine, "if (bsp_gap_catalog_known(md)) { *out = 0; return 1; }") {
			t.Errorf("%s: catalog-known guard still shadows family bases by returning handled/0", p)
		}
		if !strings.Contains(refine, "(void)bsp_gap_catalog_known(md);") {
			t.Errorf("%s: refine should return not-handled for unmatched catalog models so family base runs", p)
		}
		base := funcBody(text, "static int bsp_gap_family_base(")
		for _, want := range []string{
			"BSP_COMP_ID_GAP_PARTS_S1:  return bsp_th_i2c_read_x100",
			"BSP_COMP_ID_GAP_PARTS_S12: return bsp_gap_switch",
			"BSP_COMP_ID_GAP_PARTS_S25: return bsp_gap_soil_weather",
			"BSP_COMP_ID_GAP_PARTS_S26: return bsp_gap_ntc",
			"BSP_COMP_ID_GAP_OPTICAL_SPECTRUM: return bsp_i2c_gap_unsupported",
		} {
			if !strings.Contains(base, want) {
				t.Errorf("%s: honest family base missing %q", p, want)
			}
		}
		read := funcBody(text, "static int bsp_gap_sensor_read(")
		if !strings.Contains(read, "if (bsp_gap_model_refine(md, ch, &out)) return out;") ||
			!strings.Contains(read, "return bsp_gap_family_base(driver_id, md, ch);") {
			t.Errorf("%s: bsp_gap_sensor_read must fall through from refine to family base", p)
		}
		th := funcBody(text, "static int bsp_th_i2c_read_x100(")
		if !strings.Contains(th, "model_addr") || !strings.Contains(th, "addr == 0x44 && model_addr != 0 && model_addr != 0x44") {
			t.Errorf("%s: temp/humidity helper must override the family generic 0x44 address with per-model addresses (AHT=0x38/HDC1080=0x40/TMP117=0x48)", p)
		}
	}

	tref := funcBody(plat, "static int tile_gap_model_refine(")
	if tref == "" {
		t.Fatal("tile_gap_model_refine body not found")
	}
	if strings.Contains(tref, "if (tile_gap_catalog_known(md)) { *out = 0; return 1; }") {
		t.Error("tilePlatformSource: catalog-known guard still shadows family bases")
	}
	if !strings.Contains(tref, "(void)tile_gap_catalog_known(md);") {
		t.Error("tilePlatformSource: refine should return not-handled for unmatched catalog models")
	}
	tbase := funcBody(plat, "static int tile_gap_family_base(")
	for _, want := range []string{
		"TILE_COMP_ID_GAP_PARTS_S1:  return tile_th_i2c_read_x100",
		"TILE_COMP_ID_GAP_PARTS_S12: return tile_gap_switch",
		"TILE_COMP_ID_GAP_PARTS_S25: return tile_gap_soil_weather",
		"TILE_COMP_ID_GAP_PARTS_S26: return tile_gap_ntc",
		"TILE_COMP_ID_GAP_OPTICAL_SPECTRUM: return tile_i2c_gap_unsupported",
	} {
		if !strings.Contains(tbase, want) {
			t.Errorf("tilePlatformSource: honest family base missing %q", want)
		}
	}
	tth := funcBody(plat, "static int tile_th_i2c_read_x100(")
	if !strings.Contains(tth, "model_addr") || !strings.Contains(tth, "addr == 0x44 && model_addr != 0 && model_addr != 0x44") {
		t.Error("tilePlatformSource: temp/humidity helper must override the generic 0x44 address per model")
	}
}
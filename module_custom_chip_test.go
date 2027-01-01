//go:build !js

package main

import (
	"strings"
	"testing"
)

// findGapModuleWithoutChip returns a gap SPI module whose catalog Chip is empty
// (a pure module / isolated power / display type with no public chip info).
func findGapModuleWithoutChip(t *testing.T) ModuleSpec {
	t.Helper()
	for _, m := range ListModules() {
		if m.Profile == "gap_spi" && m.Interface == "SPI" && strings.TrimSpace(m.Chip) == "" {
			return m
		}
	}
	t.Skip("no gap_spi module with empty Chip in catalog")
	return ModuleSpec{}
}

// findModuleWithCatalogChipFreq returns a non-LoRa SPI/g24 module that already
// carries both a catalog Chip and Frequency, for the fallback assertion.
func findModuleWithCatalogChipFreq(t *testing.T) ModuleSpec {
	t.Helper()
	for _, m := range ListModules() {
		if strings.TrimSpace(m.Chip) == "" || strings.TrimSpace(m.Frequency) == "" {
			continue
		}
		if m.Interface != "SPI" || m.Profile == "none" {
			continue
		}
		if m.Category == "lora" || m.Category == "lora_uart" || m.Category == "lorawan" {
			continue
		}
		return m
	}
	t.Skip("no SPI module with catalog Chip+Frequency in catalog")
	return ModuleSpec{}
}

// TestModuleInitHasCustomChipParams asserts the module.init block definition
// carries the two optional user-override text params.
func TestModuleInitHasCustomChipParams(t *testing.T) {
	def := BlockDefByType("module.init")
	if def == nil {
		t.Fatal("module.init block def missing")
	}
	byKey := map[string]ParamDef{}
	for _, pd := range def.Params {
		byKey[pd.Key] = pd
	}
	for _, key := range []string{"chip_model", "work_freq"} {
		pd, ok := byKey[key]
		if !ok {
			t.Fatalf("module.init missing ParamDef %q", key)
		}
		if pd.Kind != "text" {
			t.Errorf("%s Kind = %q, want text", key, pd.Kind)
		}
		if pd.Default != "" {
			t.Errorf("%s Default = %q, want empty (must not overwrite catalog silently)", key, pd.Default)
		}
		if strings.TrimSpace(pd.Label) == "" {
			t.Errorf("%s has empty Label", key)
		}
		if strings.TrimSpace(pd.Placeholder) == "" {
			t.Errorf("%s has empty Placeholder", key)
		}
	}
}

// TestModuleCustomChipOverrideGeneratesAndCompiles builds a project around a
// gap module with empty catalog Chip, fills chip_model/work_freq, and verifies
// the generated code comment carries the user values and the project compiles
// with real gcc.
func TestModuleCustomChipOverrideGeneratesAndCompiles(t *testing.T) {
	spec := findGapModuleWithoutChip(t)
	const wantChip = "SX1262"
	const wantFreq = "868MHz"
	p := NewProject("custom_chip", "STM32F103C8T6")
	r := p.Main()
	b := p.AddBlock(r, "module.init", 0, 0)
	if b == nil {
		t.Fatal("AddBlock(module.init) nil")
	}
	b.Params["module"] = spec.Name
	b.Params["spi"] = "SPI1"
	b.Params["cs"] = "PA4"
	b.Params["irq"] = "PB0"
	b.Params["rst_n"] = "PB1"
	b.Params["busy"] = "-"
	b.Params["sck"] = "PA5"
	b.Params["mosi"] = "PA7"
	b.Params["miso"] = "PA6"
	b.Params["chip_model"] = wantChip
	b.Params["work_freq"] = wantFreq

	gp := GenerateProject(p)
	dir, byPath := writeGeneratedFiles(t, gp)
	mainSrc := byPath["Core/Src/main.c"]
	if mainSrc == "" {
		t.Fatalf("no main.c generated")
	}
	if !strings.Contains(mainSrc, wantChip) {
		t.Fatalf("generated main.c missing user chip_model %q:\n%s", wantChip, mainSrc)
	}
	if !strings.Contains(mainSrc, wantFreq) {
		t.Fatalf("generated main.c missing user work_freq %q:\n%s", wantFreq, mainSrc)
	}
	if !strings.Contains(mainSrc, "芯片: "+wantChip) || !strings.Contains(mainSrc, "频段: "+wantFreq) {
		t.Fatalf("generated main.c missing formatted chip/freq comment:\n%s", mainSrc)
	}
	compileGeneratedWithGCC(t, dir, byPath, false)
}

// TestModuleCustomChipFallbackToCatalog asserts that leaving chip_model/work_freq
// empty falls back to the catalog values (when present) in the generated comment.
func TestModuleCustomChipFallbackToCatalog(t *testing.T) {
	spec := findModuleWithCatalogChipFreq(t)
	p := NewProject("catalog_fallback", "STM32F103C8T6")
	r := p.Main()
	b := p.AddBlock(r, "module.init", 0, 0)
	if b == nil {
		t.Fatal("AddBlock(module.init) nil")
	}
	b.Params["module"] = spec.Name
	b.Params["spi"] = "SPI1"
	b.Params["cs"] = "PA4"
	b.Params["irq"] = "PB0"
	b.Params["rst_n"] = "PB1"
	b.Params["busy"] = "-"
	b.Params["sck"] = "PA5"
	b.Params["mosi"] = "PA7"
	b.Params["miso"] = "PA6"
	// Intentionally leave chip_model / work_freq empty.
	delete(b.Params, "chip_model")
	delete(b.Params, "work_freq")

	gp := GenerateProject(p)
	byPath := map[string]string{}
	for _, f := range gp.Files {
		byPath[f.Path] = f.Content
	}
	mainSrc := byPath["Core/Src/main.c"]
	if mainSrc == "" {
		t.Fatalf("no main.c generated")
	}
	if !strings.Contains(mainSrc, "芯片: "+spec.Chip) {
		t.Fatalf("fallback comment missing catalog chip %q:\n%s", spec.Chip, mainSrc)
	}
	if !strings.Contains(mainSrc, "频段: "+spec.Frequency) {
		t.Fatalf("fallback comment missing catalog frequency %q:\n%s", spec.Frequency, mainSrc)
	}
}

// TestModuleCustomChipDisplayFallback verifies the display helper shows
// "自定义（可填）" for empty catalog chip/frequency instead of a blank.
func TestModuleCustomChipDisplayFallback(t *testing.T) {
	m := ModuleSpec{Name: "blank", Chip: "", Frequency: ""}
	if got := moduleChipForDisplay(nil, &m); got != "自定义（可填）" {
		t.Errorf("moduleChipForDisplay(empty) = %q", got)
	}
	if got := moduleFreqForDisplay(nil, &m); got != "自定义（可填）" {
		t.Errorf("moduleFreqForDisplay(empty) = %q", got)
	}
	// User override wins over the catalog.
	b := &Block{Params: map[string]string{"chip_model": "EC800M", "work_freq": "2.4GHz"}}
	m2 := ModuleSpec{Name: "x", Chip: "catalogchip", Frequency: "catalogfreq"}
	if got := moduleChipForDisplay(b, &m2); got != "EC800M" {
		t.Errorf("moduleChipForDisplay override = %q, want EC800M", got)
	}
	if got := moduleFreqForDisplay(b, &m2); got != "2.4GHz" {
		t.Errorf("moduleFreqForDisplay override = %q, want 2.4GHz", got)
	}
}

// TestParseModuleFreqMHz covers the free-form frequency parser used to feed
// LoraConfig's freq_mhz argument.
func TestParseModuleFreqMHz(t *testing.T) {
	cases := map[string]float64{
		"868MHz":       868,
		"433":          433,
		"2.4GHz":       2400,
		"2400-2500MHz": 2400,
		"868/915MHz":   868,
		"470.5 MHz":    470.5,
		"2.4G":         2400,
		"":             0,
		"not-a-number": 0,
	}
	for in, want := range cases {
		if got := parseModuleFreqMHz(in); got != want {
			t.Errorf("parseModuleFreqMHz(%q) = %v, want %v", in, got, want)
		}
	}
}

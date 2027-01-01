package app

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestGapBatch2CatalogAndWiring verifies the second batch is real catalog data,
// not just appended names: counts, uniqueness, default buses, component lookup,
// BSP/portable runtime wiring, and generated C that compiles with host gcc.
func TestGapBatch2CatalogAndWiring(t *testing.T) {
	var sensors []struct {
		ID, Interface, DefaultBus, DefaultPin, Models string
		CanInit, CanRead                              bool
	}
	raw, err := os.ReadFile(filepath.Join("assets", "lazy", "gap_sensors_v2.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, &sensors); err != nil {
		t.Fatal(err)
	}
	if len(sensors) != 5 {
		t.Fatalf("gap_sensors_v2 families = %d, want 5", len(sensors))
	}
	modelSeen := map[string]bool{}
	for _, s := range sensors {
		c := ComponentByID(s.ID)
		if c == nil {
			t.Fatalf("ComponentByID(%q) = nil", s.ID)
		}
		if !s.CanInit || !s.CanRead {
			t.Errorf("%s must support init+read", s.ID)
		}
		if s.DefaultBus == "" || s.DefaultPin == "" {
			t.Errorf("%s missing default bus/pin", s.ID)
		}
		first := strings.FieldsFunc(strings.TrimSpace(s.Interface), func(r rune) bool { return r == ' ' || r == '·' || r == '/' || r == '-' || r == '(' })[0]
		switch s.ID {
		case "gap2_s_ntc", "gap2_s_ptc", "gap2_s_photo", "gap2_s_hall_analog":
			if first != "ADC" {
				t.Errorf("%s interface first token = %q, want ADC", s.ID, first)
			}
			if s.DefaultBus != "ADC1" {
				t.Errorf("%s DefaultBus=%q, want ADC1", s.ID, s.DefaultBus)
			}
		case "gap2_s_hall":
			if first != "GPIO" {
				t.Errorf("%s interface first token = %q, want GPIO", s.ID, first)
			}
			if s.DefaultBus != "GPIO" {
				t.Errorf("%s DefaultBus=%q, want GPIO", s.ID, s.DefaultBus)
			}
			if strings.Contains(s.Models, "DRV5053") {
				t.Errorf("linear Hall DRV5053 must not be in GPIO hall-switch family: %s", s.ID)
			}
		}
		for _, m := range strings.Split(s.Models, " / ") {
			m = strings.TrimSpace(m)
			if m == "" {
				continue
			}
			if modelSeen[strings.ToLower(m)] {
				t.Errorf("duplicate batch2 sensor model %q", m)
			}
			modelSeen[strings.ToLower(m)] = true
		}
	}
	if len(modelSeen) != 500 {
		t.Errorf("batch2 sensor models = %d, want 500", len(modelSeen))
	}

	var mods []struct{ Name string }
	raw, err = os.ReadFile(filepath.Join("assets", "lazy", "gap_modules_v2.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, &mods); err != nil {
		t.Fatal(err)
	}
	if len(mods) != 500 {
		t.Fatalf("gap_modules_v2 = %d, want 500", len(mods))
	}
	seenMod := map[string]bool{}
	for _, m := range mods {
		k := strings.ToLower(strings.TrimSpace(m.Name))
		if k == "" || seenMod[k] || ModuleByName(m.Name) == nil {
			t.Errorf("batch2 module %q missing from moduleDB or duplicated", m.Name)
		}
		seenMod[k] = true
	}

	parts := ListParts()
	if len(parts) < 7500+9000 {
		t.Fatalf("ListParts = %d, want >= 16500 (first+second batch)", len(parts))
	}

	// Both the STM32/CMSIS BSPs and portable tile_platform runtime must route
	// all four new families; otherwise generated projects would fall into the
	// legacy GPIO fallback or miss the driver ID in switch statements.
	for _, p := range []string{"templates/bsp_stm32.c", "templates/bsp_cmsis.c"} {
		b, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		for _, want := range []string{"GAP2_S_NTC", "GAP2_S_PTC", "GAP2_S_PHOTO", "GAP2_S_HALL", "GAP2_S_HALL_ANALOG"} {
			if !strings.Contains(string(b), want) {
				t.Errorf("%s missing %s", p, want)
			}
		}
	}
	tplRaw, err := os.ReadFile(filepath.Join("assets", "lazy", "codegen_templates.json"))
	if err != nil {
		t.Fatal(err)
	}
	var tpl map[string]string
	if err := json.Unmarshal(tplRaw, &tpl); err != nil {
		t.Fatal(err)
	}
	plat := tpl["tilePlatformSource"]
	for _, want := range []string{"TILE_COMP_ID_GAP2_S_NTC", "TILE_COMP_ID_GAP2_S_PTC", "TILE_COMP_ID_GAP2_S_PHOTO", "TILE_COMP_ID_GAP2_S_HALL", "TILE_COMP_ID_GAP2_S_HALL_ANALOG"} {
		if !strings.Contains(plat, want) {
			t.Errorf("tilePlatformSource missing %s", want)
		}
	}
	// The linear-Hall family must read the ADC like the other analog families,
	// not the GPIO switch path used by the hall-switch family.
	if !strings.Contains(plat, "case TILE_COMP_ID_GAP2_S_HALL_ANALOG: return tile_adc_read(") {
		t.Error("tilePlatformSource linear-Hall family is not wired to tile_adc_read")
	}

	// Pure component.init/read project compiles with host gcc.
	p := NewProject("gap_batch2_smoke", "STM32F103C8T6")
	r := p.Main()
	for i, s := range sensors {
		init := p.AddBlock(r, "component.init", float32(i*40), 0)
		if init == nil {
			t.Fatalf("AddBlock component.init failed for %s", s.ID)
		}
		init.Params["component"] = s.ID
		init.Params["model"] = strings.Split(s.Models, " / ")[0]
		applyComponentInitDefaults(init, s.ID)
		rd := p.AddBlock(r, "component.read", float32(i*40), 120)
		if rd == nil {
			t.Fatalf("AddBlock component.read failed for %s", s.ID)
		}
		rd.Params["component"] = s.ID
		rd.Params["model"] = strings.Split(s.Models, " / ")[0]
		rd.Params["channel"] = "value"
		rd.Params["variable"] = "gap2_val_" + s.ID
	}
	compileGeneratedHost(t, GenerateProject(p))
}

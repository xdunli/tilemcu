package main

import (
	"fmt"
	"strings"
	"testing"
)

func TestOLEDPaletteAndBlocksShareOrange(t *testing.T) {
	for _, pal := range []palette{darkPalette(), lightPalette()} {
		initDef := BlockDefByType("oled.init")
		if initDef == nil {
			t.Fatal("oled.init definition missing")
		}
		initCol := blockColorForBlock(nil, initDef, pal)
		showCol := blockColorForBlock(nil, BlockDefByType("oled.show"), pal)
		cardCol := paletteAccent("oled.init", "", "component:执行器与显示", pal)
		genericCol := paletteAccent("component.init", "oled", "component:执行器与显示", pal)
		headerCol := categoryColor("family:oled", pal)
		peripheralCol := categoryColor(CatPeripheral, pal)

		if initCol != showCol {
			t.Fatalf("OLED init/show colours differ: %v vs %v", initCol, showCol)
		}
		if initCol != cardCol || initCol != genericCol || initCol != headerCol {
			t.Fatalf("OLED palette/block colours diverged: block=%v card=%v generic=%v header=%v", initCol, cardCol, genericCol, headerCol)
		}
		if initCol == peripheralCol {
			t.Fatalf("OLED block still uses generic peripheral blue: %v", initCol)
		}
		// Palette card colour must not change when dragged into a canvas block.
		if got := blockColorForBlock(&Block{Type: "oled.init"}, initDef, pal); got != cardCol {
			t.Fatalf("dragged OLED block colour %v != card colour %v", got, cardCol)
		}
		// Model-specific OLED shortcut blocks (part.oled.*) must stay orange too.
		for _, def := range ModelBlocksForFamily("oled") {
			if !isOLEDModelTextAliasDef(def) {
				continue
			}
			if got := blockColorForBlock(nil, def, pal); got != initCol {
				t.Fatalf("OLED model block %s colour %v != OLED colour %v", def.Type, got, initCol)
			}
		}
	}
}

func TestComponentFamiliesGetDistinctConsistentColors(t *testing.T) {
	components := ListComponents()
	if len(components) < 40 {
		t.Fatalf("expected a rich component catalog, got %d", len(components))
	}
	readDef := BlockDefByType("component.read")
	if readDef == nil {
		t.Fatal("component.read definition missing")
	}
	for _, pal := range []palette{darkPalette(), lightPalette()} {
		seen := map[string]string{}
		unique := map[string]bool{}
		for _, cs := range components {
			col := componentFamilyColor(cs.ID, pal)
			key := fmt.Sprintf("%v", col)
			unique[key] = true
			if prev, ok := seen[key]; ok {
				// Some collisions are acceptable across 90+ families, but
				// neighbouring families in the palette must not collide.
				_ = prev
			}
			seen[key] = cs.ID
			// Init / read / write blocks for the same component instance must
			// all share the family's colour.
			inst := &Block{Type: "component.init", Params: map[string]string{"component": cs.ID}}
			if got := blockColorForBlock(inst, readDef, pal); got != col {
				t.Fatalf("component %s block colour %v != family colour %v", cs.ID, got, col)
			}
			if got := paletteAccent("component.init", cs.ID, "component:"+cs.Group, pal); got != col {
				t.Fatalf("component %s palette card colour %v != family colour %v", cs.ID, got, col)
			}
		}
		if len(unique) < 32 {
			t.Fatalf("expected at least 32 distinct component family colours, got %d", len(unique))
		}
		// Adjacent families (rendered next to each other in the palette) must
		// be visually distinguishable.
		for i := 1; i < len(components); i++ {
			a := componentFamilyColor(components[i-1].ID, pal)
			b := componentFamilyColor(components[i].ID, pal)
			if a == b {
				t.Fatalf("adjacent component families %s and %s share colour %v", components[i-1].ID, components[i].ID, a)
			}
		}
	}
}

func TestPeripheralBlockGroupsHaveMoreColors(t *testing.T) {
	types := []string{"gpio.write", "pwm.output", "adc.read", "uart.write", "i2c.read", "spi.transfer", "relay.on", "stepper.move", "fuzzy_pid.step", "flow.delay"}
	for _, pal := range []palette{darkPalette(), lightPalette()} {
		unique := map[string]bool{}
		for _, typ := range types {
			def := BlockDefByType(typ)
			if def == nil {
				// Some blocks may be named differently in newer catalogs; the
				// remaining groups still prove multi-colour coverage.
				continue
			}
			col := blockColorForBlock(nil, def, pal)
			if col == categoryColor(CatPeripheral, pal) && typ != "gpio.write" {
				t.Fatalf("%s still uses generic peripheral blue %v", typ, col)
			}
			unique[fmt.Sprintf("%v", col)] = true
		}
		if len(unique) < 6 {
			t.Fatalf("expected peripheral blocks to span at least 6 colours, got %d", len(unique))
		}
	}
}

func TestModuleFamilyColorsConsistent(t *testing.T) {
	for _, pal := range []palette{darkPalette(), lightPalette()} {
		initDef := BlockDefByType("module.init")
		readDef := BlockDefByType("module.recv")
		var lora ModuleSpec
		found := false
		for _, m := range ListModules() {
			if strings.Contains(strings.ToLower(m.Category), "lora") && m.Category != "lorawan" {
				lora = m
				found = true
				break
			}
		}
		if !found {
			t.Fatal("no LoRa module found in catalog")
		}
		expected := moduleFamilyColor("lora", pal)
		for _, def := range []*BlockDef{initDef, readDef} {
			if def == nil {
				continue
			}
			inst := &Block{Type: def.Type, Params: map[string]string{"module": lora.Name}}
			if got := blockColorForBlock(inst, def, pal); got != expected {
				t.Fatalf("module %s block colour %v != LoRa family colour %v", def.Type, got, expected)
			}
		}
		if got := paletteAccent("module.init", lora.Name, "module:lora", pal); got != expected {
			t.Fatalf("module palette card colour %v != LoRa family colour %v", got, expected)
		}
		if got := categoryColor("module:lora", pal); got != expected {
			t.Fatalf("LoRa module category colour %v != %v", got, expected)
		}
		if expected == moduleFamilyColor("g24", pal) || expected == moduleFamilyColor("rf433", pal) || expected == moduleFamilyColor("uwb", pal) {
			t.Fatal("wireless module families should not share one colour")
		}
	}
}

func TestLegacyCategoryColorsStillResolve(t *testing.T) {
	pal := darkPalette()
	if got := categoryColor("component:传感器", pal); got == pal.Accent {
		t.Fatalf("legacy sensor group colour fell back to accent")
	}
	if got := categoryColor("家庭不存在的分类", pal); got != pal.Accent {
		t.Fatalf("unknown category should fall back to accent, got %v", got)
	}
}

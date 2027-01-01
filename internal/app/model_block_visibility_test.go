package app

import (
	"strings"
	"testing"
)

func TestBlockedAndCatalogOnlyModuleModelsExposeNoPaletteBlocks(t *testing.T) {
	hidden := []string{"E32-433T33S", "Far-R1L_433", "CH340G"}
	for _, name := range hidden {
		m := ModuleByName(name)
		if m == nil {
			t.Fatalf("module %q not found", name)
		}
		if got := ModelBlocksForModule(name); len(got) != 0 {
			t.Fatalf("module %q exposes %d empty/blocked palette blocks, want 0", name, len(got))
		}
		// Existing projects may still contain this model's saved block type;
		// it must stay resolvable in the hidden legacy index for codegen.
		initType := "model." + strings.ToLower(m.Slug) + ".init"
		def := modelBlockByType(initType)
		if def == nil || !def.Hidden {
			t.Fatalf("module %q legacy block %q should remain indexed as hidden, got %#v", name, initType, def)
		}
	}
}

func TestWorkingModuleModelsStillExposePaletteBlocks(t *testing.T) {
	for _, name := range []string{"Ra-01", "ESP-01S", "E22-400T22S", "HC-05"} {
		if got := ModelBlocksForModule(name); len(got) == 0 {
			t.Fatalf("module %q should expose working model blocks, got 0", name)
		}
	}
}

package app

import (
	"fmt"
	"strings"
	"testing"
)

func TestForkLightBatch1DriversCompile(t *testing.T) {
	models := []string{
		"BH1721FVC-TR", "BH1730FVC-TR", "VEML6031X00", "APDS-9253-001",
	}
	p := NewProject("fork_light_batch1", "STM32F103C8T6")
	r := p.Main()
	for i, model := range models {
		init := p.AddBlock(r, "component.init", float32(i*40), 0)
		if init == nil {
			t.Fatalf("AddBlock component.init failed for %s", model)
		}
		init.Params["component"] = "gap_parts_s9"
		init.Params["model"] = model
		applyComponentInitDefaults(init, "gap_parts_s9")
		rd := p.AddBlock(r, "component.read", float32(i*40), 120)
		if rd == nil {
			t.Fatalf("AddBlock component.read failed for %s", model)
		}
		rd.Params["component"] = "gap_parts_s9"
		rd.Params["model"] = model
		rd.Params["channel"] = "lux"
		rd.Params["variable"] = fmt.Sprintf("fork_light1_%d", i)
	}
	gp := GenerateProject(p)
	mainC := generatedFileContent(gp, "Core/Src/main.c")
	plat := generatedFileContent(gp, "Core/Src/tile_platform.c")
	if mainC == "" || plat == "" {
		t.Fatal("generated project missing main.c or tile_platform.c")
	}
	for _, fn := range []string{
		"tile_light_bh1721_read", "tile_light_bh1730_read",
		"tile_light_veml6031_read", "tile_light_apds9253_read",
	} {
		if !strings.Contains(plat, "static int "+fn+"(") {
			t.Errorf("tile_platform.c missing helper %s", fn)
		}
	}
	for _, tok := range []string{
		`tile_gap_has(md, "BH1721")`, `tile_gap_has(md, "BH1730")`,
		`tile_gap_has(md, "VEML6031")`, `tile_gap_has(md, "APDS-9253")`,
	} {
		if !strings.Contains(plat, tok) {
			t.Errorf("tile_platform.c missing light dispatch token %s", tok)
		}
	}
	dir, byPath := writeGeneratedFiles(t, gp)
	compileGeneratedWithGCC(t, dir, byPath, false)
}

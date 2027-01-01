package app

import (
	"fmt"
	"strings"
	"testing"
)

func TestForkMagBatch1DriversCompile(t *testing.T) {
	models := []string{
		"MT6701CT-ACD", "MT6701CT-ACD-R", "MT6701CT-AKD-R", "MT6701CT-STD-R", "AS5601-ASOM",
	}
	p := NewProject("fork_mag_batch1", "STM32F103C8T6")
	r := p.Main()
	for i, model := range models {
		init := p.AddBlock(r, "component.init", float32(i*40), 0)
		if init == nil {
			t.Fatalf("AddBlock component.init failed for %s", model)
		}
		init.Params["component"] = "gap_parts_s11"
		init.Params["model"] = model
		applyComponentInitDefaults(init, "gap_parts_s11")
		rd := p.AddBlock(r, "component.read", float32(i*40), 120)
		if rd == nil {
			t.Fatalf("AddBlock component.read failed for %s", model)
		}
		rd.Params["component"] = "gap_parts_s11"
		rd.Params["model"] = model
		rd.Params["channel"] = "value"
		rd.Params["variable"] = fmt.Sprintf("fork_mag1_%d", i)
	}
	gp := GenerateProject(p)
	mainC := generatedFileContent(gp, "Core/Src/main.c")
	plat := generatedFileContent(gp, "Core/Src/tile_platform.c")
	if mainC == "" || plat == "" {
		t.Fatal("generated project missing main.c or tile_platform.c")
	}
	for _, fn := range []string{"tile_mag_mt6701_read", "tile_mag_as5600_read"} {
		if !strings.Contains(plat, "static int "+fn+"(") {
			t.Errorf("tile_platform.c missing helper %s", fn)
		}
	}
	for _, tok := range []string{
		`tile_gap_has(md, "MT6701")`, `tile_gap_has(md, "AS5601")`,
	} {
		if !strings.Contains(plat, tok) {
			t.Errorf("tile_platform.c missing mag angle dispatch token %s", tok)
		}
	}
	dir, byPath := writeGeneratedFiles(t, gp)
	compileGeneratedWithGCC(t, dir, byPath, false)
}

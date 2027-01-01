package app

import (
	"strings"
	"testing"
)

func TestForkTempBatch1DriversCompile(t *testing.T) {
	model := "LMT85LP"
	p := NewProject("fork_temp_batch1", "STM32F103C8T6")
	r := p.Main()
	init := p.AddBlock(r, "component.init", 0, 0)
	if init == nil {
		t.Fatalf("AddBlock component.init failed")
	}
	init.Params["component"] = "gap_parts_s6"
	init.Params["model"] = model
	applyComponentInitDefaults(init, "gap_parts_s6")
	rd := p.AddBlock(r, "component.read", 0, 120)
	if rd == nil {
		t.Fatalf("AddBlock component.read failed")
	}
	rd.Params["component"] = "gap_parts_s6"
	rd.Params["model"] = model
	rd.Params["channel"] = "temperature"
	rd.Params["variable"] = "fork_temp1_t"
	gp := GenerateProject(p)
	plat := generatedFileContent(gp, "Core/Src/tile_platform.c")
	if plat == "" {
		t.Fatal("generated tile_platform.c missing")
	}
	if !strings.Contains(plat, `tile_gap_has(md, "LMT85")`) {
		t.Errorf("tile_platform.c missing LMT85 dispatch")
	}
	dir, byPath := writeGeneratedFiles(t, gp)
	compileGeneratedWithGCC(t, dir, byPath, false)
}

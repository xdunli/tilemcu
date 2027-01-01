package app

import (
	"strings"
	"testing"
)

func TestForkMagBatch3DriversCompile(t *testing.T) {
	model := "HSCDTD008A"
	p := NewProject("fork_mag_batch3", "STM32F103C8T6")
	r := p.Main()
	init := p.AddBlock(r, "component.init", 0, 0)
	if init == nil {
		t.Fatalf("AddBlock component.init failed")
	}
	init.Params["component"] = "gap_parts_s32"
	init.Params["model"] = model
	applyComponentInitDefaults(init, "gap_parts_s32")
	rd := p.AddBlock(r, "component.read", 0, 120)
	if rd == nil {
		t.Fatalf("AddBlock component.read failed")
	}
	rd.Params["component"] = "gap_parts_s32"
	rd.Params["model"] = model
	rd.Params["channel"] = "x"
	rd.Params["variable"] = "fork_mag3_x"
	gp := GenerateProject(p)
	plat := generatedFileContent(gp, "Core/Src/tile_platform.c")
	if plat == "" {
		t.Fatal("generated tile_platform.c missing")
	}
	for _, need := range []string{
		"static int tile_mag_hscdtd008a_read(",
		`tile_gap_has(md, "HSCDTD008A")`,
	} {
		if !strings.Contains(plat, need) {
			t.Errorf("tile_platform.c missing %s", need)
		}
	}
	dir, byPath := writeGeneratedFiles(t, gp)
	compileGeneratedWithGCC(t, dir, byPath, false)
}

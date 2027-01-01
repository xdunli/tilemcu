package app

import (
	"fmt"
	"strings"
	"testing"
)

func TestCommunityBlock7ICM426xxDriversCompile(t *testing.T) {
	models := []string{
		"ICM-42688P-HXY", "ICM-42688-P(TOKMAS)", "ICM-42631",
		"ICM-42607-C", "ICM-42607-P", "ICM-42670-P", "ICM-42670-L",
	}
	p := NewProject("community_block7_icm", "STM32F103C8T6")
	r := p.Main()
	for i, model := range models {
		init := p.AddBlock(r, "component.init", float32(i*40), 0)
		if init == nil {
			t.Fatalf("AddBlock component.init failed for %s", model)
		}
		init.Params["component"] = "gap_parts_s10"
		init.Params["model"] = model
		applyComponentInitDefaults(init, "gap_parts_s10")
		rd := p.AddBlock(r, "component.read", float32(i*40), 120)
		if rd == nil {
			t.Fatalf("AddBlock component.read failed for %s", model)
		}
		rd.Params["component"] = "gap_parts_s10"
		rd.Params["model"] = model
		rd.Params["channel"] = "ax"
		rd.Params["variable"] = fmt.Sprintf("icm_%d", i)
	}
	gp := GenerateProject(p)
	plat := generatedFileContent(gp, "Core/Src/tile_platform.c")
	if plat == "" {
		t.Fatal("generated project missing tile_platform.c")
	}
	if !strings.Contains(plat, "static int tile_imu_icm426xx_read_raw(") {
		t.Error("tile_platform.c missing tile_imu_icm426xx_read_raw")
	}
	for _, tok := range []string{
		`tile_gap_has(md, "ICM-42688")`, `tile_gap_has(md, "ICM42688")`,
		`tile_gap_has(md, "ICM-42631")`, `tile_gap_has(md, "ICM-42607")`,
		`tile_gap_has(md, "ICM-42670")`,
	} {
		if !strings.Contains(plat, tok) {
			t.Errorf("tile_platform.c missing ICM dispatch token %s", tok)
		}
	}
	dir, byPath := writeGeneratedFiles(t, gp)
	compileGeneratedWithGCC(t, dir, byPath, false)
}

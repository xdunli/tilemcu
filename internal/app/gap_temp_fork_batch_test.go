package app

import (
	"fmt"
	"strings"
	"testing"
)

func TestForkTempBatchDriversCompile(t *testing.T) {
	models := []string{
		"M601B", "MTS4B-OW", "MTS4Z", "T117B", "T117B-OW",
		"GX103", "GXT310D0", "LM73CIMKX-0/NOPB",
		"TMP432BDGSR", "TMP461AIRUNR-S", "TMP236A4DBZR", "TC1046VNBTR",
		"DS28EA00U+T&R", "SGM452TMS8G/TR", "NST175H-QSPR", "GX21M15U",
	}
	p := NewProject("fork_temp_batch", "STM32F103C8T6")
	r := p.Main()
	for i, model := range models {
		init := p.AddBlock(r, "component.init", float32(i*40), 0)
		if init == nil {
			t.Fatalf("AddBlock component.init failed for %s", model)
		}
		init.Params["component"] = "gap_parts_s6"
		init.Params["model"] = model
		applyComponentInitDefaults(init, "gap_parts_s6")
		rd := p.AddBlock(r, "component.read", float32(i*40), 120)
		if rd == nil {
			t.Fatalf("AddBlock component.read failed for %s", model)
		}
		rd.Params["component"] = "gap_parts_s6"
		rd.Params["model"] = model
		rd.Params["channel"] = "temperature"
		rd.Params["variable"] = fmt.Sprintf("fork_temp_%d", i)
	}
	gp := GenerateProject(p)
	mainC := generatedFileContent(gp, "Core/Src/main.c")
	plat := generatedFileContent(gp, "Core/Src/tile_platform.c")
	if mainC == "" || plat == "" {
		t.Fatal("generated project missing main.c or tile_platform.c")
	}
	for _, fn := range []string{
		"tile_temp_ow_mys_x100", "tile_temp_mts4_i2c_x100", "tile_temp_gx103_x100",
		"tile_temp_gxt310_x100", "tile_temp_lm73_x100", "tile_temp_ti_remote_x100",
	} {
		if !strings.Contains(plat, "static int "+fn+"(") {
			t.Errorf("tile_platform.c missing helper %s", fn)
		}
	}
	for _, tok := range []string{
		`tile_gap_has(md, "M601")`, `tile_gap_has(md, "MTS4")`, `tile_gap_has(md, "T117")`,
		`tile_gap_has(md, "GX103")`, `tile_gap_has(md, "GXT310")`, `tile_gap_has(md, "LM73")`,
		`tile_gap_has(md, "TMP432")`, `tile_gap_has(md, "TMP236")`, `tile_gap_has(md, "TC1046")`,
		`tile_gap_has(md, "DS28EA00")`, `tile_gap_has(md, "SGM452")`, `tile_gap_has(md, "GX21M15")`,
	} {
		if !strings.Contains(plat, tok) {
			t.Errorf("tile_platform.c missing model dispatch token %s", tok)
		}
	}
	seen := strings.Count(mainC, "tile_component_read_model(")
	if seen < len(models) {
		t.Errorf("main.c read_model calls = %d, want >= %d", seen, len(models))
	}
	dir, byPath := writeGeneratedFiles(t, gp)
	compileGeneratedWithGCC(t, dir, byPath, false)
}

func TestForkLightBatchDriversCompile(t *testing.T) {
	models := []string{
		"LTR-303ALS-01", "LTR-329ALS-01", "LTR-507ALS-01", "LTR-553ALS-01",
		"BH1715FVC-TR", "BH1751FVI-TR",
	}
	p := NewProject("fork_light_batch", "STM32F103C8T6")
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
		rd.Params["channel"] = "light"
		rd.Params["variable"] = fmt.Sprintf("fork_light_%d", i)
	}
	gp := GenerateProject(p)
	mainC := generatedFileContent(gp, "Core/Src/main.c")
	plat := generatedFileContent(gp, "Core/Src/tile_platform.c")
	if mainC == "" || plat == "" {
		t.Fatal("generated project missing main.c or tile_platform.c")
	}
	if !strings.Contains(plat, "static int tile_light_ltr30x_read_lux(") {
		t.Error("tile_platform.c missing tile_light_ltr30x_read_lux")
	}
	for _, tok := range []string{
		`tile_gap_has(md, "LTR-303")`, `tile_gap_has(md, "LTR-553")`,
		`tile_gap_has(md, "BH1715")`, `tile_gap_has(md, "BH1751")`,
	} {
		if !strings.Contains(plat, tok) {
			t.Errorf("tile_platform.c missing light dispatch token %s", tok)
		}
	}
	if strings.Count(mainC, "tile_component_read_model(") < len(models) {
		t.Errorf("main.c read_model calls < %d", len(models))
	}
	dir, byPath := writeGeneratedFiles(t, gp)
	compileGeneratedWithGCC(t, dir, byPath, false)
}

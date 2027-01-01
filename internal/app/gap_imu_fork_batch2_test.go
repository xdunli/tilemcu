package app

import (
	"fmt"
	"strings"
	"testing"
)

func TestForkImuBatch2DriversCompile(t *testing.T) {
	models := []string{
		"LIS2HH12TR", "IIS2DLPCTR",
		"KX134-1211",
		"MXC6655XA", "MXC4005XC",
		"BMA253", "BMA253-HXY",
	}
	p := NewProject("fork_imu_batch2", "STM32F103C8T6")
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
		rd.Params["channel"] = "value"
		rd.Params["variable"] = fmt.Sprintf("fork_imu2_%d", i)
	}
	gp := GenerateProject(p)
	mainC := generatedFileContent(gp, "Core/Src/main.c")
	plat := generatedFileContent(gp, "Core/Src/tile_platform.c")
	if mainC == "" || plat == "" {
		t.Fatal("generated project missing main.c or tile_platform.c")
	}
	for _, fn := range []string{
		"tile_imu_lis2hh12_read_raw", "tile_imu_kx134_read_raw",
		"tile_imu_memsic_mxc_read_raw", "tile_imu_bma253_read_raw",
	} {
		if !strings.Contains(plat, "static int "+fn+"(") {
			t.Errorf("tile_platform.c missing helper %s", fn)
		}
	}
	for _, tok := range []string{
		`tile_gap_has(md, "LIS2HH12")`, `tile_gap_has(md, "IIS2DLPC")`,
		`tile_gap_has(md, "KX134")`,
		`tile_gap_has(md, "MXC6655")`, `tile_gap_has(md, "MXC4005")`,
		`tile_gap_has(md, "BMA253")`, `tile_gap_has(md, "-MS")`,
		`tile_gap_has(md, "BMA253-HXY")`,
	} {
		if !strings.Contains(plat, tok) {
			t.Errorf("tile_platform.c missing IMU dispatch token %s", tok)
		}
	}
	if strings.Count(mainC, "tile_component_read_model(") < len(models) {
		t.Errorf("main.c read_model calls < %d", len(models))
	}
	dir, byPath := writeGeneratedFiles(t, gp)
	compileGeneratedWithGCC(t, dir, byPath, false)
}

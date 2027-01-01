package app

import (
	"fmt"
	"strings"
	"testing"
)

func TestForkImuBatchDriversCompile(t *testing.T) {
	models := []string{
		"QMI8658A", "QMA6100P",
		"SC7A20HTR", "STK8321",
		"LIS2DW12TR", "LIS2DW12TR-MS", "LIS2DW12TR-HXY",
		"LIS2DTW12TR", "LIS2DTW12TR-MS",
	}
	p := NewProject("fork_imu_batch", "STM32F103C8T6")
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
		rd.Params["variable"] = fmt.Sprintf("fork_imu_%d", i)
	}
	gp := GenerateProject(p)
	mainC := generatedFileContent(gp, "Core/Src/main.c")
	plat := generatedFileContent(gp, "Core/Src/tile_platform.c")
	if mainC == "" || plat == "" {
		t.Fatal("generated project missing main.c or tile_platform.c")
	}
	for _, fn := range []string{
		"tile_imu_qmi8658_read_raw", "tile_imu_qma6100_read_raw",
		"tile_imu_sc7a20_read_raw", "tile_imu_stk8321_read_raw",
		"tile_imu_lis2dw12_read_raw",
	} {
		if !strings.Contains(plat, "static int "+fn+"(") {
			t.Errorf("tile_platform.c missing helper %s", fn)
		}
	}
	for _, tok := range []string{
		`tile_gap_has(md, "QMI8658")`, `tile_gap_has(md, "QMA6100")`,
		`tile_gap_has(md, "SC7A20")`, `tile_gap_has(md, "STK8321")`,
		`tile_gap_has(md, "LIS2DW12")`, `tile_gap_has(md, "LIS2DTW12")`,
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

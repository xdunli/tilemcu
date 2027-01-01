package app

import (
	"fmt"
	"strings"
	"testing"
)

func TestForkImuBatch3DriversCompile(t *testing.T) {
	models := []string{
		"AIS2IHTR", "LSM6DSV16XTR", "LSM6DSVTR", "LSM6DSV32XTR", "ADXL312ACPZ-RL", "LSM303AGRTR",
	}
	p := NewProject("fork_imu_batch3", "STM32F103C8T6")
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
		rd.Params["variable"] = fmt.Sprintf("fork_imu3_%d", i)
	}
	gp := GenerateProject(p)
	mainC := generatedFileContent(gp, "Core/Src/main.c")
	plat := generatedFileContent(gp, "Core/Src/tile_platform.c")
	if mainC == "" || plat == "" {
		t.Fatal("generated project missing main.c or tile_platform.c")
	}
	for _, fn := range []string{
		"tile_imu_lsm6dsv_read_raw", "tile_imu_adxl312_read_raw",
	} {
		if !strings.Contains(plat, "static int "+fn+"(") {
			t.Errorf("tile_platform.c missing helper %s", fn)
		}
	}
	for _, tok := range []string{
		`tile_gap_has(md, "AIS2IH")`, `tile_gap_has(md, "LSM6DSV16X")`,
		`tile_gap_has(md, "LSM6DSVTR")`, `tile_gap_has(md, "LSM6DSV32X")`,
		`tile_gap_has(md, "ADXL312")`, `tile_gap_has(md, "LSM303AGR")`,
	} {
		if !strings.Contains(plat, tok) {
			t.Errorf("tile_platform.c missing IMU dispatch token %s", tok)
		}
	}
	dir, byPath := writeGeneratedFiles(t, gp)
	compileGeneratedWithGCC(t, dir, byPath, false)
}

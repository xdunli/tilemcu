package app

import (
	"fmt"
	"strings"
	"testing"
)

func TestForkThBatchDriversCompile(t *testing.T) {
	models := []string{
		"STTS22HTR",
		"STTS751-1DP3F",
		"ENS210-LQFM",
		"GXHTV4-AD-R2-T&R",
		"AM2108",
		"DHT30",
	}
	p := NewProject("fork_th_batch", "STM32F103C8T6")
	r := p.Main()
	for i, model := range models {
		init := p.AddBlock(r, "component.init", float32(i*40), 0)
		if init == nil {
			t.Fatalf("AddBlock component.init failed for %s", model)
		}
		init.Params["component"] = "gap_parts_s1"
		init.Params["model"] = model
		applyComponentInitDefaults(init, "gap_parts_s1")
		rd := p.AddBlock(r, "component.read", float32(i*40), 120)
		if rd == nil {
			t.Fatalf("AddBlock component.read failed for %s", model)
		}
		rd.Params["component"] = "gap_parts_s1"
		rd.Params["model"] = model
		switch model {
		case "ENS210-LQFM", "GXHTV4-AD-R2-T&R", "AM2108", "DHT30":
			rd.Params["channel"] = "humidity"
		default:
			rd.Params["channel"] = "temperature"
		}
		rd.Params["variable"] = fmt.Sprintf("fork_th_%d", i)
	}
	gp := GenerateProject(p)
	mainC := generatedFileContent(gp, "Core/Src/main.c")
	plat := generatedFileContent(gp, "Core/Src/tile_platform.c")
	if mainC == "" || plat == "" {
		t.Fatal("generated project missing main.c or tile_platform.c")
	}
	for _, fn := range []string{
		"tile_th_stts22h_x100", "tile_th_stts751_x100", "tile_th_ens210_x100",
		"tile_th_gxht4x_x100", "tile_th_aosong_i2c_x100", "tile_crc8_31_ff",
	} {
		if !strings.Contains(plat, "static int "+fn+"(") && !strings.Contains(plat, "static unsigned char "+fn+"(") {
			t.Errorf("tile_platform.c missing helper %s", fn)
		}
	}
	for _, tok := range []string{
		`tile_gap_has(md, "STTS22H")`, `tile_gap_has(md, "STTS751")`,
		`tile_gap_has(md, "ENS210")`, `tile_gap_has(md, "GXHTV4")`,
		`tile_gap_has(md, "AM2108")`, `tile_gap_has(md, "DHT30")`,
	} {
		if !strings.Contains(plat, tok) {
			t.Errorf("tile_platform.c missing TH dispatch token %s", tok)
		}
	}
	if strings.Count(mainC, "tile_component_read_model(") < len(models) {
		t.Errorf("main.c read_model calls < %d", len(models))
	}
	dir, byPath := writeGeneratedFiles(t, gp)
	compileGeneratedWithGCC(t, dir, byPath, false)
}

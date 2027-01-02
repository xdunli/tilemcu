package app

import (
	"strings"
	"testing"
)

func TestLoRaCADListenWindowCodegen(t *testing.T) {
	p := NewProject("cad-listen-test", "STM32F103C8T6")
	init := &Block{ID: "b1", Type: "lora.config", Params: map[string]string{
		"module": "Ra-01SC", "frequency": "470.5", "bandwidth": "125", "sf": "9",
		"cr": "4/5", "power": "17", "sync": "0x12", "crc": "开启", "preamble": "8",
	}}
	cad := &Block{ID: "b2", Type: "lora.cad", Params: map[string]string{
		"module": "Ra-01SC", "timeout_ms": "100", "listen_ms": "2000", "result_var": "cad_ok",
	}}
	p.Main().Blocks = []*Block{init, cad}
	p.Main().Edges = []Edge{{From: "b1", FromPort: "out", To: "b2", ToPort: "in"}}
	gp := GenerateProject(p)
	var mainC string
	for _, f := range gp.Files {
		if f.Path == "Core/Src/main.c" {
			mainC = f.Content
		}
	}
	for _, want := range []string{
		"uint32_t cad_start = tile_millis();",
		"cad_ok = TileMCU_Ra_01SC_LoRaCAD(100);",
		"if (cad_ok) break;",
		"} while ((uint32_t)(tile_millis() - cad_start) < 2000U);",
	} {
		if !strings.Contains(mainC, want) {
			t.Errorf("generated main.c missing CAD listen-window code %q:\n%s", want, mainC)
		}
	}
}

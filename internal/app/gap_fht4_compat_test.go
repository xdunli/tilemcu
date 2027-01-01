package app

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
)

// TestGapFHT4CompatRuntimeParity verifies the datasheet-verified SHT4x-compatible
// FHT40/FHT41 family is wired into all three generated runtimes (host sim,
// STM32 HAL BSP, CMSIS BSP), so browser simulation and firmware agree.
func TestGapFHT4CompatRuntimeParity(t *testing.T) {
	for _, path := range []string{"templates/bsp_stm32.c", "templates/bsp_cmsis.c"} {
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		src := string(raw)
		for _, want := range []string{
			`strstr(md, "SHT4") || strstr(md, "GXHT4") || strstr(md, "FHT4")`,
			`} else if (strstr(md, "SHT4") || strstr(md, "GXHT4") || strstr(md, "FHT4")) {`,
			`bsp_gap_has(md, "FHT4")`,
		} {
			if !strings.Contains(src, want) {
				t.Errorf("%s missing FHT4 runtime wiring %q", path, want)
			}
		}
	}
	raw, err := os.ReadFile("assets/lazy/codegen_templates.json")
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]string
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	host := doc["tilePlatformSource"]
	for _, want := range []string{
		`strstr(md, "SHT4") || strstr(md, "GXHT4") || strstr(md, "FHT4")`,
		`} else if (strstr(md, "SHT4") || strstr(md, "GXHT4") || strstr(md, "FHT4")) {`,
		`tile_gap_has(md, "FHT4")`,
	} {
		if !strings.Contains(host, want) {
			t.Errorf("tilePlatformSource missing FHT4 wiring %q", want)
		}
	}
	// Keep the verified compatible model family documented in the runtime
	// address selection so the generic 0x44 default is correct.
	if !strings.Contains(host, `strstr(md, "GXHT4") || strstr(md, "FHT4") || strstr(md, "SHT3")`) {
		t.Errorf("tilePlatformSource FHT4 0x44 address selection missing")
	}
}

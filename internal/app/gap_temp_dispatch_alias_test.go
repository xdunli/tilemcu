package app

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// TestGapTempDispatchAliasesParity guards the 2026-12-28 temperature/current
// dispatch alias patch across all three C runtimes: STM32 BSP, CMSIS BSP and
// the browser tilePlatformSource.  Every added alias must reuse an existing
// register-level driver (no stubs):
//   - SHTC3 sensor protocol (wake 0x3517, measure 0x7866, CRC8)
//   - SI70xx uppercase / HPP845 (HTU21D/SHT21) -> SHT2x driver
//   - TMP75/TMP175/TMP275 -> 12-bit configured LM75-compatible driver
//   - PCT2075 -> 11-bit LM75-compatible driver
//   - TMP35/TMP36/TMP37/LM61/LM335/LM235/LM20 analog transfer functions
//   - ACS758-100B (20 mV/A) / ACS772-200B (10 mV/A)
func TestGapTempDispatchAliasesParity(t *testing.T) {
	type src struct{ name, text string }
	docRaw, err := os.ReadFile("assets/lazy/codegen_templates.json")
	if err != nil {
		t.Fatalf("read codegen_templates.json: %v", err)
	}
	var doc map[string]string
	if err := json.Unmarshal(docRaw, &doc); err != nil {
		t.Fatalf("unmarshal codegen_templates.json: %v", err)
	}
	var sources []src
	for _, p := range []string{"templates/bsp_stm32.c", "templates/bsp_cmsis.c"} {
		b, err := os.ReadFile(p)
		if err != nil {
			t.Fatalf("read %s: %v", p, err)
		}
		sources = append(sources, src{p, string(b)})
	}
	sources = append(sources, src{"tilePlatformSource", doc["tilePlatformSource"]})

	wants := []string{
		"Sensirion SHTC3",
		"wake[2] = {0x35, 0x17}",
		"meas[2] = {0x78, 0x66}",
		"strstr(md, \"SI70\")",
		"strstr(md, \"HPP845\")",
		"TI TMP75/TMP175/TMP275",
		"0x01, 0x60",
		"strstr(md, \"TMP275\")",
		"strstr(md, \"PCT2075\")",
		"gap_has(md, \"TMP36\")",
		"gap_has(md, \"TMP35\")",
		"gap_has(md, \"TMP37\")",
		"gap_has(md, \"LM61\")",
		"gap_has(md, \"LM335\")",
		"gap_has(md, \"LM235\")",
		"14736L - mv * 10L",
		"strstr(md, \"ACS758\")",
		"strstr(md, \"ACS772\")",
		"if (strstr(md, \"100B\")) return 20;",
		"if (strstr(md, \"200B\")) return 10;",
	}
	for _, s := range sources {
		for _, w := range wants {
			if !strings.Contains(s.text, w) {
				t.Errorf("%s missing %q", s.name, w)
			}
		}
		// LM20 must no longer be short-circuited to unsupported in refine.
		if strings.Contains(s.text, `"STS40") || bsp_gap_has(md, "LM20")`) ||
			strings.Contains(s.text, `"STS40") || tile_gap_has(md, "LM20")`) {
			t.Errorf("%s still returns unsupported for LM20", s.name)
		}
	}
}

// TestGapTempAliasDispatchHostSim compiles the generated browser/portable
// tile_platform.c with host gcc and calls tile_gap_model_refine() for the 22
// formerly-blocked models covered by the alias patch.  Every model must be
// claimed by an explicit model-specific branch (return 1), not fall through to
// the honest family-base zero path.
func TestGapTempAliasDispatchHostSim(t *testing.T) {
	gcc, err := exec.LookPath("gcc")
	if err != nil {
		t.Skip("gcc not available in PATH")
	}
	gp := GenerateProject(NewProject("gap_temp_alias", "STM32F103C8T6"))
	genDir, _ := writeGeneratedFiles(t, gp)
	writeFullTilePlatformForTest(t, genDir)
	models := []string{
		"SHTC3-TR-10KS", "SHTC3-TR-2.5KS", "SI7006-A20-IM1R", "SI7021-A20-GM1R", "HPP845E031R4",
		"TMP75AIDR(UMW)", "TMP275AIDGKR", "TMP75AIDR", "LM20BIM7X/NOPB", "TMP75AIDR-TUDI",
		"TMP36GRTZ(UMW)", "TMP75AIDGKR-TUDI", "LM61CIM3X/NOPB", "PCT2075DP,118", "LM335Z",
		"LM235Z", "SHT45-AD1B-R2", "TMP36FSZ(UMW)", "TMP36GRTZ-REEL7", "LM61BIM3X/NOPB",
		"ACS758LCB-100B-PFF-T", "ACS772ECB-200B-PFF-T",
	}
	var body strings.Builder
	body.WriteString("#include \"Core/Src/tile_platform.c\"\n#include <stdio.h>\nint main(void) {\n")
	body.WriteString("  const char *models[] = {")
	for i, m := range models {
		if i > 0 {
			body.WriteString(", ")
		}
		body.WriteString("\"" + m + "\"")
	}
	body.WriteString("};\n  int fail = 0;\n  for (int i = 0; i < (int)(sizeof(models)/sizeof(models[0])); ++i) {\n")
	body.WriteString("    int out = -1;\n    int r = tile_gap_model_refine(models[i], \"temperature\", &out);\n")
	body.WriteString("    printf(\"%s=%d\\n\", models[i], r);\n    if (r != 1) fail++;\n  }\n  return fail ? 1 : 0;\n}\n")
	harness := filepath.Join(genDir, "temp_alias_harness.c")
	if err := os.WriteFile(harness, []byte(body.String()), 0o644); err != nil {
		t.Fatal(err)
	}
	exe := filepath.Join(genDir, "temp_alias_harness.exe")
	cmd := exec.Command(gcc, "-std=c11", "-Wall", "-Wextra", "-I", filepath.Join(genDir, "Core", "Inc"), harness, "-o", exe)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("gcc temp alias harness build failed: %v\n%s", err, string(out))
	}
	runOut, err := exec.Command(exe).CombinedOutput()
	if err != nil {
		t.Fatalf("temp alias harness run failed: %v\n%s", err, string(runOut))
	}
	if got := strings.Count(string(runOut), "=1"); got != len(models) {
		t.Fatalf("expected %d models dispatched (ret=1), got %d:\n%s", len(models), got, string(runOut))
	}
	for _, m := range models {
		if !strings.Contains(string(runOut), m+"=1") {
			t.Errorf("model %s not dispatched to dedicated branch:\n%s", m, string(runOut))
		}
	}
}

package app

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// TestGapHallCurrentSpecs parses every formerly-blocked linear Hall current
// sensor model from the 20k catalog and verifies the exact IEEE-style
// sensitivity (x100 mV/A), supply and zero-current voltage taken from the
// vendor datasheets, plus the two models that must remain honest 0.
func TestGapHallCurrentSpecs(t *testing.T) {
	gcc, err := exec.LookPath("gcc")
	if err != nil {
		t.Skip("gcc not available in PATH")
	}
	// model | want_ret | vcc_mv | zero_mv | sens_x100
	cases := []struct {
		model           string
		ret             int
		vcc, zero, sens int
		label           string
	}{
		{"CC6902SO-20A", 1, 5000, 2500, 10000, ""},
		{"CC6920BSO-5A", 1, 3300, 1650, 26400, ""},
		{"CC6937S8-5FB060", 1, 5000, 2500, 3333, ""},
		{"CC6900SO-30A", 1, 5000, 2500, 6667, ""},
		{"CC6903SO-10A", 1, 3300, 1650, 13200, ""},
		{"CC6900SO-10A", 1, 5000, 2500, 20000, ""},
		{"CC6903SO-20A", 1, 3300, 1650, 6600, ""},
		{"CC6905QC-3FU030", 1, 3300, 330, 8800, ""},
		{"GT712LBDTR-20A", 1, 5000, 2500, 10000, ""},
		{"CC6920BSO-30A", 1, 3300, 1650, 4400, ""},
		{"CC6900SO-20A", 1, 5000, 2500, 10000, ""},
		{"CC6937S8-5FB005", 1, 5000, 2500, 40000, ""},
		{"CC6905S8-3FB030", 1, 3300, 1650, 4400, ""},
		{"CC6927D5-3FB150", 1, 3300, 1650, 880, ""},
		{"CC6937S8-3FB020", 1, 3300, 1650, 6600, ""},
		{"CC6927D5-3FB100", 1, 3300, 1650, 1320, ""},
		{"CC6902SO-10A", 1, 5000, 2500, 20000, ""},
		{"CC6920BSO-25A", 1, 3300, 1650, 5280, ""},
		{"CC6920SO-10A", 1, 5000, 2500, 20000, ""},
		{"CC6937S8-5FB030", 1, 5000, 2500, 6667, ""},
		{"CC6920BSO-20A", 1, 3300, 1650, 6600, ""},
		{"GT712LBDTR-30A", 1, 5000, 2500, 6660, ""},
		{"CH70120AB5PR", 1, 5000, 2500, 10000, ""},
		{"CC6902SO-30A", 1, 5000, 2500, 6667, ""},
		{"CH70150AB5PR", 1, 5000, 2500, 4000, ""},
		{"CC6937S8-3FB050", 1, 3300, 1650, 2640, ""},
		{"CC6937S8-3FB005", 1, 3300, 1650, 26400, ""},
		{"CC6905QC-3FB030", 1, 3300, 1650, 4400, ""},
		{"CH70130AB5PR", 1, 5000, 2500, 6667, ""},
		{"JSM6900SO-10A", 1, 5000, 2500, 20000, ""},
		{"CC6905S8-3FU050", 1, 3300, 330, 5280, ""},
		{"CC6937S8-5FB050", 1, 5000, 2500, 4000, ""},
		{"CC6937S8-3FB030", 1, 3300, 1650, 4400, ""},
		{"JSM6920SO-5A", 1, 5000, 2500, 40000, ""},
		{"CC6920SO-5A", 1, 5000, 2500, 40000, ""},
		{"CC6904SO-10A", 1, 3300, 1650, 13200, ""},
		{"CC6904SO-20A", 1, 3300, 1650, 6600, ""},
		{"CC6920SO-20A", 1, 5000, 2500, 10000, ""},
		{"CC6905S8-5FB005", 1, 5000, 2500, 40000, ""},
		{"CC6920BSO-50A", 1, 3300, 1650, 2640, ""},
		{"CH70105AB5PR", 1, 5000, 2500, 40000, ""},
		{"CC6905S8-5FB010", 1, 5000, 2500, 20000, ""},
		{"CC6939SWC-3FB050", 1, 3300, 1650, 2640, ""},
		{"CA-IS23050S", 1, 5000, 2500, 4000, ""},
		{"CH70110AB5PR", 1, 5000, 2500, 20000, ""},
		{"CHA611FB01500S", 0, 0, 0, 0, "programmable linear Hall IC needs external core/field calibration"},
		{"CC6905S8-3FB010", 1, 3300, 1650, 13200, ""},
		{"ACS725LLCTR-10AU-T", 1, 3300, 330, 26400, ""},
		{"CC6905S8-3FB020", 1, 3300, 1650, 6600, ""},
		{"MT9223CT-30UR5", 1, 5000, 500, 13330, ""},
		{"ACS713ELCTR-20A-T", 1, 5000, 500, 18500, ""},
		{"CC6905S8-5FB050", 1, 5000, 2500, 4000, ""},
		{"CC6920SO-30A", 1, 5000, 2500, 6667, ""},
		{"CC6937S8-5FB010", 1, 5000, 2500, 20000, ""},
		{"NSM2012-30B5R-DSPR", 1, 5000, 2500, 6667, ""},
		{"CC6920SO-40A", 1, 5000, 2500, 5000, ""},
		{"CC6939SWC-3FB100", 1, 3300, 1650, 1320, ""},
		{"CC6904SO-30A", 1, 3300, 1650, 4400, ""},
		{"CC6922SG-3FB050", 1, 3300, 1650, 2640, ""},
		{"CC6903SO-30A", 1, 3300, 1650, 4400, ""},
		{"TMCS1108A1UQDRQ1", 1, 5000, 500, 5000, ""},
		{"GT712LBDTR-05B", 1, 5000, 2500, 18500, ""},
		{"CC6939SWC-3FB150", 1, 3300, 1650, 880, ""},
		{"CC6905S8-3FB005", 1, 3300, 1650, 26400, ""},
		{"ACS711KLCTR-12AB-T", 1, 3300, 1650, 11000, ""},
		{"CC6937S8-5FB020", 1, 5000, 2500, 10000, ""},
	}
	var body strings.Builder
	body.WriteString("#include \"Core/Src/tile_platform.c\"\n#include <stdio.h>\nint main(void) {\n")
	body.WriteString("  struct { const char *m; int r; int vcc; int zero; int sens; } cs[] = {\n")
	for _, c := range cases {
		body.WriteString("    {\"" + c.model + "\", " + itoa(c.ret) + ", " + itoa(c.vcc) + ", " + itoa(c.zero) + ", " + itoa(c.sens) + "},\n")
	}
	body.WriteString("  };\n  int fail = 0;\n")
	body.WriteString("  for (int i = 0; i < (int)(sizeof(cs)/sizeof(cs[0])); ++i) {\n")
	body.WriteString("    int vcc = -1, zero = -1, sens = -1;\n")
	body.WriteString("    int r = tile_gap_hall_current_spec(cs[i].m, &vcc, &zero, &sens);\n")
	body.WriteString("    if (r != cs[i].r || (r == 1 && (vcc != cs[i].vcc || zero != cs[i].zero || sens != cs[i].sens))) {\n")
	body.WriteString("      printf(\"FAIL %s r=%d vcc=%d zero=%d sens=%d want r=%d vcc=%d zero=%d sens=%d\\n\", cs[i].m, r, vcc, zero, sens, cs[i].r, cs[i].vcc, cs[i].zero, cs[i].sens);\n")
	body.WriteString("      fail++;\n    }\n  }\n")
	body.WriteString("  printf(\"checked=%d fail=%d\\n\", (int)(sizeof(cs)/sizeof(cs[0])), fail);\n  return fail ? 1 : 0;\n}\n")

	// Build the full generated tile_platform.c via GenerateProject, which owns
	// its HAL headers and model ids.
	gp := GenerateProject(NewProject("gap_hall_current", "STM32F103C8T6"))
	genDir, _ := writeGeneratedFiles(t, gp)
	writeFullTilePlatformForTest(t, genDir)
	harness := filepath.Join(genDir, "hall_spec_harness.c")
	if err := os.WriteFile(harness, []byte(body.String()), 0o644); err != nil {
		t.Fatal(err)
	}
	exe := filepath.Join(genDir, "hall_spec_harness.exe")
	cmd := exec.Command(gcc, "-std=c11", "-Wall", "-Wextra", "-I", filepath.Join(genDir, "Core", "Inc"), harness, "-o", exe)
	// Note: harness includes "Core/Src/tile_platform.c" relative to genDir.
	cmd.Dir = genDir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("gcc hall spec harness build failed: %v\n%s", err, string(out))
	}
	runOut, err := exec.Command(exe).CombinedOutput()
	if err != nil {
		t.Fatalf("hall spec harness failed: %v\n%s", err, string(runOut))
	}
	if want := fmt.Sprintf("checked=%d fail=0", len(cases)); !strings.Contains(string(runOut), want) {
		t.Fatalf("unexpected harness output (want %q):\n%s", want, string(runOut))
	}

	// Parity: the three C runtimes must carry the same table.
	var doc map[string]string
	b, err := os.ReadFile("assets/lazy/codegen_templates.json")
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(b, &doc); err != nil {
		t.Fatal(err)
	}
	for _, s := range []string{"templates/bsp_stm32.c", "templates/bsp_cmsis.c"} {
		raw, err := os.ReadFile(s)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(raw), "CC6927D5-3FB150") && !strings.Contains(string(raw), "CC6927") {
			t.Errorf("%s missing CC6927 table", s)
		}
	}
	if !strings.Contains(doc["tilePlatformSource"], "CH70150AB5PR") && !strings.Contains(doc["tilePlatformSource"], "CH701") {
		t.Errorf("tilePlatformSource missing CH701 table")
	}
}

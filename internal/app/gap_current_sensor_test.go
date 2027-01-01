package app

import (
	"os"
	"strings"
	"testing"
)

// TestGapHallCurrentHardwareSpecParity checks that both STM32 hardware BSPs
// carry the same datasheet-audited hall-current spec table as the host runtime
// (tile_gap_hall_current_spec) and that CHA611 stays an explicit honest 0.
func TestGapHallCurrentHardwareSpecParity(t *testing.T) {
	for _, path := range []string{"templates/bsp_stm32.c", "templates/bsp_cmsis.c"} {
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		src := string(raw)
		for _, marker := range []string{
			"static int bsp_gap_hall_current_spec(const char *md, int *vcc_mv, int *zero_mv, int *sens_x100)",
			"static int bsp_gap_current_ma_from_md(const char *md, const char *ch)",
			"CC6905",
			"CC6920B",
			"CC6937",
			"ACS711",
			"ACS713",
			"ACS725",
			"MT9223",
			"CA-IS230",
			"TMCS1108",
		} {
			if !strings.Contains(src, marker) {
				t.Errorf("%s missing hall-current marker %q", path, marker)
			}
		}
		// Concrete spec assertions that are stable regardless of table formatting.
		for _, want := range []string{
			`if (strstr(md, "30UR")) { zero = 500; sens = 13330; }`,
			`if (strstr(md, "A1U")) { zero = 500; sens = 5000; }`,
			`else if (strstr(md, "23050")) sens = 4000;`,
			`if (strstr(md, "050")) sens = is3 ? 5280 : 8000;`,
		} {
			if !strings.Contains(src, want) {
				t.Errorf("%s missing audited hall-current spec %q", path, want)
			}
		}
		for _, want := range []string{
			`if (bsp_gap_has(md, "CHA611")) { *out = 0; return 1; }`,
			`bsp_gap_has(md, "CA-IS230") || bsp_gap_has(md, "TMCS1108")`,
		} {
			if !strings.Contains(src, want) {
				t.Errorf("%s missing hall-current dispatch %q", path, want)
			}
		}
	}
}

// TestGapCurrentSensorGeneratedProjectBuilds builds a real STM32F103 firmware
// with the CC6902SO-10A current sensor block using arm-none-eabi-gcc.
func TestGapCurrentSensorGeneratedProjectBuilds(t *testing.T) {
	if findCompiler("arm-none-eabi-gcc") == nil {
		t.Skip("arm-none-eabi-gcc not available")
	}
	p := NewProject("gap_current_build", "STM32F103C8T6")
	p.Settings.Toolchain = "arm-none-eabi-gcc"
	main := p.Main()
	initB := p.AddBlock(main, "component.init", 0, 0)
	initB.Params["component"] = "gap_parts_s29"
	initB.Params["model"] = "CC6902SO-10A"
	applyComponentInitDefaults(initB, "gap_parts_s29")
	rd := p.AddBlock(main, "component.read", 0, 120)
	rd.Params["component"] = "gap_parts_s29"
	rd.Params["model"] = "CC6902SO-10A"
	rd.Params["channel"] = "current"
	rd.Params["variable"] = "current_ma"
	p.AddEdge(main, initB.ID, "out", rd.ID, "in")

	gp := GenerateProjectForTarget(p)
	bsp := generatedFileContent(gp, "Core/Src/bsp_stm32.c")
	for _, want := range []string{
		"static int bsp_gap_hall_current_spec",
		"static int bsp_gap_current_ma_from_md",
		`if (strstr(md, "20A")) sens = 10000;`,
		"bsp_gap_hall_current_spec(md, &vcc, &zero, &sens)",
	} {
		if !strings.Contains(bsp, want) {
			t.Fatalf("generated bsp_stm32.c missing %q", want)
		}
	}
	fwBase := t.TempDir()
	t.Setenv("TILEMCU_FIRMWARE_DIR", fwBase)
	res := CompileProject(p, "auto")
	if res == nil || !res.OK {
		out := ""
		if res != nil {
			out = res.Output
		}
		t.Fatalf("current-sensor STM32 project build failed: %+v\n%s", res, out)
	}
}

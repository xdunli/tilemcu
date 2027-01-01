package app

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// TestGapSTS40OfficialProtocolAllRuntimes guards the Sensirion STS4x driver
// against the official STS4x datasheet (command 0xFD high-precision single
// shot, 10 ms conversion wait, 3 bytes = 2-byte temperature + CRC8 poly 0x31
// init 0xFF, T = -45 + 175*raw/65535; AD1B=0x44, BD1B=0x45, CD1B=0x46).
// The same real protocol must exist in the STM32 BSP, the CMSIS BSP and the
// browser/portable tilePlatformSource.
func TestGapSTS40OfficialProtocolAllRuntimes(t *testing.T) {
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
		`strstr(md, "STS40-CD")`,
		`model_addr = 0x46;`,
		`model_addr = 0x45;`,
		`strstr(md, "STS40")`,
		`unsigned char c = 0xFD;`,
		`delay_ms(10);`,
		`, d, 3) == 3 &&`,
		`gap_crc8(d, 2) == d[2]`,
		`(-45L * 65535L + 175L * raw) * 100L`,
		`rh_x100 = 0;`,
	}
	for _, s := range sources {
		for _, w := range wants {
			if !strings.Contains(s.text, w) {
				t.Errorf("%s missing STS4x protocol fragment %q", s.name, w)
			}
		}
		if strings.Contains(s.text, `"KTY") || bsp_gap_has(md, "STS40")`) ||
			strings.Contains(s.text, `"KTY") || tile_gap_has(md, "STS40")`) {
			t.Errorf("%s still short-circuits STS40 to unsupported", s.name)
		}
		if strings.Contains(s.text, `"KTY") || bsp_gap_has(md, "STS40")) { *out = 0`) ||
			strings.Contains(s.text, `"KTY") || tile_gap_has(md, "STS40")) { *out = 0`) {
			t.Errorf("%s still returns unsupported 0 for STS40", s.name)
		}
	}
}

// TestGapSTS40HostSimDispatch compiles the generated portable platform with
// host gcc and verifies STS40-AD1B-R3 / STS40-CD1B-R3 are dispatched to the
// dedicated STS4x branch (return 1) rather than the generic unsupported sink.
// In host simulation the I2C bus returns zeros, so the CRC must reject the
// frame and produce 0 (proving the CRC check runs rather than fabricating a
// reading). The humidity channel on STS40 is intentionally 0 (no RH sensor).
func TestGapSTS40HostSimDispatch(t *testing.T) {
	gcc, err := exec.LookPath("gcc")
	if err != nil {
		t.Skip("gcc not available in PATH")
	}
	gp := GenerateProject(NewProject("gap_sts40", "STM32F103C8T6"))
	genDir, _ := writeGeneratedFiles(t, gp)
	writeFullTilePlatformForTest(t, genDir)
	body := `#include "Core/Src/tile_platform.c"
#include <stdio.h>
int main(void) {
  const char *models[] = {"STS40-AD1B-R3", "STS40-CD1B-R3"};
  int fail = 0;
  for (int i = 0; i < 2; ++i) {
    int out = -1;
    int r = tile_gap_model_refine(models[i], "temperature", &out);
    printf("%s dispatch=%d value=%d\n", models[i], r, out);
    if (r != 1) fail++;
    if (out != 0) fail++;
  }
  int hout = -1;
  int hr = tile_gap_model_refine("STS40-AD1B-R3", "humidity", &hout);
  printf("humidity dispatch=%d value=%d\n", hr, hout);
  if (hr != 1 || hout != 0) fail++;
  return fail ? 1 : 0;
}
`
	harness := filepath.Join(genDir, "sts40_harness.c")
	if err := os.WriteFile(harness, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	exe := filepath.Join(genDir, "sts40_harness.exe")
	cmd := exec.Command(gcc, "-std=c11", "-Wall", "-Wextra", "-I", filepath.Join(genDir, "Core", "Inc"), harness, "-o", exe)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("gcc STS40 harness build failed: %v\n%s", err, string(out))
	}
	runOut, err := exec.Command(exe).CombinedOutput()
	if err != nil {
		t.Fatalf("STS40 harness run failed: %v\n%s", err, string(runOut))
	}
	if !strings.Contains(string(runOut), "STS40-AD1B-R3 dispatch=1 value=0") ||
		!strings.Contains(string(runOut), "STS40-CD1B-R3 dispatch=1 value=0") ||
		!strings.Contains(string(runOut), "humidity dispatch=1 value=0") {
		t.Fatalf("unexpected STS40 host-sim output:\n%s", string(runOut))
	}
}

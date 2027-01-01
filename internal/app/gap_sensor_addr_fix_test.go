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

// TestGapSensorModelAddressMetadata guards the family-wide default addresses
// that are shared by chips with different real 7-bit addresses.
func TestGapSensorModelAddressMetadata(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("assets", "lazy", "gap_sensors.json"))
	if err != nil {
		t.Fatal(err)
	}
	var families []sensorFamilyJSON
	if err := json.Unmarshal(raw, &families); err != nil {
		t.Fatal(err)
	}
	byID := map[string]sensorFamilyJSON{}
	for _, f := range families {
		byID[f.ID] = f
	}
	if got := byID["gap_parts_s31"].DefaultAddr; !strings.EqualFold(got, "0x36") && got != "54" {
		t.Errorf("gap_parts_s31 DefaultAddr=%q, want AS5600 0x36", got)
	}
	if got := byID["gap_parts_s22"].DefaultAddr; !strings.EqualFold(got, "0x2E") && got != "46" {
		t.Errorf("gap_parts_s22 DefaultAddr=%q, want SFM3505 0x2E", got)
	}
	for _, p := range []string{"templates/bsp_stm32.c", "templates/bsp_cmsis.c"} {
		b, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		s := string(b)
		for _, want := range []string{
			"bsp_gap_fix_i2c_addr(const char *md, int addr)",
			"bsp_gap_fix_i2c_addr(g_comp_model, bsp_comp_parse_addr(address))",
			`strstr(md, "AHT20")`,
			`strstr(md, "AS5600")`,
			`strstr(md, "SCD4")`,
			`strstr(md, "STS40-CD")`,
			`return 0x46;`,
		} {
			if strings.Contains(want, "parse_addr") {
				okBSP := strings.Contains(s, want) || strings.Contains(s, strings.Replace(want, "bsp_comp_parse_addr", "bsp_parse_addr", 1))
				if !okBSP {
					t.Errorf("%s missing %q", p, want)
				}
				continue
			}
			if !strings.Contains(s, want) {
				t.Errorf("%s missing %q", p, want)
			}
		}
	}
}

// TestGapSensorModelAddressRuntime builds a generated STM32 simulation project
// and runs tile_component_init_model() with the family default addresses to
// verify the selected model really reaches its chip-specific I2C address.
func TestGapSensorModelAddressRuntime(t *testing.T) {
	gcc, err := exec.LookPath("gcc")
	if err != nil {
		t.Skip("gcc not available in PATH")
	}
	gp := GenerateProject(NewProject("gap_addr_runtime", "STM32F103C8T6"))
	genDir, _ := writeGeneratedFiles(t, gp)

	type cCase struct {
		comp, model, defaultAddr string
		want                     string
	}
	cases := []cCase{
		{"gap_parts_s1", "AHT20", "0x44", "addr=0x38"},
		{"gap_parts_s1", "SHT40-AD1B-R3", "0x44", "addr=0x44"},
		{"gap_parts_s1", "SHT30-DIS-B", "0x45", "addr=0x45"}, // explicit non-default kept
		{"gap_parts_s1", "SHTC3", "0x44", "addr=0x70"},
		{"gap_parts_s3", "SCD40-D-R2", "0x61", "addr=0x62"},
		{"gap_parts_s4", "SGP41-D-R4", "0x58", "addr=0x59"},
		{"gap_parts_s9", "BH1750FVI-TR", "0x23", "addr=0x23"},
		{"gap_parts_s9", "AS7341-DLGM", "0x23", "addr=0x39"},
		{"gap_parts_s22", "SFM3505-300-X", "0x2E", "addr=0x2E"},
		{"gap_parts_s22", "SFM3505-300-X", "0x40", "addr=0x2E"}, // legacy family default remapped
		{"gap_parts_s31", "AS5600", "0x3C", "addr=0x36"},
		{"gap_parts_s6", "STS40-AD1B-R3", "0x44", "addr=0x44"},
		{"gap_parts_s6", "STS40-CD1B-R3", "0x44", "addr=0x46"}, // AD/CD model address remap
		{"gap_parts_s6", "STS40-CD1B-R3", "0x46", "addr=0x46"}, // explicit address kept
	}
	var body strings.Builder
	body.WriteString("#include \"tile_hal.h\"\n#include <stdio.h>\n")
	body.WriteString("void tile_component_init_model(int driver_id, const char *model, const char *pin, const char *bus, const char *address);\n")
	body.WriteString("int main(void) {\n")
	for _, c := range cases {
		id := componentDriverID(c.comp)
		fmt.Fprintf(&body, "  tile_component_init_model(%d, %q, \"PB6,PB7\", \"I2C1\", %q);\n", id, c.model, c.defaultAddr)
	}
	body.WriteString("  return 0;\n}\n")
	harness := filepath.Join(genDir, "addr_harness.c")
	if err := os.WriteFile(harness, []byte(body.String()), 0o644); err != nil {
		t.Fatal(err)
	}
	exe := filepath.Join(genDir, "addr_harness.exe")
	cmd := exec.Command(gcc, "-std=c11", "-Wall", "-Wextra",
		"-I", filepath.Join(genDir, "Core", "Inc"),
		harness,
		filepath.Join(genDir, "Core", "Src", "tile_platform.c"),
		"-o", exe)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("gcc address harness build failed: %v\n%s", err, string(out))
	}
	runOut, err := exec.Command(exe).CombinedOutput()
	if err != nil {
		t.Fatalf("address harness run failed: %v\n%s", err, string(runOut))
	}
	lines := strings.Split(string(runOut), "\n")
	compLines := make([]string, 0, len(cases))
	for _, l := range lines {
		if strings.Contains(l, "[component] init ") {
			compLines = append(compLines, strings.TrimSpace(l))
		}
	}
	if len(compLines) != len(cases) {
		t.Fatalf("expected %d component init lines, got %d:\n%s", len(cases), len(compLines), string(runOut))
	}
	for i, c := range cases {
		if !strings.Contains(compLines[i], c.want) || !strings.Contains(compLines[i], c.model) {
			t.Errorf("%s %s: init line %q missing %q", c.comp, c.model, compLines[i], c.want)
		}
	}
}

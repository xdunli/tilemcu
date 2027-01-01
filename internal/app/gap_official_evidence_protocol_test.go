package app

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

var reTileCompID = regexp.MustCompile(`TILE_COMP_ID_[A-Z0-9_]+`)

// TestGapOfficialEvidenceProtocol checks the 2026-12-28 official datasheet
// evidence encoded in the runtime C sources:
//   - Sensirion STS4x datasheet v3.1 (0xFD, CRC8 0x31/0xFF, AD1B/BD1B/CD1B)
//   - Sensirion SEN5x datasheet v2 (0x69, 0x03C4)
//   - Sensirion SFM3505 datasheet v1.0 (0x2E, 0x3603)
//   - Sensirion SDP800 digital datasheet v1.1 (0x25/0x26, 0x362F/0x3608)
// Evidence URLs and verbatim excerpts are in notes/official_evidence_protocol.md.
func TestGapOfficialEvidenceProtocol(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("assets", "lazy", "codegen_templates.json"))
	if err != nil {
		t.Fatal(err)
	}
	var assets map[string]json.RawMessage
	if err := json.Unmarshal(b, &assets); err != nil {
		t.Fatal(err)
	}
	var plat string
	if err := json.Unmarshal(assets["tilePlatformSource"], &plat); err != nil {
		t.Fatal(err)
	}
	bsps := map[string]string{
		"templates/bsp_stm32.c": mustReadFile(t, "templates/bsp_stm32.c"),
		"templates/bsp_cmsis.c": mustReadFile(t, "templates/bsp_cmsis.c"),
	}
	all := map[string]string{"assets/lazy/codegen_templates.json:tilePlatformSource": plat}
	for k, v := range bsps {
		all[k] = v
	}

	// STS4x: 0xFD single-shot temperature, CRC8 poly 0x31 init 0xFF, ordering code addresses.
	for name, src := range all {
		for _, want := range []string{
			"unsigned char c = 0xFD;",
			"0x31",
			"0xFF",
			"STS40-CD",
			"0x46",
			"STS40-BD",
			"0x45",
		} {
			if !strings.Contains(src, want) {
				t.Errorf("%s: missing STS4x evidence token %q", name, want)
			}
		}
	}
	// SEN5x / SFM3505 addresses and commands.
	for name, src := range all {
		for _, want := range []string{
			"0x69", "0x03C4", "0x2E", "0x3603", "SFM3505",
		} {
			if !strings.Contains(src, want) {
				t.Errorf("%s: missing SEN5x/SFM3505 evidence token %q", name, want)
			}
		}
	}
	// SDP8xx official digital I2C addresses: 0x25 (SDP800/810), 0x26 (SDP801/811).
	// 0x40 was the legacy SFM3xxx address and is not an SDP8xx address.
	for name, src := range all {
		if strings.Contains(src, "BSP_SDP8XX_ADDR 0x40") || strings.Contains(src, "TILE_SDP8XX_ADDR 0x40") {
			t.Errorf("%s: SDP8xx default address still uses invalid 0x40", name)
		}
		for _, want := range []string{"0x25", "0x26", "SDP811", "SDP801", "0x362F", "0x3608"} {
			if !strings.Contains(src, want) {
				t.Errorf("%s: missing SDP8xx evidence token %q", name, want)
			}
		}
	}
	if !strings.Contains(plat, "if (addr <= 0) addr = 0x21; /* SDP3x 7-bit address */") {
		t.Error("tilePlatformSource: SDP3x fallback must use 0x21, not SDP8xx 0x25")
	}
	// GCC warning suppression pragma must be present for both GCC and Clang.
	for _, want := range []string{
		"#if defined(__clang__)",
		"#elif defined(__GNUC__)",
		`#pragma GCC diagnostic ignored "-Wunused-function"`,
		`#pragma GCC diagnostic ignored "-Wmisleading-indentation"`,
	} {
		if !strings.Contains(plat, want) {
			t.Errorf("tilePlatformSource: missing GCC warning pragma %q", want)
		}
	}
}

func mustReadFile(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// TestGapOfficialEvidenceSDP8xxGCC compiles a small C probe that links the
// real SDP8xx address resolver and default read path against tilePlatformSource
// stubs, asserting (-Werror) that the emitted I2C address is 0x25 for
// SDP810-500Pa and 0x26 for SDP811-500Pa, and that the resulting GCC build has
// 0 errors and 0 warnings. It is a compile/behavioral sim check, not hardware.
func TestGapOfficialEvidenceSDP8xxGCC(t *testing.T) {
	if os.Getenv("GAP_PARTS_SUBPROCESS") == "1" {
		t.Skip("nested verification subprocess")
	}
	gcc := ""
	for _, c := range []string{"gcc", "x86_64-w64-mingw32-gcc"} {
		if _, err := exec.LookPath(c); err == nil {
			gcc = c
			break
		}
	}
	if gcc == "" {
		t.Skip("gcc not available")
	}
	var assets map[string]json.RawMessage
	b, err := os.ReadFile(filepath.Join("assets", "lazy", "codegen_templates.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(b, &assets); err != nil {
		t.Fatal(err)
	}
	var plat, halHdr string
	if err := json.Unmarshal(assets["tilePlatformSource"], &plat); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(assets["tileHalHeader"], &halHdr); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	inc := filepath.Join(dir, "Core", "Inc")
	if err := os.MkdirAll(inc, 0o755); err != nil {
		t.Fatal(err)
	}
	// Assign distinct model IDs matching the 1-based order of ListComponents(),
	// exactly as codegen builds tile_model_ids.h.
	var ids strings.Builder
	ids.WriteString("#ifndef TILE_MODEL_IDS_H\n#define TILE_MODEL_IDS_H\n")
	for i, c := range ListComponents() {
		fmt.Fprintf(&ids, "#define TILE_COMP_ID_%s %d\n", strings.ToUpper(c.ID), i+1)
	}
	ids.WriteString("#endif\n")
	write := func(name, content string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write(filepath.Join("Core", "Inc", "tile_hal.h"), halHdr)
	write(filepath.Join("Core", "Inc", "tile_model_ids.h"), ids.String())
	wrapped := strings.Replace(plat,
		"void tile_i2c_write_raw(const char *instance, int addr, const unsigned char *data, int len)\n",
		"void __real_i2c_write_raw(const char *instance, int addr, const unsigned char *data, int len)\n", 1)
	if wrapped == plat {
		t.Fatal("tile_i2c_write_raw definition not found in tilePlatformSource")
	}
	write("tile_platform.c", wrapped)

	// The probe wraps the real tile_i2c_write_raw from tile_platform.c and
	// records the I2C address + command bytes emitted by the public
	// tile_component_init_model / tile_component_read_model entry points.
	probe := `
#include <stdio.h>
#include <string.h>
#include "tile_hal.h"
#include "tile_model_ids.h"

static int last_addr = -1;
static unsigned char last_cmd[2];

void __real_i2c_write_raw(const char *instance, int addr, const unsigned char *data, int len);
void tile_i2c_write_raw(const char *instance, int addr, const unsigned char *data, int len)
{
    last_addr = addr;
    if (len >= 2) { last_cmd[0] = data[0]; last_cmd[1] = data[1]; }
    __real_i2c_write_raw(instance, addr, data, len);
}

int main(void)
{
    last_addr = -1; last_cmd[0] = 0; last_cmd[1] = 0;
    tile_component_init_model(TILE_COMP_ID_GAP_PARTS_S8, "SDP810-500Pa", "PA0", "I2C1", "0");
    (void)tile_component_read_model(TILE_COMP_ID_GAP_PARTS_S8, "SDP810-500Pa", "pressure");
    if (last_addr != 0x25 || last_cmd[0] != 0x36 || last_cmd[1] != 0x08)
        return 1;
    last_addr = -1; last_cmd[0] = 0; last_cmd[1] = 0;
    tile_component_init_model(TILE_COMP_ID_GAP_PARTS_S8, "SDP811-500Pa", "PA0", "I2C1", "0");
    (void)tile_component_read_model(TILE_COMP_ID_GAP_PARTS_S8, "SDP811-500Pa", "pressure");
    if (last_addr != 0x26 || last_cmd[0] != 0x36 || last_cmd[1] != 0x2F)
        return 2;
    return 0;
}
`
	write("probe.c", probe)
	args := []string{"-std=c11", "-Wall", "-Wextra", "-Werror",
		"-I", inc, "tile_platform.c", "probe.c", "-o", "probe.exe"}
	cmd := exec.Command(gcc, args...)
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("gcc -std=c11 -Wall -Wextra -Werror (SDP8xx official address probe) failed: %v\n%s", err, string(out))
	} else if len(strings.TrimSpace(string(out))) != 0 {
		t.Fatalf("gcc produced unexpected output: %s", string(out))
	}
	run := exec.Command(filepath.Join(dir, "probe.exe"))
	if out, err := run.CombinedOutput(); err != nil {
		t.Fatalf("SDP8xx official address probe returned %v (%s); expected 0x25 for SDP810 and 0x26 for SDP811", err, string(out))
	}
}

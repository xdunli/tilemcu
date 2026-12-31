package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestDualTDSLevelTemplateBuildsAndGenerates(t *testing.T) {
	tpl := TemplateByID("dual-tds-level-monitor")
	if tpl == nil {
		t.Fatal("dual-tds-level-monitor template missing from ListProjectTemplates")
	}
	if tpl.Category != TemplateCategoryProjects {
		t.Fatalf("category = %q, want %q", tpl.Category, TemplateCategoryProjects)
	}
	if !strings.Contains(tpl.Name, "双路 TDS") {
		t.Fatalf("template name should be searchable by 双路 TDS: %q", tpl.Name)
	}
	p := tpl.Build()
	if p == nil || p.Main() == nil {
		t.Fatal("dual-tds-level-monitor template did not build")
	}
	if p.Chip != "STM32F103C8T6" {
		t.Fatalf("chip = %q, want STM32F103C8T6", p.Chip)
	}
	if len(p.Variables) < 8 {
		t.Fatalf("expected 8 pre-created variables, got %d", len(p.Variables))
	}
	for _, wantVar := range []string{"tds1", "tds2", "temp1_x100", "temp2_x100", "tds_valid", "water_pct", "key_down", "mute_flag"} {
		found := false
		for _, v := range p.Variables {
			if v.Name == wantVar {
				found = true
				break
			}
		}
		if !found {
			t.Errorf("pre-created variable %q missing", wantVar)
		}
	}
	if issues := ValidateProject(p); len(issues) > 0 {
		for _, issue := range issues {
			if issue.Severity == "error" {
				t.Errorf("template validation error: %s", issue.Message)
			}
		}
	}

	// Searchable in the template library.
	for _, kw := range []string{"双路 TDS", "YW01", "液位监测"} {
		if got := filterTemplatesByQuery(ListProjectTemplates(), kw); len(got) == 0 {
			t.Fatalf("search %q did not find dual-tds-level-monitor", kw)
		}
	}
	found := false
	for _, item := range ListProjectTemplates() {
		if item.ID == "dual-tds-level-monitor" {
			found = true
			break
		}
	}
	if !found {
		t.Fatal("dual-tds-level-monitor missing from ListProjectTemplates")
	}

	// Verify native blocks in the graph.
	haveTDS, haveOLED, haveKey, haveUSART3, haveCalZero, haveCalSpan := false, 0, false, false, false, false
	for _, r := range p.Routines {
		for _, b := range r.Blocks {
			switch b.Type {
			case "tds.dual_poll":
				haveTDS = b.Params["instance"] == "USART3" && b.Params["send_cmd"] != "" &&
					b.Params["tds1_var"] == "tds1" && b.Params["tds2_var"] == "tds2" &&
					b.Params["temp1_var"] == "temp1_x100" && b.Params["temp2_var"] == "temp2_x100" &&
					b.Params["valid_var"] == "tds_valid"
			case "oled.show":
				haveOLED++
			case "key.read":
				haveKey = b.Params["pin"] == "" && b.Params["index"] == "0"
			case "uart.init":
				if b.Params["instance"] == "USART3" && b.Params["baud"] == "9600" && b.Params["tx"] == "PB10" && b.Params["rx"] == "PB11" {
					haveUSART3 = true
				}
			case "component.write":
				if b.Params["component"] == "liquid_level" && b.Params["channel"] == "cal_zero" && b.Params["value"] == "145" {
					haveCalZero = true
				}
				if b.Params["component"] == "liquid_level" && b.Params["channel"] == "cal_span" && b.Params["value"] == "245" {
					haveCalSpan = true
				}
			}
		}
	}
	if !haveTDS {
		t.Error("missing configured tds.dual_poll block")
	}
	if haveOLED != 4 {
		t.Errorf("oled.show block count = %d, want 4", haveOLED)
	}
	if !haveKey {
		t.Error("missing key.read block for PA0")
	}
	if !haveUSART3 {
		t.Error("missing USART3 PB10/PB11 9600 init block")
	}
	if !haveCalZero || !haveCalSpan {
		t.Errorf("YW01 calibration blocks missing: zero=%v span=%v", haveCalZero, haveCalSpan)
	}

	gp := GenerateProject(p)
	var mainC, blocksH, tileHalH, tdsC string
	for _, f := range gp.Files {
		switch f.Path {
		case "Core/Src/main.c":
			mainC = f.Content
		case "Core/Inc/blocks.h":
			blocksH = f.Content
		case "Core/Inc/tile_hal.h":
			tileHalH = f.Content
		case "Core/Src/tile_tds.c":
			tdsC = f.Content
		}
	}
	if mainC == "" {
		t.Fatal("generated project missing Core/Src/main.c")
	}
	if tdsC == "" {
		t.Fatal("generated project missing Core/Src/tile_tds.c")
	}
	if !strings.Contains(tdsC, "tile_tds_dual_poll") || !strings.Contains(tdsC, "tile_tds_dual_send") {
		t.Error("tile_tds.c runtime missing send/poll functions")
	}
	if blocksH == "" {
		t.Error("generated project missing Core/Inc/blocks.h")
	}
	if tileHalH == "" || !strings.Contains(tileHalH, "tile_tds_dual_poll") {
		t.Error("tile_hal.h missing tile_tds_dual_poll prototype")
	}
	mainChecks := []string{
		`tile_tds_dual_send("USART3");`,
		`tds_valid = tile_tds_dual_poll("USART3", &tds1, &tds2, &temp1_x100, &temp2_x100);`,
		`tile_uart_init("USART3", 9600, "PB10", "PB11")`,
		`tile_uart_init("USART2", 9600, "PA2", "PA3")`,
		`tile_uart_init("USART1", 115200, "PA9", "PA10")`,
		`"PB5"`,
		`"PB1"`,
		`"PA0"`,
		`TEMP1:%5.2f`,
		`TEMP2:%5.2f`,
		`TDS1:%4d`,
		`TDS2:%4d`,
		`TEMPA%.2fTEMPB%.2fTDSA%dTDSB%dLEVEL%d\r\n`,
		`Send TDS Cmd[0]: 0xA0`,
		`water_pct == 100`,
		`mute_flag == 0`,
		`tile_delay_ms(1000U)`,
	}
	for _, want := range mainChecks {
		if !strings.Contains(mainC, want) {
			t.Errorf("generated main.c missing %q", want)
		}
	}
	if !strings.Contains(mainC, `"cal_zero"`) || !strings.Contains(mainC, `"cal_span"`) {
		t.Error("generated main.c missing YW01 cal_zero/cal_span writes")
	}
	if findCompiler("gcc") != nil {
		if res := CompileProject(p, "gcc"); res == nil || !res.OK {
			t.Fatalf("host compile failed: %+v", res)
		}
	}
}

func TestTDSRuntimeBehaviorOnHost(t *testing.T) {
	gcc := hostGCCPath()
	if gcc == "" {
		t.Skip("host gcc not available")
	}
	dir := t.TempDir()
	hal := `#ifndef TILE_HAL_H
#define TILE_HAL_H
#include <stdint.h>
#include <stddef.h>
int tile_uart_recv(const char *instance, uint8_t *buf, int maxlen);
void tile_uart_send_bytes(const char *instance, const uint8_t *data, int len);
#endif
`
	harness := `#include <stdio.h>
#include <string.h>
#include "tile_hal.h"
#include "tile_tds.h"

static uint8_t feed[512];
static int feed_len, feed_pos;
static uint8_t sent[64];
static int sent_len;

int tile_uart_recv(const char *instance, uint8_t *buf, int maxlen) {
    (void)instance;
    if (feed_pos >= feed_len || maxlen <= 0) return 0;
    *buf = feed[feed_pos++];
    return 1;
}
void tile_uart_send_bytes(const char *instance, const uint8_t *data, int len) {
    (void)instance;
    sent_len = len > (int)sizeof(sent) ? (int)sizeof(sent) : len;
    memcpy(sent, data, (size_t)sent_len);
}
static void set_feed(const uint8_t *p, int n) { memcpy(feed, p, (size_t)n); feed_len = n; feed_pos = 0; }

int main(void) {
    int t1 = 0, t2 = 0, tp1 = 0, tp2 = 0, ok;
    const uint8_t want_cmd[6] = {0xA0, 0x00, 0x00, 0x00, 0x00, 0xA0};
    const uint8_t f1[11] = {0xAA, 0x01, 0x2C, 0x00, 0xC8, 0x00, 0xAB, 0x0C, 0x80, 0x0C, 0x1C};
    const uint8_t f2[11] = {0xAA, 0x00, 0x64, 0x01, 0x90, 0x00, 0xAB, 0x09, 0xC4, 0x0A, 0x2A};
    const uint8_t noise_f1[] = {0x11, 0x22, 0x33, 0xAA, 0x01, 0x2C, 0x00, 0xC8, 0x00, 0xAB, 0x0C, 0x80, 0x0C, 0x1C};
    const uint8_t bad_then_f2[] = {0xAA, 0x11, 0x22, 0x33, 0x44, 0x55, 0x00, 0x66, 0x77, 0x88, 0x99,
                                   0xAA, 0x00, 0x64, 0x01, 0x90, 0x00, 0xAB, 0x09, 0xC4, 0x0A, 0x2A};
    const uint8_t embedded_head_then_f2[] = {0xAA, 0x01, 0x02, 0x03, 0x04, 0x05, 0x06, 0xAA,
                                             0x00, 0x64, 0x01, 0x90, 0x00, 0xAB, 0x09, 0xC4, 0x0A, 0x2A};

    tile_tds_dual_send("USART3");
    if (sent_len != 6 || memcmp(sent, want_cmd, 6) != 0) { printf("FAIL send len=%d\n", sent_len); return 1; }

    set_feed(noise_f1, (int)sizeof(noise_f1));
    ok = tile_tds_dual_poll("USART3", &t1, &t2, &tp1, &tp2);
    if (ok != 1 || t1 != 300 || t2 != 200 || tp1 != 3200 || tp2 != 3100) {
        printf("FAIL frame1 ok=%d %d %d %d %d\n", ok, t1, t2, tp1, tp2); return 1;
    }

    set_feed(f2, 5);
    ok = tile_tds_dual_poll("USART3", &t1, &t2, &tp1, &tp2);
    if (ok != 0 || t1 != 300 || t2 != 200 || tp1 != 3200 || tp2 != 3100) {
        printf("FAIL partial ok=%d %d %d %d %d\n", ok, t1, t2, tp1, tp2); return 1;
    }
    feed_pos = 0; feed_len = 11; memcpy(feed, f2, 11);
    ok = tile_tds_dual_poll("USART3", &t1, &t2, &tp1, &tp2);
    if (ok != 1 || t1 != 100 || t2 != 400 || tp1 != 2500 || tp2 != 2602) {
        printf("FAIL split ok=%d %d %d %d %d\n", ok, t1, t2, tp1, tp2); return 1;
    }

    set_feed(bad_then_f2, (int)sizeof(bad_then_f2));
    ok = tile_tds_dual_poll("USART3", &t1, &t2, &tp1, &tp2);
    if (ok != 1 || t1 != 100 || t2 != 400 || tp1 != 2500 || tp2 != 2602) {
        printf("FAIL bad-then-ok ok=%d %d %d %d %d\n", ok, t1, t2, tp1, tp2); return 1;
    }

    set_feed(embedded_head_then_f2, (int)sizeof(embedded_head_then_f2));
    ok = tile_tds_dual_poll("USART3", &t1, &t2, &tp1, &tp2);
    if (ok != 1 || t1 != 100 || t2 != 400 || tp1 != 2500 || tp2 != 2602) {
        printf("FAIL resync ok=%d %d %d %d %d\n", ok, t1, t2, tp1, tp2); return 1;
    }
    printf("TDS_RUNTIME_OK\n");
    return 0;
}
`
	if err := os.WriteFile(filepath.Join(dir, "tile_hal.h"), []byte(hal), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "tile_tds.h"), []byte("#ifndef TILE_TDS_H\n#define TILE_TDS_H\nvoid tile_tds_dual_send(const char *instance);\nint tile_tds_dual_poll(const char *instance, int *tds1, int *tds2, int *temp1, int *temp2);\n#endif\n"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "tile_tds.c"), []byte(tileTDSRuntimeSource), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "main.c"), []byte(harness), 0644); err != nil {
		t.Fatal(err)
	}
	exe := filepath.Join(dir, "tds_test.exe")
	cmd := exec.Command(gcc, "-std=c11", "-Wall", "-Wextra", "-I", dir, "-o", exe,
		filepath.Join(dir, "main.c"), filepath.Join(dir, "tile_tds.c"))
	if dump, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("host gcc failed: %v\n%s", err, string(dump))
	}
	out, err := exec.Command(exe).CombinedOutput()
	if err != nil {
		t.Fatalf("tds runtime harness failed: %v\n%s", err, string(out))
	}
	if !strings.Contains(string(out), "TDS_RUNTIME_OK") {
		t.Fatalf("unexpected harness output: %s", string(out))
	}
}

func TestDualTDSLevelTemplateRealExportCompile(t *testing.T) {
	arm := `D:\arm-gnu-toolchain\bin\arm-none-eabi-gcc.exe`
	makeTool := findMakeTool()
	if makeTool == "" {
		t.Skip("make tool not available")
	}
	if _, err := os.Stat(arm); err != nil {
		t.Skip("arm-none-eabi-gcc not available")
	}
	p := buildPresetTemplateProject("dual-tds-level-monitor")
	if p == nil {
		t.Fatal("dual-tds-level-monitor template did not build")
	}
	p.Settings.TargetPlatform = "makefile"
	gen := GenerateProjectForTarget(p)
	if !gen.RealSDK {
		t.Fatalf("expected real SDK project, warnings=%v", gen.Warnings)
	}
	dir := t.TempDir()
	writeGeneratedProject(t, dir, gen)
	env := append(os.Environ(), "PATH="+filepath.Dir(arm)+string(os.PathListSeparator)+os.Getenv("PATH"))
	cmd := exec.Command(makeTool, "-j4")
	cmd.Dir = dir
	cmd.Env = env
	if dump, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("real export build failed: %v\n%s", err, string(dump))
	}
}

func TestDualTDSLevelProjectFileRoundTrip(t *testing.T) {
	p := buildPresetTemplateProject("dual-tds-level-monitor")
	if p == nil {
		t.Fatal("template build failed")
	}
	data, err := EncodeProjectFile(p)
	if err != nil {
		t.Fatal(err)
	}
	decoded, err := DecodeProjectFile(data)
	if err != nil {
		t.Fatal(err)
	}
	if decoded == nil || decoded.Name != p.Name || decoded.Chip != p.Chip {
		t.Fatalf("round trip lost project identity: %+v", decoded)
	}
	if decoded.TotalBlocks() != p.TotalBlocks() {
		t.Fatalf("round trip blocks = %d, want %d", decoded.TotalBlocks(), p.TotalBlocks())
	}
}

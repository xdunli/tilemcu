package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestMonocularRangeTemplateBuildsAndGenerates(t *testing.T) {
	tpl := TemplateByID("monocular-range-maixcam-tjc")
	if tpl == nil {
		t.Fatal("monocular-range-maixcam-tjc template missing")
	}
	if tpl.Category != TemplateCategoryProjects {
		t.Fatalf("category = %q, want %q", tpl.Category, TemplateCategoryProjects)
	}
	for _, kw := range []string{"MaixCam", "单目测距", "TJC", "串口屏"} {
		if got := filterTemplatesByQuery(ListProjectTemplates(), kw); len(got) == 0 {
			t.Fatalf("search %q did not find monocular-range-maixcam-tjc", kw)
		}
	}

	p := tpl.Build()
	if p == nil || p.Main() == nil {
		t.Fatal("monocular-range-maixcam-tjc template did not build")
	}
	if p.Chip != "STM32F103C8T6" {
		t.Fatalf("chip = %q, want STM32F103C8T6", p.Chip)
	}
	names := map[string]bool{}
	for _, v := range p.Variables {
		names[v.Name] = true
	}
	for _, want := range []string{
		"dist_x100", "object_w", "object_h", "range_valid", "dist_cm",
		"key0_event", "key1_event", "key2_event", "key3_event",
	} {
		if !names[want] {
			t.Errorf("template missing pre-created variable %s", want)
		}
	}
	blockTypes := map[string]int{}
	for _, r := range p.Routines {
		for _, b := range r.Blocks {
			blockTypes[b.Type]++
		}
	}
	for _, want := range []string{"vision.range_parse", "tjc.text", "tjc.num", "tjc.pic", "tjc.command"} {
		if blockTypes[want] == 0 {
			t.Errorf("template has no native block %s", want)
		}
	}
	if blockTypes["code.custom"] != 0 {
		t.Errorf("template must not downgrade to custom C blocks, got %d", blockTypes["code.custom"])
	}
	if issues := ValidateProject(p); len(issues) > 0 {
		for _, issue := range issues {
			if issue.Severity == "error" {
				t.Errorf("template validation error: %s", issue.Message)
			}
		}
	}

	gp := GenerateProject(p)
	files := map[string]string{}
	for _, f := range gp.Files {
		files[f.Path] = f.Content
	}
	mainC := files["Core/Src/main.c"]
	blocksH := files["Core/Inc/blocks.h"]
	if mainC == "" {
		t.Fatal("generated project missing Core/Src/main.c")
	}
	for _, want := range []string{
		`tile_gpio_init("PC13",`,
		`tile_uart_init("USART1", 115200, "PA9", "PA10")`,
		`tile_uart_init("USART2", 115200, "PA2", "PA3")`,
		`tile_key_init(0, "PB4", 0, 0,`,
		`tile_key_init(1, "PB5", 0, 0,`,
		`tile_key_init(2, "PB8", 0, 0,`,
		`tile_key_init(3, "PB9", 0, 0,`,
		`tile_tjc_cmd("USART2", "page 0")`,
		`range_valid = tile_vision_range_poll("USART1", &dist_x100, &object_w, &object_h)`,
		`dist_cm = dist_x100 / 100;`,
		`tile_tjc_text("USART2", "t2", "Square")`,
		`tile_tjc_num("USART2", "x0", (int)(dist_x100))`,
		`tile_tjc_num("USART2", "n0", (int)(dist_cm))`,
		`tile_tjc_pic("USART2", "p0", (int)(0))`,
		`tile_tjc_pic("USART2", "p0", (int)(1))`,
		`key0_event == 3`,
		`key3_event == 3`,
		`tile_gpio_write("PC13", 1)`,
		`tile_gpio_write("PC13", 0)`,
	} {
		if !strings.Contains(mainC, want) {
			t.Errorf("generated main.c missing %q", want)
		}
	}
	for _, path := range []string{"Core/Src/tile_vision.c", "Core/Src/tile_tjc.c", "Core/Src/tile_key.c"} {
		if files[path] == "" {
			t.Errorf("generated project missing %s", path)
		}
	}
	if !strings.Contains(files["Core/Inc/tile_hal.h"], "tile_vision_range_poll(") ||
		!strings.Contains(files["Core/Inc/tile_hal.h"], "tile_tjc_text(") {
		t.Error("generated tile_hal.h missing vision/TJC prototypes")
	}
	for _, want := range []string{"range_valid", "dist_x100", "key0_event"} {
		if !strings.Contains(blocksH, want) {
			t.Errorf("blocks.h missing variable %s", want)
		}
	}
	if findCompiler("gcc") != nil {
		if res := CompileProject(p, "gcc"); res == nil || !res.OK {
			t.Fatalf("host compile failed: %+v", res)
		}
	}
}

func TestMonocularRangeTemplateRealExportCompile(t *testing.T) {
	arm := `D:\arm-gnu-toolchain\bin\arm-none-eabi-gcc.exe`
	makeTool := findMakeTool()
	if makeTool == "" {
		t.Skip("make tool not available")
	}
	if _, err := os.Stat(arm); err != nil {
		t.Skip("arm-none-eabi-gcc not available")
	}
	p := buildPresetTemplateProject("monocular-range-maixcam-tjc")
	if p == nil {
		t.Fatal("template build failed")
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

func TestMonocularRangeKeilExportKeepsRuntimeSources(t *testing.T) {
	p := buildPresetTemplateProject("monocular-range-maixcam-tjc")
	if p == nil {
		t.Fatal("template build failed")
	}
	p.Settings.TargetPlatform = "keil"
	gen := GenerateProjectForTarget(p)
	if gen == nil {
		t.Fatal("target generated project nil")
	}
	files := map[string]string{}
	for _, f := range gen.Files {
		files[f.Path] = f.Content
	}
	for _, path := range []string{"Core/Src/bsp_vision.c", "Core/Src/bsp_tjc.c", "Core/Src/bsp_key.c"} {
		if files[path] == "" {
			t.Errorf("Keil export missing %s", path)
		}
	}
	visionC := files["Core/Src/bsp_vision.c"]
	for _, want := range []string{"bsp_vision_range_poll(", "bsp_vision_range_reset(", "BSP_VISION_RANGE_BUF"} {
		if !strings.Contains(visionC, want) {
			t.Errorf("bsp_vision.c missing %q", want)
		}
	}
	tjcC := files["Core/Src/bsp_tjc.c"]
	for _, want := range []string{"bsp_tjc_text(", "bsp_tjc_num(", "bsp_tjc_pic(", "bsp_tjc_cmd(", "0xFF"} {
		if !strings.Contains(tjcC, want) {
			t.Errorf("bsp_tjc.c missing %q", want)
		}
	}
	hal := files["Core/Inc/bsp_hal.h"]
	for _, want := range []string{"bsp_vision_range_poll(", "bsp_tjc_text(", "bsp_tjc_cmd("} {
		if !strings.Contains(hal, want) {
			t.Errorf("bsp_hal.h missing %q", want)
		}
	}
	mainC := files["Core/Src/main.c"]
	for _, want := range []string{`bsp_uart_init("USART1", 115200, "PA9", "PA10")`, `bsp_vision_range_poll("USART1"`, `bsp_tjc_num("USART2", "x0"`} {
		if !strings.Contains(mainC, want) {
			t.Errorf("Keil main.c missing %q", want)
		}
	}
	foundUV := false
	for path, content := range files {
		if strings.HasSuffix(path, ".uvprojx") {
			foundUV = true
			for _, src := range []string{"bsp_vision.c", "bsp_tjc.c", "bsp_key.c"} {
				if !strings.Contains(content, src) {
					t.Errorf("Keil project %s does not list %s", path, src)
				}
			}
		}
	}
	if !foundUV {
		t.Fatal("Keil export has no .uvprojx")
	}
}

func TestMonocularRangeRuntimeBehavior(t *testing.T) {
	gccInfo := findCompiler("gcc")
	if gccInfo == nil {
		t.Skip("gcc not available")
	}
	gcc := gccInfo.Path
	p := buildPresetTemplateProject("monocular-range-maixcam-tjc")
	if p == nil {
		t.Fatal("template build failed")
	}
	gp := GenerateProject(p)
	dir := t.TempDir()
	writeGeneratedProject(t, dir, gp)

	harness := `#include "tile_hal.h"
#include <stdio.h>
#include <string.h>

static const char *g_feed = "";
static int g_feed_len = 0;
static int g_feed_pos = 0;
static uint8_t g_tx[256];
static int g_tx_len = 0;

int tile_uart_recv(const char *instance, uint8_t *buf, int max_len)
{
    (void)instance;
    if (!buf || max_len <= 0 || g_feed_pos >= g_feed_len) return 0;
    buf[0] = (uint8_t)g_feed[g_feed_pos++];
    return 1;
}

void tile_uart_send_bytes(const char *instance, const uint8_t *data, int len)
{
    (void)instance;
    if (!data || len <= 0) return;
    if (g_tx_len + len > (int)sizeof(g_tx)) len = (int)sizeof(g_tx) - g_tx_len;
    if (len > 0) memcpy(g_tx + g_tx_len, data, (size_t)len);
    g_tx_len += len;
}

static void feed(const char *s)
{
    g_feed = s;
    g_feed_len = (int)strlen(s);
    g_feed_pos = 0;
}

static void reset_tx(void)
{
    g_tx_len = 0;
    memset(g_tx, 0, sizeof(g_tx));
}

static int expect_tx(const char *name, const uint8_t *want, int want_len)
{
    if (g_tx_len != want_len || memcmp(g_tx, want, (size_t)want_len) != 0) {
        printf("FAIL %s: got len=%d [", name, g_tx_len);
        for (int i = 0; i < g_tx_len; i++) printf("%02X ", g_tx[i]);
        printf("] want len=%d\n", want_len);
        return 1;
    }
    return 0;
}

int main(void)
{
    int fails = 0;
    int d = -1, w = -1, h = -1, ok = 0;

    feed("noise$D:21");
    ok = tile_vision_range_poll("USART1", &d, &w, &h);
    if (ok != 0 || d != -1 || w != -1 || h != -1) { printf("FAIL split step1 ok=%d d=%d w=%d h=%d\n", ok, d, w, h); fails++; }

    feed("25,W:12");
    ok = tile_vision_range_poll("USART1", &d, &w, &h);
    if (ok != 0 || d != -1) { printf("FAIL split step2 ok=%d d=%d\n", ok, d); fails++; }

    feed("0,H:80#\r\n");
    ok = tile_vision_range_poll("USART1", &d, &w, &h);
    if (ok != 1 || d != 2125 || w != 120 || h != 80) { printf("FAIL split step3 ok=%d d=%d w=%d h=%d\n", ok, d, w, h); fails++; }

    feed("$D:-1,W:10,H:10#$D:0,W:0,H:0#$D:9999999,W:10,H:10#$D:10,W:0,H:5#");
    ok = tile_vision_range_poll("USART1", &d, &w, &h);
    if (ok != 0 || d != 2125 || w != 120 || h != 80) { printf("FAIL invalid ok=%d d=%d w=%d h=%d\n", ok, d, w, h); fails++; }

    feed("junk$D:2500,W:200,H:150#$D:3000,W:300,H:200#");
    ok = tile_vision_range_poll("USART1", &d, &w, &h);
    if (ok != 1 || d != 2500 || w != 200 || h != 150) { printf("FAIL sticky first ok=%d d=%d w=%d h=%d\n", ok, d, w, h); fails++; }
    ok = tile_vision_range_poll("USART1", &d, &w, &h);
    if (ok != 1 || d != 3000 || w != 300 || h != 200) { printf("FAIL sticky second ok=%d d=%d w=%d h=%d\n", ok, d, w, h); fails++; }
    ok = tile_vision_range_poll("USART1", &d, &w, &h);
    if (ok != 0 || d != 3000 || w != 300 || h != 200) { printf("FAIL sticky end ok=%d d=%d w=%d h=%d\n", ok, d, w, h); fails++; }

    reset_tx();
    tile_tjc_text("USART2", "t2", "Square");
    {
        const uint8_t want[] = { 't','2','.','t','x','t','=','"','S','q','u','a','r','e','"',0xFF,0xFF,0xFF };
        fails += expect_tx("tjc text", want, (int)sizeof(want));
    }
    reset_tx();
    tile_tjc_num("USART2", "x0", 2125);
    {
        const uint8_t want[] = { 'x','0','.','v','a','l','=','2','1','2','5',0xFF,0xFF,0xFF };
        fails += expect_tx("tjc num x0", want, (int)sizeof(want));
    }
    reset_tx();
    tile_tjc_num("USART2", "n0", 21);
    {
        const uint8_t want[] = { 'n','0','.','v','a','l','=','2','1',0xFF,0xFF,0xFF };
        fails += expect_tx("tjc num n0", want, (int)sizeof(want));
    }
    reset_tx();
    tile_tjc_pic("USART2", "p0", 1);
    {
        const uint8_t want[] = { 'p','0','.','p','i','c','=','1',0xFF,0xFF,0xFF };
        fails += expect_tx("tjc pic", want, (int)sizeof(want));
    }
    reset_tx();
    tile_tjc_cmd("USART2", "page 0");
    {
        const uint8_t want[] = { 'p','a','g','e',' ','0',0xFF,0xFF,0xFF };
        fails += expect_tx("tjc cmd", want, (int)sizeof(want));
    }
    reset_tx();
    tile_tjc_text("USART2", "t2", "A\"B");
    {
        const uint8_t want[] = { 't','2','.','t','x','t','=','"','A','\\','"','B','"',0xFF,0xFF,0xFF };
        fails += expect_tx("tjc escape", want, (int)sizeof(want));
    }

    if (fails == 0) printf("ALL PASS\n");
    return fails == 0 ? 0 : 1;
}
`
	harnessPath := filepath.Join(dir, "range_harness.c")
	if err := os.WriteFile(harnessPath, []byte(harness), 0o644); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(dir, "range_harness.exe")
	cmd := exec.Command(gcc, "-std=c11", "-Wall", "-Wextra", "-Werror", "-ICore/Inc",
		"Core/Src/tile_vision.c", "Core/Src/tile_tjc.c", "range_harness.c", "-o", out)
	cmd.Dir = dir
	if dump, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("harness compile failed: %v\n%s", err, string(dump))
	}
	run := exec.Command(out)
	run.Dir = dir
	dump, err := run.CombinedOutput()
	if err != nil {
		t.Fatalf("harness run failed: %v\n%s", err, string(dump))
	}
	if !strings.Contains(string(dump), "ALL PASS") {
		t.Fatalf("harness output missing ALL PASS:\n%s", string(dump))
	}
}

func TestMonocularRangeProjectFileRoundTrip(t *testing.T) {
	p := buildPresetTemplateProject("monocular-range-maixcam-tjc")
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
	if decoded.TotalBlocks() != p.TotalBlocks() || len(decoded.Variables) != len(p.Variables) {
		t.Fatalf("round trip blocks/vars = %d/%d, want %d/%d",
			decoded.TotalBlocks(), len(decoded.Variables), p.TotalBlocks(), len(p.Variables))
	}
	seen := map[string]bool{}
	for _, r := range decoded.Routines {
		for _, b := range r.Blocks {
			seen[b.Type] = true
		}
	}
	for _, want := range []string{"vision.range_parse", "tjc.text", "tjc.num", "tjc.pic", "tjc.command"} {
		if !seen[want] {
			t.Errorf("round trip lost block type %s", want)
		}
	}
}

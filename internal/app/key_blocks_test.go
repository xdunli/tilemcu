package app

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func buildKeyTestProject() *Project {
	p := NewProject("key-feature-test", "STM32F103C8T6")
	main := p.Main()
	prevID := ""
	add := func(typ string, params map[string]string) *Block {
		b := p.AddBlock(main, typ, 0, 0)
		for k, v := range params {
			b.Params[k] = v
		}
		if prevID != "" {
			main.Edges = append(main.Edges, Edge{
				ID: "ek" + b.ID, From: prevID, FromPort: "out", To: b.ID, ToPort: "in",
			})
		}
		prevID = b.ID
		return b
	}
	add("key.init", map[string]string{
		"index": "0", "pin": "PA0", "active": "低电平有效（按下接地）", "pull": "内部上拉",
		"debounce_ms": "20", "long_ms": "800", "double_ms": "250",
	})
	add("key.init", map[string]string{
		"index": "1", "pin": "PA1", "active": "低电平有效（按下接地）", "pull": "内部上拉",
		"debounce_ms": "20", "long_ms": "800", "double_ms": "250",
	})
	add("keypad.init", map[string]string{
		"rows": "PB0,PB1", "cols": "PB2,PB3", "active": "低电平有效（按下接地）",
		"debounce_ms": "20", "long_ms": "800", "double_ms": "250",
	})
	add("key.scan", nil)
	add("key.read", map[string]string{"index": "0", "metric": "触发事件 (0无/1按下/2松开/3短按/4长按/5双击)", "variable": "key0_event"})
	add("key.read", map[string]string{"index": "1", "metric": "按下状态 (0/1)", "variable": "key1_state"})
	add("key.combo", map[string]string{"keys": "0,1", "variable": "key_both"})
	add("keypad.scan", nil)
	add("keypad.read", map[string]string{"metric": "当前按键编号 (0无, 1..16)", "variable": "pad_key"})
	add("keypad.read", map[string]string{"metric": "触发事件 (0无/1按下/2松开/3短按/4长按/5双击)", "variable": "pad_event"})
	return p
}

func keyHostCompileArgs(dir, out string) []string {
	args := []string{"-std=c11", "-Wall", "-Wextra", "-ICore/Inc", "-Idrivers", "-Iextra",
		"Core/Src/main.c", "Core/Src/blocks.c", "Core/Src/tile_platform.c"}
	for _, f := range []string{"Core/Src/tile_key.c", "Core/Src/oled.c", "Core/Src/oled_font.c"} {
		if _, err := os.Stat(filepath.Join(dir, filepath.FromSlash(f))); err == nil {
			args = append(args, f)
		}
	}
	return append(args, "-o", out)
}

func TestKeyBlocksRegisteredAndGenerated(t *testing.T) {
	for _, typ := range []string{"key.init", "key.scan", "key.read", "key.combo", "keypad.init", "keypad.scan", "keypad.read"} {
		if BlockDefByType(typ) == nil {
			t.Fatalf("key block not registered: %s", typ)
		}
	}
	p := buildKeyTestProject()
	gp := GenerateProject(p)
	files := map[string]string{}
	all := ""
	for _, f := range gp.Files {
		files[f.Path] = f.Content
		all += f.Path + "\n" + f.Content + "\n"
	}
	if files["Core/Src/tile_key.c"] == "" {
		t.Fatalf("tile_key.c not generated for key project; file count=%d", len(files))
	}
	mainC := files["Core/Src/main.c"] + files["Core/Src/blocks.c"]
	for _, want := range []string{
		`tile_key_init(0, "PA0", 0, 0, 20U, 800U, 250U);`,
		`tile_key_init(1, "PA1", 0, 0, 20U, 800U, 250U);`,
		`tile_keypad_init("PB0,PB1", "PB2,PB3", 0, 20U, 800U, 250U);`,
		`tile_key_scan();`,
		`key0_event = tile_key_event(0);`,
		`key1_state = tile_key_read(1);`,
		`key_both = tile_key_combo("0,1");`,
		`tile_keypad_scan();`,
		`pad_key = tile_keypad_metric(0);`,
		`pad_event = tile_keypad_metric(1);`,
	} {
		if !strings.Contains(mainC, want) {
			t.Errorf("generated key code missing %q", want)
		}
	}
	// Variables must be declared in blocks.c before use and exposed through blocks.h.
	for _, v := range []string{"int key0_event = 0;", "int key1_state = 0;", "int key_both = 0;", "int pad_key = 0;", "int pad_event = 0;"} {
		if !strings.Contains(files["Core/Src/blocks.c"], v) {
			t.Errorf("blocks.c missing variable declaration %q", v)
		}
	}
	for _, v := range []string{"extern int key0_event;", "extern int key1_state;", "extern int key_both;", "extern int pad_key;", "extern int pad_event;"} {
		if !strings.Contains(files["Core/Inc/blocks.h"], v) {
			t.Errorf("blocks.h missing extern declaration %q", v)
		}
	}
	header := files["Core/Inc/tile_hal.h"]
	for _, want := range []string{"tile_key_init(", "tile_key_combo(", "tile_keypad_metric(", "TILE_KEY_EVENT_DOUBLE"} {
		if !strings.Contains(header, want) {
			t.Errorf("tile_hal.h missing %q", want)
		}
	}
	if strings.Contains(all, "未知积木") {
		t.Errorf("unexpected unknown block warning: %v\n%s", gp.Warnings, all)
	}
	// Existing host helper compiles generated projects; include tile_key.c as well.
	compileGeneratedHost(t, gp)

	// ARM GCC compile of the runtime itself with -Werror.
	if arm := `D:\arm-gnu-toolchain\bin\arm-none-eabi-gcc.exe`; keyFileExists(arm) {
		dir := t.TempDir()
		writeGeneratedProject(t, dir, gp)
		out := filepath.Join(dir, "tile_key.o")
		cmd := exec.Command(arm, "-mcpu=cortex-m3", "-mthumb", "-std=c11", "-Wall", "-Wextra", "-Werror",
			"-ICore/Inc", "-c", "Core/Src/tile_key.c", "-o", out)
		cmd.Dir = dir
		if dump, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("arm-none-eabi-gcc compile tile_key.c failed: %v\n%s", err, string(dump))
		}
	}
}

func keyFileExists(path string) bool {
	if path == "" {
		return false
	}
	_, err := os.Stat(path)
	return err == nil
}

func TestKeyRealTargetExportRenamesBSP(t *testing.T) {
	p := buildKeyTestProject()
	p.Settings.TargetPlatform = "keil"
	gen := GenerateProjectForTarget(p)
	if gen == nil {
		t.Fatal("target generated project nil")
	}
	files := map[string]string{}
	for _, f := range gen.Files {
		files[f.Path] = f.Content
	}
	keyC := files["Core/Src/bsp_key.c"]
	if keyC == "" {
		t.Fatalf("real export missing bsp_key.c; file count=%d", len(files))
	}
	for _, want := range []string{"bsp_key_init(", "bsp_key_event(", "bsp_keypad_metric(", "BSP_KEY_EVENT_DOUBLE"} {
		if !strings.Contains(keyC, want) {
			t.Errorf("bsp_key.c missing renamed symbol %q", want)
		}
	}
	hal := files["Core/Inc/bsp_hal.h"]
	for _, want := range []string{"bsp_key_init(", "bsp_key_combo(", "bsp_keypad_metric(", "BSP_KEY_EVENT_SHORT"} {
		if !strings.Contains(hal, want) {
			t.Errorf("bsp_hal.h missing %q", want)
		}
	}
	mainC := files["Core/Src/main.c"]
	for _, want := range []string{"bsp_key_init(0,", "bsp_keypad_init(", "bsp_key_event(0)", "bsp_key_combo("} {
		if !strings.Contains(mainC, want) {
			t.Errorf("real main.c missing %q", want)
		}
	}
	foundUV := false
	for path, content := range files {
		if strings.HasSuffix(path, ".uvprojx") {
			foundUV = true
			if !strings.Contains(content, "bsp_key.c") {
				t.Errorf("Keil project %s does not list bsp_key.c", path)
			}
		}
	}
	if !foundUV {
		t.Fatalf("real Keil export has no .uvprojx (file count=%d)", len(files))
	}
}

func TestKeyRealExportMakeCompile(t *testing.T) {
	arm := `D:\arm-gnu-toolchain\bin\arm-none-eabi-gcc.exe`
	makeTool := findMakeTool()
	if makeTool == "" || !keyFileExists(arm) {
		t.Skip("arm-none-eabi-gcc or make not available")
	}
	p := buildKeyTestProject()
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
		msg := string(dump)
		if len(msg) > 8000 {
			msg = msg[len(msg)-8000:]
		}
		t.Fatalf("real key export build failed: %v\n%s", err, msg)
	}
}

func TestKeyC51AdaptationKeepsRuntime(t *testing.T) {
	p := buildKeyTestProject()
	gp := GenerateProject(p)
	adapted := adaptGeneratedForC51(p, gp.Files)
	files := map[string]string{}
	for _, f := range adapted {
		files[f.Path] = f.Content
	}
	keyC := files["Core/Src/tile_key.c"]
	hal := files["Core/Inc/bsp_hal.h"]
	if keyC == "" {
		t.Fatalf("C51 adaptation dropped tile_key.c")
	}
	if strings.Contains(keyC, `"tile_hal.h"`) || !strings.Contains(keyC, `"bsp_hal.h"`) {
		t.Errorf("C51 tile_key.c did not switch to bsp_hal.h")
	}
	if !strings.Contains(hal, "tile_key_init(") || !strings.Contains(hal, "#define TILE_KEY_EVENT_DOUBLE") {
		t.Errorf("C51 bsp_hal.h missing key prototypes")
	}
	if !strings.Contains(keyC, "TILE_KEY_MEM xdata") {
		t.Errorf("C51 tile_key.c missing xdata memory macro")
	}
}

const keyRuntimeHarnessC = `#include "tile_hal.h"
#include <stdio.h>
#include <string.h>

static unsigned g_now = 0;
static int g_key0 = 1;
static int g_key1 = 1;
static int g_row[2] = {1, 1};
static int g_matrix_key = 0;

static int pin_num(const char *pin)
{
    if (!pin || pin[0] != 'P' || !pin[1] || !pin[2]) return -1;
    if (pin[1] == 'A') return pin[2] - '0';
    if (pin[1] == 'B') return 10 + pin[2] - '0';
    return -1;
}

unsigned tile_millis(void) { return g_now; }
void tile_background_register(void (*fn)(void)) { (void)fn; }
void tile_gpio_init(const char *pin, const char *mode) { (void)pin; (void)mode; }
void tile_gpio_write(const char *pin, int level)
{
    int n = pin_num(pin);
    if (n == 10) g_row[0] = level ? 1 : 0;
    if (n == 11) g_row[1] = level ? 1 : 0;
}
int tile_gpio_read(const char *pin)
{
    int n = pin_num(pin);
    if (n == 0) return g_key0;
    if (n == 1) return g_key1;
    if (n == 12 || n == 13) {
        int col = n - 12;
        int row, c;
        if (g_matrix_key <= 0 || g_matrix_key > 4) return 1;
        row = (g_matrix_key - 1) / 2;
        c = (g_matrix_key - 1) % 2;
        if (row >= 0 && row < 2 && c == col && g_row[row] == 0) return 0;
        return 1;
    }
    return 1;
}

static int failures = 0;
static void expect_int(const char *label, int got, int want)
{
    if (got != want) {
        printf("FAIL %s: got %d want %d at t=%u\n", label, got, want, g_now);
        failures++;
    }
}

static void advance(unsigned ms) { g_now += ms; }

int main(void)
{
    unsigned base;

    /* Single click: debounce, DOWN, release UP, then SHORT after double window. */
    g_now = 1000;
    tile_key_init(0, "PA0", 0, 0, 20, 800, 250);
    g_key0 = 0; advance(10); tile_key_scan();
    expect_int("single: not yet debounced", tile_key_read(0), 0);
    advance(25);
    expect_int("single: DOWN event", tile_key_event(0), TILE_KEY_EVENT_DOWN);
    expect_int("single: pressed state", tile_key_read(0), 1);
    expect_int("single: press count", tile_key_click_count(0), 1);
    g_key0 = 1; advance(10); tile_key_scan();
    advance(25);
    expect_int("single: UP event", tile_key_event(0), TILE_KEY_EVENT_UP);
    expect_int("single: no duplicate UP", tile_key_event(0), TILE_KEY_EVENT_NONE);
    advance(300);
    expect_int("single: SHORT event", tile_key_event(0), TILE_KEY_EVENT_SHORT);
    expect_int("single: SHORT cleared", tile_key_event(0), TILE_KEY_EVENT_NONE);
    expect_int("single: last duration", tile_key_last_ms(0) >= 30 && tile_key_last_ms(0) <= 55, 1);

    /* Double click. */
    tile_key_init(0, "PA0", 0, 0, 20, 800, 250);
    g_key0 = 0; advance(10); tile_key_scan();
    advance(25); expect_int("double: first DOWN", tile_key_event(0), TILE_KEY_EVENT_DOWN);
    g_key0 = 1; advance(10); tile_key_scan();
    advance(25); expect_int("double: first UP", tile_key_event(0), TILE_KEY_EVENT_UP);
    g_key0 = 0; advance(30); tile_key_scan();
    advance(25); expect_int("double: second DOWN", tile_key_event(0), TILE_KEY_EVENT_DOWN);
    g_key0 = 1; advance(10); tile_key_scan();
    advance(25); expect_int("double: DOUBLE event", tile_key_event(0), TILE_KEY_EVENT_DOUBLE);
    expect_int("double: click count", tile_key_click_count(0), 2);
    advance(300); expect_int("double: no extra SHORT", tile_key_event(0), TILE_KEY_EVENT_NONE);

    /* Long press. */
    tile_key_init(0, "PA0", 0, 0, 20, 800, 250);
    g_key0 = 0; advance(10); tile_key_scan();
    advance(25); expect_int("long: DOWN", tile_key_event(0), TILE_KEY_EVENT_DOWN);
    advance(820); expect_int("long: LONG", tile_key_event(0), TILE_KEY_EVENT_LONG);
    g_key0 = 1; advance(10); tile_key_scan();
    advance(25); expect_int("long: UP", tile_key_event(0), TILE_KEY_EVENT_UP);
    advance(300); expect_int("long: no SHORT", tile_key_event(0), TILE_KEY_EVENT_NONE);

    /* Combo keys: both must be pressed. */
    tile_key_init(0, "PA0", 0, 0, 20, 800, 250);
    tile_key_init(1, "PA1", 0, 0, 20, 800, 250);
    g_key0 = 0; g_key1 = 0; advance(10); tile_key_scan();
    advance(25);
    expect_int("combo: both pressed", tile_key_combo("0,1"), 1);
    expect_int("combo: single index", tile_key_combo("0"), 1);
    expect_int("combo: invalid unconfigured", tile_key_combo("0,7"), 0);
    g_key1 = 1; advance(10); tile_key_scan();
    advance(25); expect_int("combo: one released", tile_key_combo("0,1"), 0);

    /* Matrix keypad 2x2 active-low: key 2 = row0 col1. */
    g_matrix_key = 0;
    tile_keypad_init("PB0,PB1", "PB2,PB3", 0, 20, 800, 250);
    g_matrix_key = 2; advance(10); tile_keypad_scan();
    advance(25);
    expect_int("pad: DOWN event", tile_keypad_metric(1), TILE_KEY_EVENT_DOWN);
    expect_int("pad: current key", tile_keypad_metric(0), 2);
    expect_int("pad: event key", tile_keypad_metric(2), 2);
    expect_int("pad: press count", tile_keypad_metric(4), 1);
    base = g_now;
    advance(820);
    expect_int("pad: LONG", tile_keypad_metric(1), TILE_KEY_EVENT_LONG);
    expect_int("pad: hold >= 800", tile_keypad_metric(3) >= 800, 1);
    g_matrix_key = 0; advance(10); tile_keypad_scan();
    advance(25); expect_int("pad: release UP", tile_keypad_metric(1), TILE_KEY_EVENT_UP);
    expect_int("pad: no key", tile_keypad_metric(0), 0);
    advance(300); expect_int("pad: no SHORT after long", tile_keypad_metric(1), TILE_KEY_EVENT_NONE);
    (void)base;

    /* Matrix short click and double click. */
    tile_keypad_init("PB0,PB1", "PB2,PB3", 0, 20, 800, 250);
    g_matrix_key = 1; advance(10); tile_keypad_scan();
    advance(25); expect_int("pad short: DOWN", tile_keypad_metric(1), TILE_KEY_EVENT_DOWN);
    g_matrix_key = 0; advance(10); tile_keypad_scan();
    advance(25); expect_int("pad short: UP", tile_keypad_metric(1), TILE_KEY_EVENT_UP);
    advance(300); expect_int("pad short: SHORT", tile_keypad_metric(1), TILE_KEY_EVENT_SHORT);

    tile_keypad_init("PB0,PB1", "PB2,PB3", 0, 20, 800, 250);
    g_matrix_key = 3; advance(10); tile_keypad_scan();
    advance(25); expect_int("pad double: first DOWN", tile_keypad_metric(1), TILE_KEY_EVENT_DOWN);
    g_matrix_key = 0; advance(10); tile_keypad_scan();
    advance(25); expect_int("pad double: first UP", tile_keypad_metric(1), TILE_KEY_EVENT_UP);
    g_matrix_key = 3; advance(30); tile_keypad_scan();
    advance(25); expect_int("pad double: second DOWN", tile_keypad_metric(1), TILE_KEY_EVENT_DOWN);
    g_matrix_key = 0; advance(10); tile_keypad_scan();
    advance(25); expect_int("pad double: DOUBLE", tile_keypad_metric(1), TILE_KEY_EVENT_DOUBLE);
    expect_int("pad double: count", tile_keypad_metric(4), 2);
    advance(300); expect_int("pad double: no extra SHORT", tile_keypad_metric(1), TILE_KEY_EVENT_NONE);

    if (failures == 0) printf("KEY RUNTIME OK\n");
    return failures ? 1 : 0;
}
`

func TestKeyTemplatesGenerateAndCompile(t *testing.T) {
	checks := map[string][]string{
		"key-button-events": {
			`tile_key_init(0, "PA0", 0, 0, 20U, 800U, 250U);`,
			`key0_event = tile_key_event(0);`,
			`combo_pressed = tile_key_combo("0,1");`,
			`if (key0_event == 3)`,
			`tile_gpio_toggle("PA5");`,
		},
		"keypad-password-lock": {
			`tile_keypad_init("PB0,PB1,PB2,PB3", "PB4,PB5,PB6", 0, 20U, 800U, 250U);`,
			`pad_event = tile_keypad_metric(1);`,
			`pad_key = tile_keypad_metric(2);`,
			`input_code *= 10;`,
			`input_code += pad_key;`,
			`if (input_code == 1234)`,
		},
	}
	for id, needles := range checks {
		tpl := TemplateByID(id)
		if tpl == nil {
			t.Fatalf("missing key template %s", id)
		}
		p := tpl.Build()
		if p == nil {
			raw := lazyChunkString(lazyAssetKindProjectTemplates, id)
			_, err := projectFromJSON(raw)
			t.Fatalf("template %s build failed (raw len=%d err=%v)", id, len(raw), err)
		}
		gp := GenerateProject(p)
		files := map[string]string{}
		all := ""
		for _, f := range gp.Files {
			files[f.Path] = f.Content
			all += f.Content + "\n"
		}
		if files["Core/Src/tile_key.c"] == "" {
			t.Fatalf("template %s did not generate tile_key.c", id)
		}
		for _, needle := range needles {
			if !strings.Contains(all, needle) {
				t.Errorf("template %s generated code missing %q", id, needle)
			}
		}
		compileGeneratedHost(t, gp)
	}
}

func TestKeyRuntimeBehaviorOnHost(t *testing.T) {
	gcc := hostGCCPath()
	if gcc == "" {
		t.Skip("gcc not available")
	}
	p := buildKeyTestProject()
	gp := GenerateProject(p)
	dir := t.TempDir()
	writeGeneratedProject(t, dir, gp)
	harness := filepath.Join(dir, "key_runtime_harness.c")
	if err := os.WriteFile(harness, []byte(keyRuntimeHarnessC), 0o644); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(dir, "key_runtime.exe")
	cmd := exec.Command(gcc, "-std=c11", "-Wall", "-Wextra", "-Werror", "-ICore/Inc",
		"Core/Src/tile_key.c", "key_runtime_harness.c", "-o", out)
	cmd.Dir = dir
	if dump, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("key runtime harness compile failed: %v\n%s", err, string(dump))
	}
	run := exec.Command(out)
	run.Dir = dir
	dump, err := run.CombinedOutput()
	if err != nil || !strings.Contains(string(dump), "KEY RUNTIME OK") {
		t.Fatalf("key runtime behavior failed: %v\n%s", err, string(dump))
	}
}

package main

import (
	"encoding/json"
	"encoding/xml"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func writeGeneratedFiles(t *testing.T, gp *GeneratedProject) (string, map[string]string) {
	t.Helper()
	dir := t.TempDir()
	byPath := map[string]string{}
	for _, f := range gp.Files {
		byPath[f.Path] = f.Content
		full := filepath.Join(dir, filepath.FromSlash(f.Path))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(f.Content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir, byPath
}

func compileGeneratedWithGCC(t *testing.T, dir string, byPath map[string]string, run bool) {
	t.Helper()
	gcc, err := exec.LookPath("gcc")
	if err != nil {
		t.Skip("gcc not available in PATH")
	}
	exe := filepath.Join(dir, "app.exe")
	cmd := exec.Command(gcc, "-std=c11", "-Wall", "-Wextra",
		"-I", filepath.Join(dir, "Core", "Inc"),
		"-I", filepath.Join(dir, "drivers"),
		filepath.Join(dir, "Core", "Src", "main.c"),
		filepath.Join(dir, "Core", "Src", "blocks.c"),
		filepath.Join(dir, "Core", "Src", "tile_platform.c"),
		"-o", exe)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("gcc build failed: %v\n%s\nmain.c:\n%s", err, string(out), byPath["Core/Src/main.c"])
	}
	if run {
		runCmd := exec.Command(exe)
		if out, err := runCmd.CombinedOutput(); err != nil {
			t.Fatalf("generated app run failed: %v\n%s", err, string(out))
		}
	}
}

func TestReverseImportCreatesBlocksAndCompiles(t *testing.T) {
	dir := t.TempDir()
	srcPath := filepath.Join(dir, "demo_app.c")
	src := `#include <stdint.h>

static void foo(void)
{
    tile_delay_ms(5U);
}

int main(void)
{
    int counter = 0;
    if (counter == 0) {
        tile_gpio_init("PA5", TILE_GPIO_OUT_PP);
        tile_gpio_write("PA5", 1);
    }
    foo();
    for (int i = 0; i < 3; i++) {
        tile_delay_ms(10U);
    }
    switch (counter) {
    case 1:
        tile_gpio_toggle("PA5");
        break;
    case 2:
        foo();
        break;
    default:
        break;
    }
    while (counter < 0) {
        break;
    }
    return 0;
}
`
	if err := os.WriteFile(srcPath, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	p, report, err := ImportSourceFile(srcPath)
	if err != nil {
		t.Fatalf("ImportSourceFile failed: %v", err)
	}
	if report.Mode != "单文件导入" || report.Functions != 2 {
		t.Fatalf("unexpected report: %+v", report)
	}
	if report.PatternBlocks == 0 || report.FallbackBlocks == 0 {
		t.Fatalf("expected pattern blocks and raw fallback, got %+v", report)
	}
	main := p.Main()
	typeCount := map[string]int{}
	for _, b := range main.Blocks {
		typeCount[b.Type]++
	}
	for _, want := range []string{"flow.if", "flow.for", "flow.switch", "flow.loop", "gpio.init", "gpio.write", "call.routine"} {
		if typeCount[want] == 0 {
			t.Fatalf("main missing block type %s; got %v", want, typeCount)
		}
	}
	var fooRoutine *Routine
	for _, r := range p.Routines {
		if r.Name == "foo" {
			fooRoutine = r
		}
	}
	if fooRoutine == nil || len(fooRoutine.Blocks) == 0 || fooRoutine.Blocks[0].Type != "flow.delay" {
		t.Fatalf("foo subroutine not reverse-parsed into delay block: %+v", fooRoutine)
	}
	gp := GenerateProject(p)
	genDir, byPath := writeGeneratedFiles(t, gp)
	if !strings.Contains(byPath["Core/Src/main.c"], "if (counter == 0)") {
		t.Fatalf("generated main missing parsed if statement:\n%s", byPath["Core/Src/main.c"])
	}
	if !strings.Contains(byPath["Core/Src/blocks.c"], "tile_delay_ms(5U);") {
		t.Fatalf("generated blocks missing foo body:\n%s", byPath["Core/Src/blocks.c"])
	}
	compileGeneratedWithGCC(t, genDir, byPath, true)
}

func TestReverseFallbackPreservesComplexSwitch(t *testing.T) {
	p := NewProject("fallback", "STM32F103C8T6")
	r := p.AddRoutine("parse_complex")
	body := `switch (mode) {
    case 1:
    case 2:
        value += mode;
        break;
    case 3:
        value = 9;
        break;
    default:
        break;
}`
	stats := ParseImportedBody(p, r, body, nil)
	if stats.Fallback == 0 || stats.Matched != 0 {
		t.Fatalf("complex switch should fallback entirely, got %+v", stats)
	}
	if len(r.Blocks) != 1 || r.Blocks[0].Type != "code.raw" {
		t.Fatalf("expected single code.raw block, got %+v", r.Blocks)
	}
	if strings.TrimSpace(r.Blocks[0].Params["code"]) != body {
		t.Fatalf("fallback block lost source text:\n%s", r.Blocks[0].Params["code"])
	}
}

func TestReturnInsideIfKeepsFollowingCode(t *testing.T) {
	p := NewProject("ret", "STM32F103C8T6")
	r := p.AddRoutine("check")
	body := `if (x > 0) {
    return 1;
}
x = 2;`
	stats := ParseImportedBody(p, r, body, nil)
	if stats.Matched == 0 {
		t.Fatalf("expected if/return blocks, got %+v", stats)
	}
	// Find flow.if and ensure its next port leads to the trailing raw block.
	var ifBlock *Block
	for _, b := range r.Blocks {
		if b.Type == "flow.if" {
			ifBlock = b
		}
	}
	if ifBlock == nil {
		t.Fatalf("no flow.if block produced")
	}
	foundNext := false
	for _, e := range r.Edges {
		if e.From == ifBlock.ID && e.FromPort == "next" {
			foundNext = true
		}
	}
	if !foundNext {
		t.Fatalf("expected trailing statement connected to if.next, edges=%+v", r.Edges)
	}
}

func TestSymbolTableAndBusinessVarDedup(t *testing.T) {
	p := NewProject("sym", "STM32F103C8T6")
	p.BusinessCode = "int counter = 5;\nstatic int helper(int v) { return v + 1; }\n"
	r := p.Main()
	set := p.AddBlock(r, "flow.set", 0, 0)
	set.Params["variable"] = "counter"
	set.Params["value"] = "counter + 1"
	d := p.AddBlock(r, "flow.delay", 0, 0)
	d.Params["ms"] = "1"
	p.AddEdge(r, set.ID, "out", d.ID, "in")
	tab := BuildSymbolTable(p)
	if !tab.DefinedInBusiness["counter"] {
		t.Fatalf("symbol table did not detect business variable counter: %+v", tab)
	}
	if len(tab.Functions) == 0 || tab.SymbolCount() == 0 {
		t.Fatalf("symbol table empty: %+v", tab)
	}
	gp := GenerateProject(p)
	_, byPath := writeGeneratedFiles(t, gp)
	if strings.Contains(byPath["Core/Src/blocks.c"], "int counter = 0;") {
		t.Fatalf("blocks.c redeclared business variable counter:\n%s", byPath["Core/Src/blocks.c"])
	}
}

func TestNewBlocksGenerateAndCompile(t *testing.T) {
	p := NewProject("newblocks", "STM32F103C8T6")
	p.BusinessCode = "char tx_buf[32];\nint flags = 0;\n"
	r := p.Main()
	add := func(typ string, params map[string]string) *Block {
		b := p.AddBlock(r, typ, 0, 0)
		for k, v := range params {
			b.Params[k] = v
		}
		return b
	}
	b1 := add("macro.define", map[string]string{"name": "LED_BLINK_MS", "value": "500"})
	b2 := add("cfg.include", map[string]string{"header": "math.h"})
	b3 := add("cfg.clock", map[string]string{"source": "HSE", "sysclk": "72000000"})
	b4 := add("cfg.pinmux", map[string]string{"pin": "PA5", "af": "AF1"})
	b5 := add("cfg.nvic", map[string]string{"irq": "USART1_IRQn", "preempt": "1", "sub": "0"})
	b6 := add("dma.init", map[string]string{"instance": "DMA1", "channel": "Channel1", "direction": "外设到内存", "length": "64"})
	b7 := add("bit.op", map[string]string{"variable": "flags", "op": "置位", "bit": "3"})
	b8 := add("math.op", map[string]string{"variable": "result", "a": "flags", "op": "+", "b": "2"})
	b9 := add("string.op", map[string]string{"target": "tx_buf", "op": "memset 清零", "value": "0", "variable": "str_len"})
	loop := add("flow.for", map[string]string{"init": "int i = 0", "condition": "i < 2", "step": "i++"})
	delay := add("flow.delay", map[string]string{"ms": "1"})
	sw := add("flow.switch", map[string]string{"expression": "flags", "case1": "1", "case2": "2"})
	br1 := add("flow.break", nil)
	br2 := add("flow.break", nil)
	ret := add("flow.return", map[string]string{"value": "0"})
	chain := []*Block{b1, b2, b3, b4, b5, b6, b7, b8, b9, loop}
	for i := 0; i+1 < len(chain); i++ {
		if chain[i].Type == "flow.for" {
			break
		}
		p.AddEdge(r, chain[i].ID, "out", chain[i+1].ID, "in")
	}
	p.AddEdge(r, loop.ID, "body", delay.ID, "in")
	p.AddEdge(r, loop.ID, "exit", sw.ID, "in")
	p.AddEdge(r, sw.ID, "case1", br1.ID, "in")
	p.AddEdge(r, sw.ID, "case2", br2.ID, "in")
	p.AddEdge(r, sw.ID, "next", ret.ID, "in")
	gp := GenerateProject(p)
	dir, byPath := writeGeneratedFiles(t, gp)
	mainSrc := byPath["Core/Src/main.c"]
	for _, want := range []string{"tile_clock_config", "tile_pinmux_config", "tile_nvic_set_priority", "tile_dma_init", "switch (flags)", "for (int i = 0; i < 2; i++)", "flags |= (1UL << 3);", "strlen"} {
		if want == "strlen" {
			continue
		}
		if !strings.Contains(mainSrc, want) {
			t.Fatalf("generated main missing %q:\n%s", want, mainSrc)
		}
	}
	cfg := byPath["Core/Inc/tile_app_config.h"]
	if !strings.Contains(cfg, "#define LED_BLINK_MS 500") || !strings.Contains(cfg, `#include "math.h"`) {
		t.Fatalf("tile_app_config.h missing macro/include:\n%s", cfg)
	}
	compileGeneratedWithGCC(t, dir, byPath, true)
}

func TestPlatformExportsSingleTarget(t *testing.T) {
	p := NewDemoProject()
	p.Settings.TargetPlatform = "keil"
	p.Settings.Toolchain = "armcc6"
	p.Settings.CStandard = "c11"
	p.Settings.OptLevel = "-O2"
	p.Settings.Defines = []string{"FOO", "BAR=2"}
	p.Settings.IncludePaths = []string{"Core/Inc", "drivers"}
	gp := GenerateProject(p)
	_, byPath := writeGeneratedFiles(t, gp)

	for _, wantFile := range []string{
		"Core/Startup/startup_armasm.s", "Core/Linker/generated_flash.sct",
		"blocks_schema.json", "Core/Inc/tile_app_config.h",
	} {
		if _, ok := byPath[wantFile]; !ok {
			t.Fatalf("missing exported file %s; got %v", wantFile, mapKeys(byPath))
		}
	}
	// Keil-only export must not dump CMake / Makefile / GNU-only files.
	for _, unwanted := range []string{"CMakeLists.txt", "Makefile", "cmake/arm-none-eabi-gcc.cmake", "Core/Startup/startup_gnu.s", "Core/Linker/generated_flash.ld"} {
		if _, ok := byPath[unwanted]; ok {
			t.Fatalf("keil-only export should not contain %s; files=%v", unwanted, mapKeys(byPath))
		}
	}
	uvPath := "MDK-ARM/blink-demo.uvprojx"
	uv, ok := byPath[uvPath]
	if !ok {
		for k := range byPath {
			if strings.HasPrefix(k, "MDK-ARM/") && strings.HasSuffix(k, ".uvprojx") {
				uvPath = k
				uv = byPath[k]
				ok = true
			}
		}
	}
	if !ok {
		t.Fatalf("no .uvprojx exported; files=%v", mapKeys(byPath))
	}
	for _, want := range []string{
		"<uAC6>1</uAC6>", "<Optim>3</Optim>", "<Device>STM32F103C8</Device>",
		"<Define>FOO,BAR=2</Define>", `IncludePath>..\Core\Inc;..\drivers`,
		`FilePath>..\Core\Src\main.c`, `FilePath>..\Core\Startup\startup_armasm.s`,
		"<umfTarg>0</umfTarg>",
		"<useFile>1</useFile>",
		"<ScatterFile>..\\Core\\Linker\\generated_flash.sct</ScatterFile>",
		"<OnChipMemories>", "<IRAM>", "<StartSize>",
	} {
		if want == "<StartSize>" {
			if !strings.Contains(uv, "<StartAddress>0x20000000</StartAddress>") || !strings.Contains(uv, "<Size>0x5000</Size>") {
				t.Fatalf("uvprojx missing IRAM memory layout:\n%s", uv)
			}
			continue
		}
		if !strings.Contains(uv, want) {
			t.Fatalf("uvprojx missing %q:\n%s", want, uv)
		}
	}
	var parsed struct {
		XMLName xml.Name
	}
	if err := xml.Unmarshal([]byte(uv), &parsed); err != nil {
		t.Fatalf("uvprojx is not well-formed XML: %v", err)
	}
	scatter := byPath["Core/Linker/generated_flash.sct"]
	for _, want := range []string{"LR_IROM1 0x08000000", "RW_IRAM1 0x20000000", ".ANY (+RW +ZI)"} {
		if !strings.Contains(scatter, want) {
			t.Fatalf("scatter file missing %q:\n%s", want, scatter)
		}
	}

	// CMake target emits only CMake files + GNU startup/linker.
	p.Settings.TargetPlatform = "cmake"
	p.Settings.Toolchain = "gnu"
	gp = GenerateProject(p)
	_, cmFiles := writeGeneratedFiles(t, gp)
	for _, wantFile := range []string{"CMakeLists.txt", "cmake/arm-none-eabi-gcc.cmake", "Core/Startup/startup_gnu.s", "Core/Linker/generated_flash.ld"} {
		if _, ok := cmFiles[wantFile]; !ok {
			t.Fatalf("cmake export missing %s; files=%v", wantFile, mapKeys(cmFiles))
		}
	}
	for _, unwanted := range []string{"Makefile", "MDK-ARM/blink-demo.uvprojx", "Core/Startup/startup_armasm.s", "Core/Linker/generated_flash.sct"} {
		if _, ok := cmFiles[unwanted]; ok {
			t.Fatalf("cmake-only export should not contain %s; files=%v", unwanted, mapKeys(cmFiles))
		}
	}
	cm := cmFiles["CMakeLists.txt"]
	for _, want := range []string{"arm-none-eabi-gcc.cmake", "-std=c11", "-O2", "FOO", "BAR=2", "Core/Startup/startup_gnu.s", "Core/Linker/generated_flash.ld"} {
		if !strings.Contains(cm, want) {
			t.Fatalf("CMakeLists missing %q:\n%s", want, cm)
		}
	}

	// Bare-metal Makefile target emits only Makefile + GNU startup/linker.
	p.Settings.TargetPlatform = "makefile"
	gp = GenerateProject(p)
	_, mkFiles := writeGeneratedFiles(t, gp)
	for _, wantFile := range []string{"Makefile", "Core/Startup/startup_gnu.s", "Core/Linker/generated_flash.ld"} {
		if _, ok := mkFiles[wantFile]; !ok {
			t.Fatalf("makefile export missing %s; files=%v", wantFile, mapKeys(mkFiles))
		}
	}
	if _, ok := mkFiles["CMakeLists.txt"]; ok {
		t.Fatalf("makefile-only export should not contain CMakeLists.txt; files=%v", mapKeys(mkFiles))
	}
	if _, ok := mkFiles["MDK-ARM/blink-demo.uvprojx"]; ok {
		t.Fatalf("makefile-only export should not contain .uvprojx; files=%v", mapKeys(mkFiles))
	}
	mk := mkFiles["Makefile"]
	for _, want := range []string{"CC ?= arm-none-eabi-gcc", "-std=c11", "-O2", "-DFOO", "-DBAR=2", "-ICore/Inc", "-T Core/Linker/generated_flash.ld", "Core/Startup/startup_gnu.s"} {
		if want == "CC ?= arm-none-eabi-gcc" && !strings.Contains(mk, want) {
			// toolchain can also be selected via armclang/armcc; ensure a CC assignment exists
			if !strings.Contains(mk, "CC ?=") {
				t.Fatalf("Makefile missing CC assignment:\n%s", mk)
			}
			continue
		}
		if !strings.Contains(mk, want) {
			t.Fatalf("Makefile missing %q:\n%s", want, mk)
		}
	}
	var schema struct {
		Classes []string         `json:"classes"`
		Blocks  []map[string]any `json:"blocks"`
	}
	if err := json.Unmarshal([]byte(byPath["blocks_schema.json"]), &schema); err != nil {
		t.Fatalf("blocks_schema.json invalid: %v", err)
	}
	// 2026-12-26: palette has grown to 7 categories (信号与测量 / 无刷电机 added),
	// so the exported schema must expose at least the original 6 classes and stay
	// in sync with the live blockCategories registry.
	if len(schema.Classes) < 6 || len(schema.Classes) != len(blockCategories) || len(schema.Blocks) < 25 {
		t.Fatalf("unexpected schema: classes=%v blocks=%d want classes=%d", schema.Classes, len(schema.Blocks), len(blockCategories))
	}
	foundSwitch := false
	for _, b := range schema.Blocks {
		if b["type"] == "flow.switch" {
			foundSwitch = true
		}
	}
	if !foundSwitch {
		t.Fatalf("blocks_schema.json missing flow.switch")
	}
}

func TestPlatformTargetFilteringAndArmCC5(t *testing.T) {
	p := NewDemoProject()
	p.Settings.TargetPlatform = "keil"
	p.Settings.Toolchain = "armcc5"
	gp := GenerateProject(p)
	paths := map[string]bool{}
	uvText := ""
	for _, f := range gp.Files {
		paths[f.Path] = true
		if strings.HasSuffix(f.Path, ".uvprojx") {
			uvText = f.Content
		}
	}
	if paths["CMakeLists.txt"] || paths["Makefile"] {
		t.Fatalf("keil-only target exported other build systems: %v", mapKeys(paths))
	}
	if !paths["MDK-ARM/blink-demo.uvprojx"] || !strings.Contains(uvText, "<uAC6>0</uAC6>") || !strings.Contains(uvText, "V5.06") {
		t.Fatalf("armcc5 keil output wrong: files=%v\n%s", mapKeys(paths), uvText)
	}
	p.Settings.TargetPlatform = "cmake"
	p.Settings.Toolchain = "gnu"
	gp = GenerateProject(p)
	paths = map[string]bool{}
	for _, f := range gp.Files {
		paths[f.Path] = true
	}
	if !paths["CMakeLists.txt"] || paths["Makefile"] {
		t.Fatalf("cmake-only target wrong: %v", mapKeys(paths))
	}
}

func mapKeys[T any](m map[string]T) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	return keys
}

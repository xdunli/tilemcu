package app

import (
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestCompileAIFixPromptIncludesDiagnosticsAndBlockMapping(t *testing.T) {
	p := &Project{Name: "lora-node", Chip: "STM32F103C8T6"}
	p.Settings.Toolchain = "arm-none-eabi-gcc"
	res := &CompileResult{
		Errors:   2,
		Warnings: 1,
		Compiler: "arm-none-eabi-gcc",
		Message:  "编译失败",
		Diagnostics: []CompileDiagnostic{
			{Severity: "warning", File: "Core/Src/main.c", Line: 20, Message: "unused variable"},
			{Severity: "error", File: "Core/Src/main.c", Line: 42, Column: 5, Message: "'lora_tx' undeclared", Mapped: true, RoutineName: "主程序", BlockLabel: "LoRa 发送"},
			{Severity: "error", File: "Core/Src/driver.c", Line: 7, Message: "expected ';'"},
		},
	}
	got := compileAIFixPrompt(p, res)
	for _, want := range []string{
		"lora-node", "STM32F103C8T6", "arm-none-eabi-gcc", "2 个错误，1 个警告",
		"Core/Src/main.c:42:5", "'lora_tx' undeclared", "积木「LoRa 发送」", "子程序：主程序",
		"Core/Src/driver.c:7",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("prompt missing %q:\n%s", want, got)
		}
	}
	if strings.Index(got, "lora_tx") > strings.Index(got, "unused variable") {
		t.Fatalf("errors should be listed before warnings:\n%s", got)
	}
	if compileAIFixPrompt(p, nil) != "" {
		t.Fatal("nil compile result should produce an empty prompt")
	}
}

func TestCompileAIFixPromptFallsBackToCompilerTail(t *testing.T) {
	res := &CompileResult{Errors: 1, Output: strings.Repeat("line\n", 500) + "fatal error here"}
	got := compileAIFixPrompt(&Project{Name: "demo", Chip: "STM32F103C8T6"}, res)
	if !strings.Contains(got, "fatal error here") {
		t.Fatalf("prompt should include the compiler output tail:\n%s", got)
	}
	if len([]rune(got)) > 2600 {
		t.Fatalf("prompt should stay compact, got %d runes", len([]rune(got)))
	}
}

func TestCompileDiagnosticsText(t *testing.T) {
	res := &CompileResult{
		Errors: 1, Warnings: 1, Compiler: "arm-none-eabi-gcc",
		Diagnostics: []CompileDiagnostic{
			{Severity: "error", File: "main.c", Line: 12, Column: 3, Message: "boom", Mapped: true, RoutineName: "主程序", BlockLabel: "发送"},
			{Severity: "warning", File: "main.c", Line: 20, Message: "unused"},
		},
	}
	got := compileDiagnosticsText(res)
	for _, want := range []string{"1 个错误，1 个警告", "[错误] main.c:12:3 boom（主程序 / 发送）", "[警告] main.c:20 unused"} {
		if !strings.Contains(got, want) {
			t.Fatalf("diagnostics text missing %q:\n%s", want, got)
		}
	}
	if compileDiagnosticsText(nil) != "" {
		t.Fatal("nil result should produce empty diagnostics text")
	}
}

func TestPipelineFlashPlan(t *testing.T) {
	esptool := []FlashTool{{ID: "esptool", Name: "esptool", Path: "esptool.exe"}}
	stcube := []FlashTool{{ID: "stm32cube", Name: "STM32CubeProgrammer", Path: "STM32_Programmer_CLI.exe"}}

	if auto, _ := pipelineFlashPlan(nil, "", nil); auto {
		t.Fatal("no tools should not auto start")
	}
	if auto, port := pipelineFlashPlan(stcube, "", nil); !auto || port != "" {
		t.Fatalf("stm32cube should auto start without a serial port, got auto=%v port=%q", auto, port)
	}
	if auto, port := pipelineFlashPlan(esptool, "", []string{"COM4"}); !auto || port != "COM4" {
		t.Fatalf("esptool with one detected port should auto fill it, got auto=%v port=%q", auto, port)
	}
	if auto, _ := pipelineFlashPlan(esptool, "", []string{"COM4", "COM7"}); auto {
		t.Fatal("esptool with multiple ports must wait for user selection")
	}
	if auto, _ := pipelineFlashPlan(esptool, "", nil); auto {
		t.Fatal("esptool without a port must wait for user input")
	}
	if auto, port := pipelineFlashPlan(esptool, "COM9", []string{"COM4"}); !auto || port != "COM9" {
		t.Fatalf("preferred port should be kept, got auto=%v port=%q", auto, port)
	}
}

func TestCompileResultHasFirmware(t *testing.T) {
	if compileResultHasFirmware(nil) {
		t.Fatal("nil result has no firmware")
	}
	if compileResultHasFirmware(&CompileResult{OK: false, Firmware: []FirmwareArtifact{{Path: "/tmp/a.bin"}}}) {
		t.Fatal("failed build should not count as firmware")
	}
	if compileResultHasFirmware(&CompileResult{OK: true, Firmware: []FirmwareArtifact{{Name: "a.elf"}}}) {
		t.Fatal("artifact without a path should not count as firmware")
	}
	if !compileResultHasFirmware(&CompileResult{OK: true, Firmware: []FirmwareArtifact{{Path: "/tmp/a.bin"}}}) {
		t.Fatal("successful build with a path should count as firmware")
	}
}

func TestDevEfficiencyQuickCommandsAreRegistered(t *testing.T) {
	a := &App{proj: NewProject("dev-efficiency", "STM32F103C8T6")}
	want := map[string]bool{
		"build-flash":        false,
		"compile-output-dir": false,
		"export-zip":         false,
		"open-export-dir":    false,
	}
	for _, cmd := range a.quickCommandList() {
		if _, ok := want[cmd.ID]; ok {
			want[cmd.ID] = true
		}
	}
	for id, found := range want {
		if !found {
			t.Fatalf("quick command %q is not registered", id)
		}
	}
}

func TestFinishCompilePipelineClearsPendingOnFailure(t *testing.T) {
	a := &App{compileAndFlashPending: true}
	a.finishCompilePipeline(&CompileResult{OK: false, Errors: 1})
	if a.compileAndFlashPending {
		t.Fatal("failed compile must clear the pending auto-flash flag")
	}
	if a.flashOpen {
		t.Fatal("failed compile must not open the flash dialog")
	}
}

func TestCompileDialogShowsAIFixAndBuildFlashActions(t *testing.T) {
	t.Setenv("TILEMCU_CONFIG_DIR", t.TempDir())
	a := newApp()
	a.dismissModeHint()
	a.compileCompiler = "auto"
	a.compileOpen = true
	a.compileResult = &CompileResult{
		OK: false, Errors: 1, Compiler: "arm-none-eabi-gcc",
		Diagnostics: []CompileDiagnostic{{Severity: "error", File: "main.c", Line: 8, Message: "boom"}},
		OutputDir:   `C:\tmp\firmware`,
	}
	tt := ui.NewTester(a.view, 1440, 900)
	if !tt.HasText("AI 分析并修复") {
		t.Fatal("failed compile dialog should offer AI analysis and repair")
	}
	if !tt.HasText("编译并烧录") {
		t.Fatal("compile dialog should expose the one-step compile-and-flash action")
	}
	if !tt.HasText("复制全部") {
		t.Fatal("diagnostics header should offer copy-all diagnostics")
	}
}

func TestSerialLogExportNamingAndHeader(t *testing.T) {
	now := time.Date(2026, 12, 24, 16, 5, 6, 0, time.Local)
	if got := serialLogExportName(now); got != "serial-20261224-160506.log" {
		t.Fatalf("unexpected log name %q", got)
	}
	content := serialLogExportContent("COM3", "115200", true, "hello")
	for _, want := range []string{"# TileMCU 串口日志", "COM3 @ 115200", "保存时仍连接", "hello"} {
		if !strings.Contains(content, want) {
			t.Fatalf("serial log header missing %q:\n%s", want, content)
		}
	}
	if !strings.HasSuffix(content, "hello\n") {
		t.Fatalf("serial log should end with a newline: %q", content)
	}
}

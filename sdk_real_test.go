package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func writeGeneratedProject(t *testing.T, dir string, gen *GeneratedProject) {
	t.Helper()
	for _, f := range gen.Files {
		full := filepath.Join(dir, filepath.FromSlash(f.Path))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatalf("mkdir: %v", err)
		}
		if err := os.WriteFile(full, []byte(f.Content), 0o644); err != nil {
			t.Fatalf("write %s: %v", f.Path, err)
		}
	}
}

func hasLocalSDKPack(id string) bool {
	for _, base := range []string{"sdks", filepath.Join("..", "sdks"), filepath.Join("..", "..", "sdks")} {
		if _, err := os.Stat(filepath.Join(base, id, "manifest.json")); err == nil {
			return true
		}
	}
	for _, dir := range filepath.SplitList(os.Getenv("TILEMCU_SDK_DIR")) {
		if _, err := os.Stat(filepath.Join(dir, id, "manifest.json")); err == nil {
			return true
		}
	}
	return false
}

func TestRealSDKProjectGeneration(t *testing.T) {
	if !hasLocalSDKPack("stm32f1-hal") {
		t.Skip("local stm32f1-hal SDK pack is not installed")
	}
	p := NewProject("oled_real", "STM32F103C8T6")
	main := p.Main()
	uart := p.AddBlock(main, "uart.init", 0, 0)
	uart.Params["instance"] = "USART1"
	uart.Params["baud"] = "115200"
	gpio := p.AddBlock(main, "gpio.init", 0, 0)
	gpio.Params["pin"] = "PC13"
	gpio.Params["mode"] = "推挽输出"
	delay := p.AddBlock(main, "flow.delay", 0, 0)
	delay.Params["ms"] = "500"
	initB := p.AddBlock(main, "oled.init", 0, 0)
	initB.Params["interface"] = "I2C"
	showB := p.AddBlock(main, "oled.show", 0, 0)
	showB.Params["text"] = "你好123"
	showB.Params["mode"] = "文本"
	showB.Params["font"] = "16x16"
	showB.Params["line"] = "1"
	p.AddEdge(main, uart.ID, "out", gpio.ID, "in")
	p.AddEdge(main, gpio.ID, "out", delay.ID, "in")
	p.AddEdge(main, delay.ID, "out", initB.ID, "in")
	p.AddEdge(main, initB.ID, "out", showB.ID, "in")

	// Single-target export: Makefile target only emits Makefile + GCC startup/linker.
	p.Settings.TargetPlatform = "makefile"
	gen := GenerateProjectForTarget(p)
	if !gen.RealSDK {
		t.Fatalf("expected real SDK project, warnings=%v", gen.Warnings)
	}
	dir := filepath.Join(os.TempDir(), "tilemcu_real_build")
	_ = os.RemoveAll(dir)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	writeGeneratedProject(t, dir, gen)
	t.Logf("generated %d files at %s", len(gen.Files), dir)
	if _, err := os.Stat(filepath.Join(dir, "Drivers", "STM32F1xx_HAL_Driver", "Src", "stm32f1xx_hal_gpio.c")); err != nil {
		t.Fatalf("missing real HAL source: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "Core", "Inc", "tile_hal.h")); !os.IsNotExist(err) {
		t.Fatalf("portable tile_hal.h should not exist in real SDK export")
	}
	gcc := `D:\arm-gnu-toolchain\bin\arm-none-eabi-gcc.exe`
	if _, err := os.Stat(gcc); err == nil {
		cmd := exec.Command(gcc, "-v")
		_ = cmd
	}
	makefile, _ := os.ReadFile(filepath.Join(dir, "Makefile"))
	if !strings.Contains(string(makefile), "Drivers/STM32F1xx_HAL_Driver") {
		t.Fatalf("Makefile missing HAL sources")
	}
	if _, err := os.Stat(filepath.Join(dir, "Core", "Startup", "gcc", "startup_stm32f103xb.s")); err != nil {
		t.Fatalf("Makefile target missing gcc startup: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "CMakeLists.txt")); !os.IsNotExist(err) {
		t.Fatalf("Makefile-only export must not contain CMakeLists.txt")
	}
	if _, err := os.Stat(filepath.Join(dir, "MDK-ARM")); !os.IsNotExist(err) {
		t.Fatalf("Makefile-only export must not contain MDK-ARM")
	}

	// Keil target only emits MDK-ARM project + ARM startup + scatter.
	p.Settings.TargetPlatform = "keil"
	keilGen := GenerateProjectForTarget(p)
	keilDir := filepath.Join(os.TempDir(), "tilemcu_real_build_keil")
	_ = os.RemoveAll(keilDir)
	_ = os.MkdirAll(keilDir, 0o755)
	writeGeneratedProject(t, keilDir, keilGen)
	uv, _ := os.ReadFile(filepath.Join(keilDir, "MDK-ARM", "oled_real.uvprojx"))
	uvs := string(uv)
	if !strings.Contains(uvs, "<OnChipMemories>") || !strings.Contains(uvs, "generated_flash.sct") || !strings.Contains(uvs, "<uAC6>1</uAC6>") {
		t.Fatalf("Keil project missing memory layout/scatter/AC6 settings")
	}
	if _, err := os.Stat(filepath.Join(keilDir, "Core", "Linker", "generated_flash.sct")); err != nil {
		t.Fatalf("missing scatter file: %v", err)
	}
	if _, err := os.Stat(filepath.Join(keilDir, "Core", "Startup", "arm", "startup_stm32f103xb.s")); err != nil {
		t.Fatalf("missing arm startup: %v", err)
	}
	if _, err := os.Stat(filepath.Join(keilDir, "Makefile")); !os.IsNotExist(err) {
		t.Fatalf("Keil-only export must not contain Makefile")
	}
	if _, err := os.Stat(filepath.Join(keilDir, "CMakeLists.txt")); !os.IsNotExist(err) {
		t.Fatalf("Keil-only export must not contain CMakeLists.txt")
	}
}

func TestRealSDKProjectF4(t *testing.T) {
	if !hasLocalSDKPack("stm32f4-hal") {
		t.Skip("local stm32f4-hal SDK pack is not installed")
	}
	p := NewProject("f4_real", "STM32F407VGT6")
	main := p.Main()
	b := p.AddBlock(main, "flow.delay", 0, 0)
	b.Params["ms"] = "100"
	p.Settings.TargetPlatform = "makefile"
	gen := GenerateProjectForTarget(p)
	if !gen.RealSDK || gen.DeviceMacro != "STM32F407xx" {
		t.Fatalf("expected STM32F407xx real SDK, got real=%v macro=%s warnings=%v", gen.RealSDK, gen.DeviceMacro, gen.Warnings)
	}
	dir := filepath.Join(os.TempDir(), "tilemcu_real_f4_build")
	_ = os.RemoveAll(dir)
	_ = os.MkdirAll(dir, 0o755)
	writeGeneratedProject(t, dir, gen)
	if _, err := os.Stat(filepath.Join(dir, "Drivers", "STM32F4xx_HAL_Driver", "Src", "stm32f4xx_hal_gpio.c")); err != nil {
		t.Fatalf("missing F4 HAL source: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "Core", "Startup", "gcc", "startup_stm32f407xx.s")); err != nil {
		t.Fatalf("missing F4 startup: %v", err)
	}
}

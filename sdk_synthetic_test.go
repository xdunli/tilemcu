package main

import (
	"strings"
	"testing"
)

func TestSynthesizedPackDetection(t *testing.T) {
	ResetSDKPackCache()
	packs := map[string]*SDKPack{}
	for _, p := range LoadSDKPacks() {
		packs[p.ID] = p
	}
	cases := []struct {
		id          string
		synthesized bool
	}{
		{"riscv-gcc-support", true},
		{"arm-a-gcc-support", true},
		{"keil-c51-sfr", true},
		{"zz-catalog-wch", true},
		{"stm32f1-hal", false},
		{"stm32f4-hal", false},
		{"gigadevice-gd32f10x-dfp", false},
	}
	for _, tc := range cases {
		p := packs[tc.id]
		if p == nil {
			t.Fatalf("SDK pack %q not loaded", tc.id)
		}
		if got := sdkPackUsesSynthesizedSupport(p); got != tc.synthesized {
			t.Errorf("%s: synthesized=%v, want %v (arch=%q hal=%q)", tc.id, got, tc.synthesized, p.Arch, p.HalFamily)
		}
	}
}

func TestCH32V203C8T6RiscvSupportAndProject(t *testing.T) {
	ResetSDKPackCache()
	chip := ChipByName("CH32V203C8T6")
	if chip == nil {
		t.Fatal("CH32V203C8T6 missing from chip catalog")
	}
	pack, targetKey, target, ok := ResolveSDKPackForChip(chip)
	if !ok || pack == nil {
		t.Fatal("CH32V203C8T6 did not resolve to an SDK pack")
	}
	if pack.ID != "riscv-gcc-support" || pack.Arch != "riscv-gcc" {
		t.Fatalf("unexpected pack: id=%q arch=%q", pack.ID, pack.Arch)
	}
	if targetKey != "CH32V203C8T6" || target.Header != "device.h" {
		t.Fatalf("unexpected target: key=%q header=%q", targetKey, target.Header)
	}
	if !sdkPackUsesSynthesizedSupport(pack) {
		t.Fatal("RISC-V GCC support must be treated as synthesized so the browser never downloads a missing archive")
	}

	p := NewProject("ch32v203_riscv_demo", "CH32V203C8T6")
	gen := GenerateProjectForTarget(p)
	if gen == nil {
		t.Fatal("GenerateProjectForTarget returned nil")
	}
	if !gen.RealSDK || gen.SDKID != "riscv-gcc-support" || gen.DeviceMacro != "CH32V203C8T6" {
		t.Fatalf("unexpected generated project metadata: real=%v sdk=%q macro=%q", gen.RealSDK, gen.SDKID, gen.DeviceMacro)
	}
	files := map[string]string{}
	for _, f := range gen.Files {
		files[f.Path] = f.Content
	}
	for _, want := range []string{
		"Core/Inc/device.h",
		"Core/Inc/bsp_hal.h",
		"Core/Src/system_device.c",
		"Core/Src/bsp_arch.c",
		"Core/Startup/gcc/startup_riscv.s",
		"Core/Linker/generated_flash.ld",
		"Makefile",
		"README.md",
	} {
		if _, ok := files[want]; !ok {
			t.Errorf("generated project missing %s", want)
		}
	}
	device := files["Core/Inc/device.h"]
	for _, want := range []string{"CH32V203C8T6", "TILEMcu_FLASH_KB 224U", "TILEMcu_RAM_KB 20U", "RISC-V (QingKe)"} {
		if !strings.Contains(device, want) {
			t.Errorf("device.h missing %q:\n%s", want, device)
		}
	}
	makefile := files["Makefile"]
	for _, want := range []string{
		"CC = riscv64-unknown-elf-gcc",
		"-march=rv32imac -mabi=ilp32",
		"-DCH32V203C8T6",
		"Core/Startup/gcc/startup_riscv.s",
		"Core/Linker/generated_flash.ld",
	} {
		if !strings.Contains(makefile, want) {
			t.Errorf("Makefile missing %q:\n%s", want, makefile)
		}
	}
	linker := files["Core/Linker/generated_flash.ld"]
	for _, want := range []string{"OUTPUT_ARCH(riscv)", "ENTRY(_start)", "ORIGIN = 0x00000000", "LENGTH = 224K", "LENGTH = 20K"} {
		if !strings.Contains(linker, want) {
			t.Errorf("linker script missing %q:\n%s", want, linker)
		}
	}
	if !strings.Contains(device, "TILEMcu_FLASH_BASE 0x00000000U") {
		t.Errorf("RISC-V device.h FLASH_BASE should be 0x00000000:\n%s", device)
	}
	startup := files["Core/Startup/gcc/startup_riscv.s"]
	for _, want := range []string{"_start:", "la sp, _estack", "call main"} {
		if !strings.Contains(startup, want) {
			t.Errorf("startup missing %q:\n%s", want, startup)
		}
	}
}

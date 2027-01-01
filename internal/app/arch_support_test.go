package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestArchSDKCoverageAllCatalog guards the full 51-vendor / 10411-model chip
// catalog: every model must resolve to a concrete SDK/device-support pack.
func TestArchSDKCoverageAllCatalog(t *testing.T) {
	ResetSDKPackCache()
	names := chipCatalogNames()
	if len(names) < 10000 {
		t.Fatalf("chip catalog unexpectedly small: %d", len(names))
	}
	missing := []string{}
	for _, n := range names {
		chip := ChipByName(n)
		if chip == nil {
			missing = append(missing, n+"(no-spec)")
			continue
		}
		if pack, _, _, ok := ResolveSDKPackForChip(chip); !ok || pack == nil {
			missing = append(missing, n+"("+chip.Core+")")
		}
	}
	if len(missing) > 0 {
		t.Fatalf("catalog models without SDK pack: %d, first=%v", len(missing), missing[:min(10, len(missing))])
	}
}

// TestArchSDKRepresentativeExports verifies each non-Cortex-M architecture
// family exports a real toolchain project without the legacy platform stub.
func TestArchSDKRepresentativeExports(t *testing.T) {
	reps := []string{
		"CH32V307VCT6", "MCIMX6G0", "ASR6505", "ATMEGA16U2", "MSP430F5529",
		"PIC16F1938", "PIC24FJ128GA010", "R5F100LEAFB", "R5F51115ADFM",
		"PIC32MX250F128B", "TLSR8251", "W500", "PMS150G", "KF8F102",
		"AC104N", "FT60F011A", "STC8H8K64U",
	}
	for _, chipName := range reps {
		p := NewProject("arch_export_"+strings.ToLower(chipName), chipName)
		main := p.Main()
		g := p.AddBlock(main, "gpio.init", 0, 0)
		g.Params["pin"] = "PA0"
		g.Params["mode"] = "推挽输出"
		gp := GenerateProjectForTarget(p)
		if !gp.RealSDK || gp.SDKID == "" {
			t.Errorf("%s: expected real SDK project, sdk=%q warnings=%v", chipName, gp.SDKID, gp.Warnings)
		}
		hasDevice, hasBuild, hasC51BSP := false, false, false
		for _, f := range gp.Files {
			if strings.Contains(f.Path, "tile_platform") {
				t.Errorf("%s: legacy tile_platform file exported: %s", chipName, f.Path)
			}
			if f.Path == "Core/Inc/device.h" {
				hasDevice = true
			}
			if f.Path == "Core/Src/bsp_8051.c" {
				hasC51BSP = true
			}
			if f.Path == "Makefile" || strings.HasPrefix(f.Path, "MDK-ARM/") {
				hasBuild = true
			}
		}
		if !hasDevice && !hasC51BSP && !strings.HasPrefix(gp.SDKID, "stm32") {
			t.Errorf("%s: missing device header", chipName)
		}
		if !hasBuild {
			t.Errorf("%s: missing build project file", chipName)
		}
	}
}

// TestArchRiscvAndCortexACompile compiles generated RISC-V and Cortex-A
// projects end-to-end when the matching GCC toolchains are installed.
func TestArchRiscvAndCortexACompile(t *testing.T) {
	cases := []struct {
		chip   string
		prefer string
	}{
		{"CH32V307VCT6", "riscv64-unknown-elf-gcc"},
		{"MCIMX6G0", "arm-none-eabi-gcc"},
	}
	for _, c := range cases {
		p := NewProject("arch_compile_"+strings.ToLower(c.chip), c.chip)
		main := p.Main()
		g := p.AddBlock(main, "gpio.init", 0, 0)
		g.Params["pin"] = "PC13"
		g.Params["mode"] = "推挽输出"
		d := p.AddBlock(main, "flow.delay", 0, 0)
		d.Params["ms"] = "500"
		p.AddEdge(main, g.ID, "out", d.ID, "in")
		gen := GenerateProjectForTarget(p)
		if !gen.RealSDK {
			t.Fatalf("%s: expected real SDK, warnings=%v", c.chip, gen.Warnings)
		}
		if findCompiler(c.prefer) == nil {
			t.Logf("%s: %s not installed; skipped real firmware build", c.chip, c.prefer)
			continue
		}
		res := CompileProject(p, "auto")
		if !res.OK {
			t.Fatalf("%s: compile failed: %s\n%s", c.chip, res.Message, res.Output)
		}
		if len(res.Firmware) == 0 {
			t.Fatalf("%s: compile reported OK without firmware artifacts", c.chip)
		}
	}
}

// Verify generated device headers are also written correctly on disk.
func TestArchExportWritesFiles(t *testing.T) {
	p := NewProject("arch_files", "CH32V307VCT6")
	p.Settings.TargetPlatform = "makefile"
	gen := GenerateProjectForTarget(p)
	dir := t.TempDir()
	for _, f := range gen.Files {
		full := filepath.Join(dir, filepath.FromSlash(f.Path))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(f.Content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "Core", "Inc", "device.h")); err != nil {
		t.Fatalf("device header not exported: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "Makefile")); err != nil {
		t.Fatalf("Makefile not exported: %v", err)
	}
}

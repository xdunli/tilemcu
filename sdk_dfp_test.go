package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func generatedFileContent(gp *GeneratedProject, path string) string {
	for _, f := range gp.Files {
		if f.Path == path {
			return f.Content
		}
	}
	return ""
}

// TestDFPVendorSDKGeneration verifies that a CMSIS-Pack backed device exports
// the real vendor device header/system source/startup and never falls back to
// the host simulation platform layer.
func TestDFPVendorSDKGeneration(t *testing.T) {
	p := NewProject("gd32_sdk", "GD32F103C8T6")
	p.Settings.TargetPlatform = "makefile"
	gp := GenerateProjectForTarget(p)
	if !gp.RealSDK || gp.SDKID != "gigadevice-gd32f10x-dfp" {
		t.Fatalf("expected GD32 DFP real SDK, got real=%v sdk=%s warnings=%v", gp.RealSDK, gp.SDKID, gp.Warnings)
	}
	if generatedFileContent(gp, "Core/Src/tile_platform.c") != "" {
		t.Fatalf("DFP export must not emit tile_platform.c")
	}
	if generatedFileContent(gp, "SDK/gigadevice-gd32f10x-dfp/Device/Include/gd32f10x.h") == "" {
		t.Fatalf("missing real GD32 device header in SDK tree")
	}
	if generatedFileContent(gp, "Core/Inc/bsp_vendor.h") == "" || generatedFileContent(gp, "Core/Src/bsp_cmsis.c") == "" {
		t.Fatalf("missing CMSIS board support files")
	}
	if generatedFileContent(gp, "Makefile") == "" {
		t.Fatalf("missing Makefile for makefile target")
	}
}

// TestArteryFirmwareLibraryGeneration verifies the non-CMSIS-Pack vendor
// firmware library integration (Artery AT32F435/437 from Gitee).
func TestArteryFirmwareLibraryGeneration(t *testing.T) {
	if _, err := os.Stat(filepath.Join("sdks", "artery-at32f435-dfp", "manifest.json")); err != nil {
		t.Skip("Artery firmware library not installed")
	}
	p := NewProject("at32_sdk", "AT32F435CCT7")
	p.Settings.TargetPlatform = "makefile"
	gp := GenerateProjectForTarget(p)
	if !gp.RealSDK || gp.SDKID != "artery-at32f435-dfp" {
		t.Fatalf("expected Artery firmware library SDK, got real=%v sdk=%s warnings=%v", gp.RealSDK, gp.SDKID, gp.Warnings)
	}
	if generatedFileContent(gp, "SDK/artery-at32f435-dfp/cmsis/cm4/device_support/at32f435_437.h") == "" {
		t.Fatalf("missing Artery device header")
	}
	if generatedFileContent(gp, "Core/Src/tile_platform.c") != "" {
		t.Fatalf("Artery export must not emit tile_platform.c")
	}
	readme := generatedFileContent(gp, "README.md")
	if !strings.Contains(readme, "AT32F435") {
		t.Fatalf("README missing target chip: %s", readme)
	}
}

// TestCMSISFallbackForCatalogCortexM verifies that catalog Cortex-M chips
// without a harvested vendor pack still resolve to a CMSIS catalog SDK and
// generate a standards-based project (real CMSIS headers, startup vectors,
// linker script) rather than the host simulation platform layer.
func TestCMSISFallbackForCatalogCortexM(t *testing.T) {
	p := NewProject("ch32_sdk", "CH32F103C8T6")
	p.Settings.TargetPlatform = "makefile"
	gp := GenerateProjectForTarget(p)
	if !gp.RealSDK || gp.SDKID == "" {
		t.Fatalf("expected resolved CMSIS catalog SDK, got real=%v sdk=%s warnings=%v", gp.RealSDK, gp.SDKID, gp.Warnings)
	}
	if generatedFileContent(gp, "Core/Src/tile_platform.c") != "" {
		t.Fatalf("CMSIS fallback must not emit tile_platform.c")
	}
	if generatedFileContent(gp, "CMSIS/Include/core_cm3.h") == "" {
		t.Fatalf("missing real CMSIS core header")
	}
	if generatedFileContent(gp, "Core/Inc/device.h") == "" || generatedFileContent(gp, "Core/Src/system_device.c") == "" {
		t.Fatalf("missing generated CMSIS device support files")
	}
	if generatedFileContent(gp, "Core/Startup/gcc/startup_generic.s") == "" {
		t.Fatalf("missing startup assembly")
	}
}

// TestAllCatalogCortexMChipsResolveSDK ensures every Cortex-M model in the
// 51-vendor catalogue resolves to an installed SDK pack (vendor pack or CMSIS
// catalog pack), so export never falls back to host simulation for them.
func TestAllCatalogCortexMChipsResolveSDK(t *testing.T) {
	missing := []string{}
	for _, n := range chipCatalogNames() {
		chip := ChipByName(n)
		if chip == nil || !strings.Contains(strings.ToLower(chip.Core), "cortex-m") {
			continue
		}
		if _, _, _, ok := ResolveSDKPackForChip(chip); !ok {
			missing = append(missing, chip.Name)
		}
	}
	if len(missing) > 0 {
		t.Fatalf("%d Cortex-M chips unresolved, examples: %v", len(missing), missing[:min(5, len(missing))])
	}
}

// TestCatalogCMSISFallbackBuilds compiles two catalog-only Cortex-M devices
// (M0 and M33) end to end with the GNU Arm toolchain when it is installed.
func TestCatalogCMSISFallbackBuilds(t *testing.T) {
	if _, err := exec.LookPath("arm-none-eabi-gcc"); err != nil {
		t.Skip("arm-none-eabi-gcc not in PATH")
	}
	makeBin := "mingw32-make"
	if _, err := exec.LookPath(makeBin); err != nil {
		makeBin = "make"
		if _, err := exec.LookPath(makeBin); err != nil {
			t.Skip("make not in PATH")
		}
	}
	for _, chip := range []string{"I91032", "CM3033EJ3AE"} {
		p := NewProject("fallback_"+strings.ToLower(chip), chip)
		p.Settings.TargetPlatform = "makefile"
		gp := GenerateProjectForTarget(p)
		if !gp.RealSDK || gp.SDKID == "" {
			t.Fatalf("%s: expected catalog SDK, got real=%v sdk=%s", chip, gp.RealSDK, gp.SDKID)
		}
		if generatedFileContent(gp, "Core/Src/tile_platform.c") != "" {
			t.Fatalf("%s: fallback must not emit tile_platform.c", chip)
		}
		dir := filepath.Join(os.TempDir(), "tilemcu_fallback_"+strings.ToLower(chip))
		_ = os.RemoveAll(dir)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		writeGeneratedProject(t, dir, gp)
		cmd := exec.Command(makeBin, "-j4")
		cmd.Dir = dir
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("%s build failed: %v\n%s", chip, err, out)
		}
		if _, err := os.Stat(filepath.Join(dir, "fallback_"+strings.ToLower(chip)+".elf")); err != nil {
			t.Fatalf("%s: missing elf after build", chip)
		}
	}
}
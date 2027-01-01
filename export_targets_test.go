package main

import (
	"encoding/xml"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func targetFileMap(gp *GeneratedProject) map[string]string {
	m := map[string]string{}
	for _, f := range gp.Files {
		m[f.Path] = f.Content
	}
	return m
}

func assertWellFormedXML(t *testing.T, label, content string) {
	t.Helper()
	dec := xml.NewDecoder(strings.NewReader(content))
	for {
		_, err := dec.Token()
		if err != nil {
			if err == io.EOF {
				return
			}
			t.Fatalf("%s is not well-formed XML: %v\n%s", label, err, content)
		}
	}
}

func TestNewTargetPlatformsPortableExport(t *testing.T) {
	p := NewDemoProject()
	p.Settings.OptLevel = "-O2"
	p.Settings.Defines = []string{"FOO", "BAR=2"}
	p.Settings.IncludePaths = []string{"Core/Inc", "drivers"}

	// IAR EWARM target.
	p.Settings.TargetPlatform = "iar"
	gp := GenerateProject(p)
	files := targetFileMap(gp)
	for _, want := range []string{
		"EWARM/blink-demo.eww", "EWARM/blink-demo.ewp",
		"EWARM/blink-demo.icf", "EWARM/startup_stm32f103c8.s",
	} {
		if _, ok := files[want]; !ok {
			t.Fatalf("iar export missing %s; files=%v", want, mapKeys(files))
		}
	}
	for _, unwanted := range []string{
		"CMakeLists.txt", "Makefile", "MDK-ARM/blink-demo.uvprojx",
		"Core/Startup/startup_gnu.s", "Core/Linker/generated_flash.ld",
		".project", ".cproject",
	} {
		if _, ok := files[unwanted]; ok {
			t.Fatalf("iar-only export should not contain %s; files=%v", unwanted, mapKeys(files))
		}
	}
	assertWellFormedXML(t, "eww", files["EWARM/blink-demo.eww"])
	assertWellFormedXML(t, "ewp", files["EWARM/blink-demo.ewp"])
	ewp := files["EWARM/blink-demo.ewp"]
	for _, want := range []string{
		"<state>STM32F103C8 ST STM32F103C8</state>",
		"<state>FOO</state>", "<state>BAR=2</state>",
		"$PROJ_DIR$\\..\\Core\\Inc", "IlinkIcfFile", "$PROJ_DIR$\\blink-demo.icf",
		"$PROJ_DIR$\\..\\Core\\Src\\main.c", "startup_stm32f103c8.s", "CCOptLevel",
	} {
		if !strings.Contains(ewp, want) {
			t.Fatalf("ewp missing %q:\n%s", want, ewp)
		}
	}
	if strings.Contains(ewp, "generated_flash.ld") || strings.Contains(ewp, "startup_gnu.s") {
		t.Fatalf("IAR project should reference IAR startup/icf, not GNU files:\n%s", ewp)
	}
	icf := files["EWARM/blink-demo.icf"]
	for _, want := range []string{"0x08000000", "0x20000000", "64K", "20K", "CSTACK", ".intvec"} {
		if !strings.Contains(icf, want) {
			t.Fatalf("icf missing %q:\n%s", want, icf)
		}
	}
	startup := files["EWARM/startup_stm32f103c8.s"]
	for _, want := range []string{"MODULE  ?cstartup", "__iar_program_start", "SystemInit", "Reset_Handler", "__vector_table"} {
		if !strings.Contains(startup, want) {
			t.Fatalf("IAR startup missing %q:\n%s", want, startup)
		}
	}

	// STM32CubeIDE target.
	p.Settings.TargetPlatform = "stm32cubeide"
	gp = GenerateProject(p)
	files = targetFileMap(gp)
	for _, want := range []string{
		".project", ".cproject", ".settings/org.eclipse.core.resources.prefs",
		"Core/Startup/startup_gnu.s", "Core/Linker/generated_flash.ld",
	} {
		if _, ok := files[want]; !ok {
			t.Fatalf("stm32cubeide export missing %s; files=%v", want, mapKeys(files))
		}
	}
	for _, unwanted := range []string{
		"CMakeLists.txt", "Makefile", "MDK-ARM/blink-demo.uvprojx",
		"EWARM/blink-demo.ewp", "Core/Startup/startup_armasm.s",
	} {
		if _, ok := files[unwanted]; ok {
			t.Fatalf("stm32cubeide-only export should not contain %s; files=%v", unwanted, mapKeys(files))
		}
	}
	assertWellFormedXML(t, "project", files[".project"])
	assertWellFormedXML(t, "cproject", files[".cproject"])
	proj := files[".project"]
	for _, want := range []string{
		"<name>blink-demo</name>", "com.st.stm32cube.ide.mcu.MCUProjectNature",
		"org.eclipse.cdt.managedbuilder.core.genmakebuilder", "ScannerConfigNature",
	} {
		if !strings.Contains(proj, want) {
			t.Fatalf(".project missing %q:\n%s", want, proj)
		}
	}
	cproj := files[".cproject"]
	for _, want := range []string{
		"com.st.stm32cube.ide.mcu.gnu.managedbuild.config.exe.debug",
		"com.st.stm32cube.ide.mcu.gnu.managedbuild.toolchain.exe.debug",
		"MCU ARM GCC", "<listOptionValue builtIn=\"false\" value=\"FOO\"/>",
		"<listOptionValue builtIn=\"false\" value=\"BAR=2\"/>",
		"../Core/Inc", "../drivers",
		"com.st.stm32cube.ide.mcu.gnu.managedbuild.tool.c.compiler.option.mcpu.value.cortexm3",
		"generated_flash.ld", "-std=c11",
	} {
		if !strings.Contains(cproj, want) {
			t.Fatalf(".cproject missing %q:\n%s", want, cproj)
		}
	}

	// Source-only target.
	p.Settings.TargetPlatform = "source"
	gp = GenerateProject(p)
	files = targetFileMap(gp)
	for _, want := range []string{
		"Core/Src/main.c", "Core/Src/blocks.c", "Core/Inc/blocks.h",
		"Core/Startup/startup_gnu.s", "Core/Linker/generated_flash.ld",
	} {
		if _, ok := files[want]; !ok {
			t.Fatalf("source-only export missing %s; files=%v", want, mapKeys(files))
		}
	}
	for _, unwanted := range []string{
		"Makefile", "CMakeLists.txt", "cmake/arm-none-eabi-gcc.cmake",
		"MDK-ARM/blink-demo.uvprojx", "EWARM/blink-demo.ewp",
		".project", ".cproject", ".settings/org.eclipse.core.resources.prefs",
		"Core/Startup/startup_armasm.s", "Core/Linker/generated_flash.sct",
	} {
		if _, ok := files[unwanted]; ok {
			t.Fatalf("source-only export should not contain %s; files=%v", unwanted, mapKeys(files))
		}
	}
}

func TestNewTargetPlatformsNormalization(t *testing.T) {
	cases := map[string]string{
		"EWARM": "iar", "iar-ewarm": "iar",
		"CubeIDE": "stm32cubeide", "STM32CubeIDE": "stm32cubeide", "eclipse": "stm32cubeide",
		"source-only": "source", "仅源码": "source", "toolchain": "makefile",
	}
	for in, want := range cases {
		p := NewProject("norm", DefaultChipName)
		p.Settings.TargetPlatform = in
		p.NormalizeSettings()
		if p.Settings.TargetPlatform != want {
			t.Fatalf("NormalizeSettings(%q)=%q, want %q", in, p.Settings.TargetPlatform, want)
		}
		if got := normalizeExportTargetChoice(in); got != want {
			t.Fatalf("normalizeExportTargetChoice(%q)=%q, want %q", in, got, want)
		}
	}
}

func TestRealSDKNewTargetsAndIsolation(t *testing.T) {
	p := NewDemoProject()
	p.Settings.OptLevel = "-O2"
	p.Settings.Defines = []string{"FOO", "BAR=2"}
	p.Settings.IncludePaths = []string{"Core/Inc", "drivers"}

	// IAR real SDK export.
	p.Settings.TargetPlatform = "iar"
	gp := GenerateProjectForTarget(p)
	if !gp.RealSDK {
		t.Fatalf("expected real SDK project for STM32F103C8T6, warnings=%v", gp.Warnings)
	}
	files := targetFileMap(gp)
	for _, want := range []string{"EWARM/blink-demo.eww", "EWARM/blink-demo.ewp", "EWARM/blink-demo.icf", "Core/Src/main.c"} {
		if _, ok := files[want]; !ok {
			t.Fatalf("real IAR export missing %s; files=%v", want, mapKeys(files))
		}
	}
	for _, unwanted := range []string{"Makefile", "CMakeLists.txt", "MDK-ARM/blink-demo.uvprojx", ".project", ".cproject", "Core/Src/syscalls_gcc.c"} {
		if _, ok := files[unwanted]; ok {
			t.Fatalf("real IAR export should not contain %s; files=%v", unwanted, mapKeys(files))
		}
	}
	ewp := files["EWARM/blink-demo.ewp"]
	assertWellFormedXML(t, "real ewp", ewp)
	if !strings.Contains(ewp, "Core\\Src\\main.c") || !strings.Contains(ewp, "STM32F103") {
		t.Fatalf("real IAR ewp missing expected paths/device:\n%s", ewp)
	}

	// STM32CubeIDE real SDK export.
	p.Settings.TargetPlatform = "stm32cubeide"
	gp = GenerateProjectForTarget(p)
	files = targetFileMap(gp)
	for _, want := range []string{".project", ".cproject", ".settings/org.eclipse.core.resources.prefs", "Core/Src/main.c"} {
		if _, ok := files[want]; !ok {
			t.Fatalf("real STM32CubeIDE export missing %s; files=%v", want, mapKeys(files))
		}
	}
	for _, unwanted := range []string{"Makefile", "CMakeLists.txt", "MDK-ARM/blink-demo.uvprojx", "EWARM/blink-demo.ewp"} {
		if _, ok := files[unwanted]; ok {
			t.Fatalf("real STM32CubeIDE export should not contain %s; files=%v", unwanted, mapKeys(files))
		}
	}
	assertWellFormedXML(t, "real .project", files[".project"])
	assertWellFormedXML(t, "real .cproject", files[".cproject"])
	if !strings.Contains(files[".cproject"], "Core/Linker/") || !strings.Contains(files[".cproject"], ".ld") || !strings.Contains(files[".cproject"], "BAR=2") {
		t.Fatalf("real .cproject missing linker/defines:\n%s", files[".cproject"])
	}
	hasGNUStartup := false
	for path := range files {
		if strings.HasPrefix(path, "Core/Startup/gcc/") && strings.HasSuffix(strings.ToLower(path), ".s") {
			hasGNUStartup = true
		}
	}
	if !hasGNUStartup {
		t.Fatalf("real STM32CubeIDE export missing GNU startup; files=%v", mapKeys(files))
	}

	// Source-only real SDK export.
	p.Settings.TargetPlatform = "source"
	gp = GenerateProjectForTarget(p)
	files = targetFileMap(gp)
	for _, want := range []string{"Core/Src/main.c", "Core/Src/bsp_stm32.c", "Core/Inc/bsp_hal.h"} {
		if _, ok := files[want]; !ok {
			t.Fatalf("real source-only export missing %s; files=%v", want, mapKeys(files))
		}
	}
	hasHAL, hasLinker, hasStartup := false, false, false
	for path := range files {
		low := strings.ToLower(path)
		if (strings.Contains(low, "_hal_") || strings.Contains(low, "hal_driver")) && strings.HasSuffix(low, ".c") {
			hasHAL = true
		}
		if strings.HasPrefix(path, "Core/Linker/") && strings.HasSuffix(low, ".ld") {
			hasLinker = true
		}
		if strings.HasPrefix(path, "Core/Startup/gcc/") && strings.HasSuffix(low, ".s") {
			hasStartup = true
		}
		if path == "Makefile" || path == "CMakeLists.txt" || strings.HasPrefix(path, "MDK-ARM/") ||
			strings.HasPrefix(path, "EWARM/") || path == ".project" || path == ".cproject" ||
			strings.HasPrefix(path, ".settings/") || strings.HasPrefix(path, "cmake/") {
			t.Fatalf("real source-only export leaked build/IDE file %s", path)
		}
	}
	if !hasHAL || !hasLinker || !hasStartup {
		t.Fatalf("real source-only export missing HAL/linker/startup: hal=%v linker=%v startup=%v", hasHAL, hasLinker, hasStartup)
	}
}

func TestExportTargetSwitchPreservesOldTargets(t *testing.T) {
	p := NewDemoProject()
	dir := t.TempDir()

	p.Settings.TargetPlatform = "keil"
	if _, err := ExportProject(p, dir); err != nil {
		t.Fatalf("export keil failed: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "MDK-ARM", "blink-demo.uvprojx")); err != nil {
		t.Fatalf("keil uvprojx not written: %v", err)
	}

	p.Settings.TargetPlatform = "iar"
	if _, err := ExportProject(p, dir); err != nil {
		t.Fatalf("export iar failed: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "EWARM", "blink-demo.ewp")); err != nil {
		t.Fatalf("iar ewp not written: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "MDK-ARM", "blink-demo.uvprojx")); err != nil {
		t.Fatalf("old Keil project should be preserved when switching to IAR: %v", err)
	}

	p.Settings.TargetPlatform = "stm32cubeide"
	if _, err := ExportProject(p, dir); err != nil {
		t.Fatalf("export stm32cubeide failed: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, ".project")); err != nil {
		t.Fatalf("cubeide .project not written: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, ".cproject")); err != nil {
		t.Fatalf("cubeide .cproject not written: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "EWARM", "blink-demo.ewp")); err != nil {
		t.Fatalf("old IAR project should be preserved when switching to STM32CubeIDE: %v", err)
	}

	p.Settings.TargetPlatform = "source"
	if _, err := ExportProject(p, dir); err != nil {
		t.Fatalf("export source failed: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "Core", "Src", "main.c")); err != nil {
		t.Fatalf("source-only main.c not written: %v", err)
	}
	for _, preserved := range []string{".project", ".cproject"} {
		if _, err := os.Stat(filepath.Join(dir, preserved)); err != nil {
			t.Fatalf("old CubeIDE %s should be preserved when switching to source-only: %v", preserved, err)
		}
	}
}

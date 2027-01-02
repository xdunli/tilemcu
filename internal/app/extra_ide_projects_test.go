package app

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestExtraIDETargetAliases(t *testing.T) {
	cases := map[string]string{
		"platformio": "platformio", "pio": "platformio", "platformio-vscode": "platformio",
		"vscode": "vscode", "vs-code": "vscode", "cortex-debug": "vscode",
		"ses": "ses", "segger-embedded-studio": "ses", "embedded-studio": "ses",
		"eclipse-cdt": "eclipse-cdt", "mcuxpresso": "eclipse-cdt", "e2studio": "eclipse-cdt",
		"rt-thread-studio": "eclipse-cdt", "ccs": "eclipse-cdt",
		"microchipstudio": "microchipstudio", "atmelstudio": "microchipstudio", "atmel-studio": "microchipstudio",
		"keil-c51": "keil", "c51": "keil",
		"clion":   "cmake",
		"arduino": "arduino", "arduino-ide": "arduino", "ino": "arduino", "sketch": "arduino",
		"eclipse": "stm32cubeide",
	}
	for in, want := range cases {
		if got := canonicalExportTarget(in); got != want {
			t.Fatalf("canonicalExportTarget(%q) = %q, want %q", in, got, want)
		}
	}
	for _, key := range []string{"platformio", "vscode", "ses", "eclipse-cdt", "microchipstudio", "arduino"} {
		found := false
		for _, v := range validTargetPlatforms {
			if v == key {
				found = true
				break
			}
		}
		if !found {
			t.Fatalf("validTargetPlatforms missing %q", key)
		}
	}
}

func TestPlatformIOExportSTM32(t *testing.T) {
	p := NewProject("pio_demo", "STM32F103C8T6")
	p.Settings.TargetPlatform = "platformio"
	gp := GenerateProjectForTarget(p)
	files := targetFileMap(gp)
	ini, ok := files["platformio.ini"]
	if !ok {
		t.Fatalf("missing platformio.ini; files=%v", mapKeys(files))
	}
	for _, want := range []string{
		"platform = ststm32",
		"board = genericSTM32F103C8",
		"framework = stm32cube",
		"board_build.mcu = stm32f103c8",
		"board_build.f_cpu = 72000000L",
		"-DUSE_HAL_DRIVER",
		"-ICore/Inc",
		"-<Drivers/>",
		"src_dir = .",
	} {
		if !strings.Contains(ini, want) {
			t.Fatalf("platformio.ini missing %q:\n%s", want, ini)
		}
	}
	for _, unwanted := range []string{"Makefile", "CMakeLists.txt", "MDK-ARM/pio_demo.uvprojx", "EWARM/pio_demo.ewp", "Core/Startup/gcc/startup_stm32f103xb.s", "Core/Linker/STM32F103XB_FLASH.ld"} {
		if _, ok := files[unwanted]; ok {
			t.Fatalf("platformio export should not contain %s", unwanted)
		}
	}
	if !strings.Contains(files["README.md"], "PlatformIO") {
		t.Fatalf("README should mention PlatformIO:\n%s", files["README.md"])
	}
	if _, ok := files["Core/Src/main.c"]; !ok {
		t.Fatalf("platformio export missing Core/Src/main.c")
	}
}

func TestVSCodeExportSTM32(t *testing.T) {
	p := NewProject("vscode_demo", "STM32F103C8T6")
	p.Settings.TargetPlatform = "vscode"
	gp := GenerateProjectForTarget(p)
	files := targetFileMap(gp)
	for _, want := range []string{
		".vscode/c_cpp_properties.json", ".vscode/tasks.json", ".vscode/launch.json",
		".vscode/settings.json", ".vscode/extensions.json", "Makefile",
		"Core/Startup/gcc/startup_stm32f103xb.s", "Core/Linker/STM32F103XB_FLASH.ld",
	} {
		if _, ok := files[want]; !ok {
			t.Fatalf("vscode export missing %s; files=%v", want, mapKeys(files))
		}
	}
	for _, unwanted := range []string{"MDK-ARM/vscode_demo.uvprojx", "EWARM/vscode_demo.ewp", "CMakeLists.txt"} {
		if _, ok := files[unwanted]; ok {
			t.Fatalf("vscode export should not contain %s", unwanted)
		}
	}
	var props map[string]interface{}
	if err := json.Unmarshal([]byte(files[".vscode/c_cpp_properties.json"]), &props); err != nil {
		t.Fatalf("c_cpp_properties.json invalid: %v", err)
	}
	var tasks map[string]interface{}
	if err := json.Unmarshal([]byte(files[".vscode/tasks.json"]), &tasks); err != nil {
		t.Fatalf("tasks.json invalid: %v", err)
	}
	if !strings.Contains(files[".vscode/tasks.json"], "make") || !strings.Contains(files[".vscode/tasks.json"], "TileMCU: 编译") {
		t.Fatalf("tasks.json missing make build task:\n%s", files[".vscode/tasks.json"])
	}
	if !strings.Contains(files[".vscode/launch.json"], "cortex-debug") || !strings.Contains(files[".vscode/launch.json"], "target/stm32f1x.cfg") {
		t.Fatalf("launch.json missing cortex-debug config:\n%s", files[".vscode/launch.json"])
	}
	if !strings.Contains(files[".vscode/c_cpp_properties.json"], "arm-none-eabi-gcc") {
		t.Fatalf("c_cpp_properties.json missing compilerPath:\n%s", files[".vscode/c_cpp_properties.json"])
	}
}

func TestVSCodeExport8051UsesKeilC51(t *testing.T) {
	p := NewProject("stc_vscode", "STC89C52RC")
	p.Settings.TargetPlatform = "vscode"
	gp := GenerateProjectForTarget(p)
	files := targetFileMap(gp)
	if _, ok := files["MDK-ARM/stc_vscode.uvproj"]; !ok {
		t.Fatalf("8051 VS Code export missing Keil C51 .uvproj; files=%v", mapKeys(files))
	}
	for _, unwanted := range []string{"MDK-ARM/stc_vscode.uvprojx", "Makefile", "Core/Startup/gcc/startup_stm32f103xb.s"} {
		if _, ok := files[unwanted]; ok {
			t.Fatalf("8051 VS Code export should not contain %s", unwanted)
		}
	}
	if !strings.Contains(files[".vscode/tasks.json"], "UV4.exe") || !strings.Contains(files[".vscode/c_cpp_properties.json"], "C:/Keil_v5/C51/INC") {
		t.Fatalf("8051 .vscode config should target Keil C51")
	}
	if !strings.Contains(files["README.md"], "Keil C51") {
		t.Fatalf("8051 README should mention Keil C51:\n%s", files["README.md"])
	}
}

func TestSESExportSTM32(t *testing.T) {
	p := NewProject("ses_demo", "STM32F103C8T6")
	p.Settings.TargetPlatform = "ses"
	gp := GenerateProjectForTarget(p)
	files := targetFileMap(gp)
	em, ok := files["ses_demo.emProject"]
	if !ok {
		t.Fatalf("missing ses_demo.emProject; files=%v", mapKeys(files))
	}
	for _, want := range []string{
		"<!DOCTYPE CrossStudio_Project_File>",
		"<!-- TileMCU generated SEGGER Embedded Studio project -->",
		`arm_architecture="v7M"`,
		`arm_core_type="Cortex-M3"`,
		`arm_target_device_name="STM32F103C8"`,
		`c_user_include_directories="Core/Inc;`,
		`link_linker_script_file="Setup/SEGGER_Flash.icf"`,
		`$(StudioDir)/samples/SEGGER_THUMB_Startup.s`,
		`Core/Src/main.c`,
		`Drivers/STM32F1xx_HAL_Driver/Src/stm32f1xx_hal.c`,
	} {
		if !strings.Contains(em, want) {
			t.Fatalf(".emProject missing %q:\n%s", want, em)
		}
	}
	assertWellFormedXML(t, ".emProject", em)
	for _, bad := range []string{"syscalls_gcc.c", "tilemcu_cmsis_gcc.c", "GenerateProject"} {
		if strings.Contains(em, bad) {
			t.Fatalf(".emProject should exclude %s", bad)
		}
	}
	for _, unwanted := range []string{"Makefile", "MDK-ARM/ses_demo.uvprojx", "EWARM/ses_demo.ewp", "Core/Startup/gcc/startup_stm32f103xb.s", "Core/Linker/STM32F103XB_FLASH.ld"} {
		if _, ok := files[unwanted]; ok {
			t.Fatalf("SES export should not contain %s", unwanted)
		}
	}
	icf, ok := files["Setup/SEGGER_Flash.icf"]
	if !ok || !strings.Contains(icf, "FLASH_region") || !strings.Contains(icf, "0x00010000") {
		t.Fatalf("Setup/SEGGER_Flash.icf invalid: %q", icf)
	}
}

func TestEclipseCDTExportSTM32(t *testing.T) {
	p := NewProject("eclipse_demo", "STM32F103C8T6")
	p.Settings.TargetPlatform = "eclipse-cdt"
	gp := GenerateProjectForTarget(p)
	files := targetFileMap(gp)
	for _, want := range []string{".project", ".cproject", "Makefile", "Core/Startup/gcc/startup_stm32f103xb.s", "Core/Linker/STM32F103XB_FLASH.ld", ".settings/org.eclipse.cdt.core.prefs"} {
		if _, ok := files[want]; !ok {
			t.Fatalf("eclipse-cdt export missing %s; files=%v", want, mapKeys(files))
		}
	}
	for _, unwanted := range []string{"MDK-ARM/eclipse_demo.uvprojx", "EWARM/eclipse_demo.ewp", "CMakeLists.txt"} {
		if _, ok := files[unwanted]; ok {
			t.Fatalf("eclipse-cdt export should not contain %s", unwanted)
		}
	}
	projectXML := files[".project"]
	for _, want := range []string{"TileMCU generated Eclipse CDT Makefile project", "<name>eclipse_demo</name>", "org.eclipse.cdt.make.core.makeNature", "org.eclipse.cdt.make.core.makeBuilder"} {
		if !strings.Contains(projectXML, want) {
			t.Fatalf(".project missing %q:\n%s", want, projectXML)
		}
	}
	assertWellFormedXML(t, ".project", projectXML)
	assertWellFormedXML(t, ".cproject", files[".cproject"])
	for _, want := range []string{"TileMCU generated Eclipse CDT Makefile project", "org.eclipse.cdt.build.core.prefbase.toolchain"} {
		if !strings.Contains(files[".cproject"], want) {
			t.Fatalf(".cproject missing %q:\n%s", want, files[".cproject"])
		}
	}
}

func TestMicrochipStudioAVRExport(t *testing.T) {
	p := NewProject("avr_demo", "ATMEGA16U2")
	p.Settings.TargetPlatform = "microchipstudio"
	gp := GenerateProjectForTarget(p)
	files := targetFileMap(gp)
	atsln, ok := files["avr_demo.atsln"]
	if !ok {
		t.Fatalf("missing avr_demo.atsln; files=%v", mapKeys(files))
	}
	cproj, ok := files["avr_demo.cproj"]
	if !ok {
		t.Fatalf("missing avr_demo.cproj")
	}
	for _, want := range []string{"Microchip Studio", `"avr_demo.cproj"`} {
		if !strings.Contains(atsln, want) {
			t.Fatalf(".atsln missing %q:\n%s", want, atsln)
		}
	}
	assertWellFormedXML(t, ".cproj", cproj)
	for _, want := range []string{
		"TileMCU generated Microchip Studio project",
		"<ProjectVersion>7.0</ProjectVersion>",
		"<ToolchainName>com.Atmel.AVRGCC8.C</ToolchainName>",
		"<avrdevice>ATMEGA16U2</avrdevice>",
		`<Compile Include="Core\Src\main.c" />`,
		`<avrgcc.compiler.directories.IncludePaths>$(ProjectDir)Core\Inc;`,
		"F_CPU=8000000UL",
	} {
		if !strings.Contains(cproj, want) {
			t.Fatalf(".cproj missing %q:\n%s", want, cproj)
		}
	}
	for _, unwanted := range []string{"Makefile", "MDK-ARM/avr_demo.uvprojx", "CMakeLists.txt"} {
		if _, ok := files[unwanted]; ok {
			t.Fatalf("microchipstudio export should not contain %s", unwanted)
		}
	}
}

func TestPlatformIOAVRAndVSCodeRISCVPower(t *testing.T) {
	avr := NewProject("avr_pio", "ATMEGA16U2")
	avr.Settings.TargetPlatform = "platformio"
	gp := GenerateProjectForTarget(avr)
	files := targetFileMap(gp)
	ini := files["platformio.ini"]
	for _, want := range []string{"platform = atmelavr", "board = uno", "board_build.mcu = atmega16u2", "F_CPU=8000000UL", "+<Core/Src/>", "-<Core/Startup/>"} {
		if !strings.Contains(ini, want) {
			t.Fatalf("AVR platformio.ini missing %q:\n%s", want, ini)
		}
	}
	if _, ok := files["Makefile"]; ok {
		t.Fatalf("AVR platformio export should not keep Makefile")
	}

	rv := NewProject("rv_vscode", "CH32V307VCT6")
	rv.Settings.TargetPlatform = "vscode"
	gp = GenerateProjectForTarget(rv)
	files = targetFileMap(gp)
	for _, want := range []string{".vscode/c_cpp_properties.json", ".vscode/tasks.json", "Makefile", "Core/Startup/gcc/startup_riscv.s", "Core/Linker/generated_flash.ld"} {
		if _, ok := files[want]; !ok {
			t.Fatalf("RISC-V vscode export missing %s; files=%v", want, mapKeys(files))
		}
	}
	if _, ok := files["Makefile"]; !ok || !strings.Contains(files["Makefile"], "riscv64-unknown-elf-gcc") {
		t.Fatalf("RISC-V vscode Makefile should use RISC-V GCC")
	}
	// SES is not offered for RISC-V.
	rv.Settings.TargetPlatform = "ses"
	if _, err := ExportProject(rv, t.TempDir()); err == nil || !strings.Contains(err.Error(), "Cortex-M") {
		t.Fatalf("SES RISC-V export err=%v, want Cortex-M rejection", err)
	}
}

func TestExtraIDEUnavailableValidation(t *testing.T) {
	stm32 := NewProject("stm32_reject", "STM32F103C8T6")
	riscv := NewProject("rv_reject", "CH32V307VCT6")
	c51 := NewProject("c51_reject", "STC89C52RC")
	avr := NewProject("avr_reject", "ATMEGA16U2")
	cases := []struct {
		p      *Project
		target string
		want   string
	}{
		{stm32, "mounriver", "RISC-V"},
		{riscv, "ses", "Cortex-M"},
		{stm32, "microchipstudio", "AVR"},
		{c51, "platformio", "8051"},
		{c51, "eclipse-cdt", "8051"},
		{avr, "platformio", "PlatformIO"}, // AVR is supported, should not report unavailable
	}
	for _, tc := range cases {
		reason := exportTargetUnavailableReason(tc.p, tc.target)
		if tc.p == avr && tc.target == "platformio" {
			if reason != "" {
				t.Fatalf("AVR platformio should be available, got: %s", reason)
			}
			continue
		}
		if !strings.Contains(reason, tc.want) {
			t.Fatalf("target %s on %s reason=%q, want contains %q", tc.target, tc.p.Chip, reason, tc.want)
		}
		tc.p.Settings.TargetPlatform = tc.target
		dir := t.TempDir()
		if _, err := ExportProject(tc.p, dir); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Fatalf("ExportProject %s on %s err=%v, want contains %q", tc.target, tc.p.Chip, err, tc.want)
		}
		if _, err := BuildExportArchive(tc.p); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Fatalf("BuildExportArchive %s on %s err=%v, want contains %q", tc.target, tc.p.Chip, err, tc.want)
		}
	}
	// Supported combination must export cleanly and write extra IDE files.
	avr.Settings.TargetPlatform = "microchipstudio"
	dir := t.TempDir()
	if _, err := ExportProject(avr, dir); err != nil {
		t.Fatalf("microchipstudio AVR export failed: %v", err)
	}
	for _, rel := range []string{"avr_reject.atsln", "avr_reject.cproj", filepath.Join("Core", "Src", "main.c")} {
		if _, err := os.Stat(filepath.Join(dir, rel)); err != nil {
			t.Fatalf("exported file %s missing: %v", rel, err)
		}
	}
}

func TestExtraIDESwitchPreservesOldTargets(t *testing.T) {
	p := NewProject("switch_demo", "STM32F103C8T6")
	dir := t.TempDir()
	for _, target := range []string{"platformio", "vscode", "ses", "eclipse-cdt"} {
		p.Settings.TargetPlatform = target
		if _, err := ExportProject(p, dir); err != nil {
			t.Fatalf("export target %s failed: %v", target, err)
		}
		switch target {
		case "platformio":
			if _, err := os.Stat(filepath.Join(dir, "platformio.ini")); err != nil {
				t.Fatalf("platformio.ini missing after platformio export")
			}
		case "vscode":
			if _, err := os.Stat(filepath.Join(dir, "platformio.ini")); err != nil {
				t.Fatalf("old platformio.ini should be preserved when switching to vscode: %v", err)
			}
			if _, err := os.Stat(filepath.Join(dir, ".vscode", "tasks.json")); err != nil {
				t.Fatalf(".vscode/tasks.json missing after vscode export")
			}
		case "ses":
			if _, err := os.Stat(filepath.Join(dir, ".vscode", "tasks.json")); err != nil {
				t.Fatalf("old .vscode files should be preserved when switching to ses: %v", err)
			}
			if _, err := os.Stat(filepath.Join(dir, "switch_demo.emProject")); err != nil {
				t.Fatalf("emProject missing after ses export")
			}
		case "eclipse-cdt":
			if _, err := os.Stat(filepath.Join(dir, "switch_demo.emProject")); err != nil {
				t.Fatalf("old emProject should be preserved when switching to eclipse-cdt: %v", err)
			}
			if _, err := os.Stat(filepath.Join(dir, ".project")); err != nil {
				t.Fatalf(".project missing after eclipse-cdt export")
			}
		}
	}
	for _, kept := range []string{"platformio.ini", filepath.Join(".vscode", "tasks.json"), "switch_demo.emProject", ".project", ".cproject"} {
		if _, err := os.Stat(filepath.Join(dir, kept)); err != nil {
			t.Fatalf("previous target file %s should still exist after multiple target switches: %v", kept, err)
		}
	}
}

func TestArduinoIDEExportSTM32(t *testing.T) {
	p := NewProject("arduino-demo", "STM32F103C8T6")
	p.Settings.TargetPlatform = "arduino"
	gp := GenerateProjectForTarget(p)
	files := targetFileMap(gp)
	sketch := "arduino_demo"
	inoPath := sketch + "/" + sketch + ".ino"
	ino, ok := files[inoPath]
	if !ok {
		t.Fatalf("missing %s; files=%v", inoPath, mapKeys(files))
	}
	for _, want := range []string{"#include <Arduino.h>", "void setup()", "void loop()"} {
		if !strings.Contains(ino, want) {
			t.Fatalf("%s missing %q:\n%s", inoPath, want, ino)
		}
	}
	for _, want := range []string{
		sketch + "/main.c",
		sketch + "/blocks.c",
		sketch + "/bsp_stm32.c",
		sketch + "/bsp_stm32_arduino_glue.cpp",
		sketch + "/tilemcu_bsp_hal.h",
		sketch + "/arduino_demo.ino",
		"README.md",
	} {
		if _, ok := files[want]; !ok {
			t.Fatalf("arduino export missing %s", want)
		}
	}
	for _, unwanted := range []string{
		sketch + "/stm32f1xx_hal.h",
		sketch + "/stm32f1xx_hal_conf.h",
		sketch + "/stm32f1xx_hal_msp_template.c",
		sketch + "/stm32f1xx_hal_timebase_tim_template.c",
		sketch + "/stm32_assert_template.h",
		// STM32duino core owns HAL/CMSIS sources and config; keeping prefixed
		// copies would clash with SrcWrapper's HAL_* definitions at link time.
		sketch + "/tilemcu_stm32f1xx_hal.h",
		sketch + "/tilemcu_stm32f1xx_hal_conf.h",
		sketch + "/stm32f1xx_hal_gpio.c",
		sketch + "/tilemcu_stm32f103xb.h",
	} {
		if _, ok := files[unwanted]; ok {
			t.Fatalf("arduino export should not contain %s", unwanted)
		}
	}
	mainC := files[sketch+"/main.c"]
	if !strings.Contains(mainC, `#include "tilemcu_bsp_hal.h"`) {
		t.Fatalf("arduino main.c includes were not rewritten to prefixed headers:\n%s", mainC)
	}
	for path := range files {
		low := strings.ToLower(path)
		for _, bad := range []string{
			"/syscalls_gcc.c", "/tilemcu_cmsis_gcc.c", "/tilemcu_armcc_libio.c",
			"core/startup/", "core/linker/", "mdk-arm/", "ewarm/", "cmake/",
		} {
			if strings.Contains(low, bad) {
				t.Fatalf("arduino export should not contain %s", path)
			}
		}
		if low == "makefile" || low == "cmakelists.txt" || strings.HasSuffix(low, ".sct") || strings.HasSuffix(low, ".ld") {
			t.Fatalf("arduino export should not contain build-system file %s", path)
		}
	}
	readme := files["README.md"]
	for _, want := range []string{"Arduino IDE", inoPath, "STM32 MCU based boards", "setup()/loop()"} {
		if !strings.Contains(readme, want) {
			t.Fatalf("arduino README missing %q:\n%s", want, readme)
		}
	}
}

func TestArduinoIDEExportF407AndAvailability(t *testing.T) {
	f407 := NewProject("greenhouse-host", "STM32F407VET6")
	if reason := exportTargetUnavailableReason(f407, "arduino"); reason != "" {
		t.Fatalf("F407 should be available for arduino: %s", reason)
	}
	f407.Settings.TargetPlatform = "arduino"
	gp := GenerateProjectForTarget(f407)
	files := targetFileMap(gp)
	if _, ok := files["greenhouse_host/greenhouse_host.ino"]; !ok {
		t.Fatalf("missing F407 arduino ino; files=%v", mapKeys(files))
	}
	avr := NewProject("uno", "ATmega328P")
	if reason := exportTargetUnavailableReason(avr, "arduino"); !strings.Contains(reason, "STM32F1") || !strings.Contains(reason, "ESP8266") {
		t.Fatalf("AVR arduino unavailable reason = %q", reason)
	}
	if _, ok := targetFileMap(GenerateProjectForTarget(f407))["greenhouse_host/Makefile"]; ok {
		t.Fatal("arduino export should not keep Makefile")
	}
}

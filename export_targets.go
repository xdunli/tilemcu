package main

import "strings"

// canonicalExportTarget normalizes user/project target identifiers and aliases
// to the canonical platform keys used by the unified project model.
func canonicalExportTarget(t string) string {
	switch strings.ToLower(strings.TrimSpace(t)) {
	case "keil", "mdk", "mdk-arm", "mdk_arm", "uvision", "keil-mdk":
		return "keil"
	case "cmake":
		return "cmake"
	case "makefile", "make", "gnu-make", "gnu_make", "toolchain", "toolchain-makefile", "gcc", "gcc-project", "gcc_project", "standalone-gcc", "gcc-standalone":
		return "makefile"
	case "iar", "ewarm", "iar-ewarm", "iar_ewarm", "iar-embedded-workbench", "iar embedded workbench":
		return "iar"
	case "stm32cubeide", "cubeide", "stm32-cubeide", "stm32_cubeide", "cube-ide", "stm32cube-ide", "eclipse":
		return "stm32cubeide"
	case "mounriver", "mounriver-studio", "mounriver_studio", "mounriverstudio", "mounriver studio", "mrs", "mrs2", "mrs3", "wch-mounriver", "wch_mrs":
		return "mounriver"
	case "platformio", "pio", "platform-io", "platform_io", "platformio-ide", "platformio-vscode", "vscode-platformio", "vs-code-platformio":
		return "platformio"
	case "vscode", "vs-code", "vs code", "vscode-cortex-debug", "cortex-debug", "visual-studio-code", "eide":
		return "vscode"
	case "ses", "segger", "segger-es", "embedded-studio", "embeddedstudio", "segger-embedded-studio", "segger_embedded_studio", "emstudio", "em-project":
		return "ses"
	case "eclipse-cdt", "eclipse cdt", "eclipsecdt", "eclipse_cdt", "mcuxpresso", "mcuxpressoide", "mcuxpresso-ide", "nxp-mcuxpresso", "e2studio", "e²studio", "e2-studio", "renesas-e2studio", "rtthread-studio", "rt-thread-studio", "ccs", "ti-ccs", "ti-ccstudio", "ccstudio", "code-composer-studio":
		return "eclipse-cdt"
	case "microchipstudio", "microchip-studio", "microchip_studio", "atmelstudio", "atmel-studio", "atmel-studio-7", "avr-studio", "microchip studio":
		return "microchipstudio"
	case "keil-c51", "keil_c51", "keilc51", "c51", "uvision-c51":
		return "keil"
	case "clion", "jetbrains-clion":
		return "cmake"
	case "arduino", "arduino-ide", "arduino_ide", "arduino-sketch", "arduino_sketch", "arduino-ide-sketch", "arduino-ide-sketch-export", "ino", "sketch", "arduino工程", "arduino项目":
		return "arduino"
	case "source", "sources", "source-only", "sourceonly", "source_only", "onlysource", "only-source", "only_source", "sources-only", "仅源码", "仅生成源码":
		return "source"
	}
	return ""
}

func effectiveExportTargetKey(p *Project) string {
	if p == nil {
		return "keil"
	}
	if t := canonicalExportTarget(p.Settings.TargetPlatform); t != "" {
		return t
	}
	return "keil"
}

// isGCCOnlySource reports files that only make sense for GNU/Keil compatibility
// builds and should not be compiled by IAR EWARM.
func isGCCOnlySource(path string) bool {
	p := strings.ReplaceAll(strings.TrimSpace(path), "\\", "/")
	for _, name := range []string{"syscalls_gcc.c", "tilemcu_cmsis_gcc.c", "tilemcu_armcc_libio.c", "freertos_port_gcc.c"} {
		if p == name || strings.HasSuffix(p, "/"+name) {
			return true
		}
	}
	return false
}

func normalizeExportTargetChoice(t string) string {
	if canonical := canonicalExportTarget(t); canonical != "" {
		return canonical
	}
	return "keil"
}

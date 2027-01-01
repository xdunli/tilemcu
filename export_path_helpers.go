package main

import (
	pathpkg "path"
	"strings"
)

// EffectiveExportTarget returns the single active target platform for a project.
func EffectiveExportTarget(p *Project) string {
	if p == nil {
		return "keil"
	}
	p.EnsureSettings()
	return effectiveExportTargetKey(p)
}

// ExportTargetLabel returns a display label for the export target.
func ExportTargetLabel(target string) string {
	switch canonicalExportTarget(target) {
	case "keil":
		return "Keil MDK-ARM"
	case "cmake":
		return "CMake"
	case "makefile":
		return "GCC 独立工程（Makefile）"
	case "iar":
		return "IAR Embedded Workbench (EWARM)"
	case "stm32cubeide":
		return "STM32CubeIDE"
	case "mounriver":
		return "MounRiver Studio (RISC-V)"
	case "platformio":
		return "PlatformIO (VSCode)"
	case "vscode":
		return "VS Code (C/C++ / Cortex-Debug)"
	case "ses":
		return "SEGGER Embedded Studio"
	case "eclipse-cdt":
		return "Eclipse CDT（MCUXpresso / e² studio / RT-Thread Studio / CCS）"
	case "microchipstudio":
		return "Microchip Studio / Atmel Studio (AVR)"
	case "arduino":
		return "Arduino IDE (Sketch)"
	case "source":
		return "仅源码"
	}
	return target
}

func safeRelPath(rel string) (string, bool) {
	rel = strings.ReplaceAll(strings.TrimSpace(rel), "\\", "/")
	if rel == "" {
		return "", false
	}
	if strings.HasPrefix(rel, "/") || strings.Contains(rel, ":") {
		return "", false
	}
	for _, seg := range strings.Split(rel, "/") {
		if seg == ".." || seg == "" || seg == "." {
			return "", false
		}
	}
	clean := pathpkg.Clean(rel)
	if clean == "." || strings.HasPrefix(clean, "../") || clean == ".." {
		return "", false
	}
	return clean, true
}

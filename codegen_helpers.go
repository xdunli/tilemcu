package main

import (
	"path"
	"path/filepath"
	"regexp"
	"strings"
)

const cmsisGeneratedPackID = "cmsis-generated"

var reSTM32Family = regexp.MustCompile(`stm32([a-z])([0-9])`)

// usesSPLF1Fallback reports whether generating p needs the bundled STM32F10x
// StdPeriph library (split into the spl_f1 browser chunk).
func usesSPLF1Fallback(p *Project) bool {
	if !hasLegacyStdPeriphTree(p) {
		return false
	}
	chipFamily := ""
	if m := reSTM32Family.FindStringSubmatch(strings.ToLower(p.Chip)); len(m) > 1 {
		chipFamily = m[1] + m[2]
	}
	return strings.HasPrefix(chipFamily, "f1")
}

// importedHasCompatHALHeader detects projects that ship their own HAL
// compatibility layer (e.g. FreeRTOS ports on Ai-Thinker RF433 demos), where
// HAL_Init is already declared with HAL_StatusTypeDef return type.
func importedHasCompatHALHeader(p *Project) bool {
	if p == nil {
		return false
	}
	for rel, text := range p.ImportedFiles {
		if strings.EqualFold(path.Base(filepath.ToSlash(rel)), "hal_compat.h") &&
			strings.Contains(text, "HAL_Init") {
			return true
		}
	}
	return false
}

// hasLegacyStdPeriphTree reports whether an imported project ships its own
// legacy StdPeriph/CMSIS headers (stm32f10x.h + core_cm3.h), which conflict
// with the ST HAL device header if both are included in the same translation
// unit.
func hasLegacyStdPeriphTree(p *Project) bool {
	if p == nil || !p.PreserveSourceTree {
		return false
	}
	legacyHeaders := map[string]bool{
		"stm32f10x.h": true, "stm32f4xx.h": true, "stm32f0xx.h": true,
		"stm32f2xx.h": true, "stm32f30x.h": true, "stm32f37x.h": true,
		"stm32l1xx.h": true,
	}
	for _, d := range p.Settings.Defines {
		up := strings.ToUpper(strings.TrimSpace(d))
		if up == "USE_STDPERIPH_DRIVER" || up == "USE_STD_PERIPH_DRIVER" || strings.HasPrefix(up, "STM32F10X_") {
			return true
		}
	}
	for rel := range p.ImportedFiles {
		low := strings.ToLower(filepath.ToSlash(rel))
		if legacyHeaders[path.Base(low)] || strings.Contains(low, "_fwlib/") {
			return true
		}
	}
	return false
}
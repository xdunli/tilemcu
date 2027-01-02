package app

import "strings"

func isExtraIDETarget(target string) bool {
	switch canonicalExportTarget(target) {
	case "platformio", "vscode", "ses", "eclipse-cdt", "microchipstudio", "arduino":
		return true
	}
	return false
}

func projectIs8051Chip(p *Project) bool {
	if p == nil {
		return false
	}
	up := strings.ToUpper(p.Chip)
	if strings.Contains(up, "STC") || strings.Contains(up, "8051") || strings.Contains(up, "AT89") || strings.Contains(up, "89C51") || strings.Contains(up, "89C52") {
		return true
	}
	if chip := ChipByName(p.Chip); chip != nil && chipIs8051(chip.Core) {
		return true
	}
	return false
}

func projectIsAVRProject(p *Project) bool {
	if p == nil {
		return false
	}
	low := strings.ToLower(p.Chip)
	if strings.Contains(low, "atmega") || strings.Contains(low, "attiny") || strings.Contains(low, "atxmega") || strings.Contains(low, "at90") {
		return true
	}
	if chip := ChipByName(p.Chip); chip != nil {
		if strings.Contains(strings.ToLower(chip.Core), "avr") || strings.Contains(strings.ToLower(chip.Vendor), "atmel") || strings.Contains(strings.ToLower(chip.Vendor), "microchip") {
			if !strings.Contains(low, "pic") && !strings.Contains(low, "sam") {
				return true
			}
		}
	}
	return false
}

func projectIsCortexMProject(p *Project) bool {
	if p == nil {
		return false
	}
	if chip := ChipByName(p.Chip); chip != nil && chipIsCortexM(chip.Core) {
		return true
	}
	return strings.Contains(strings.ToLower(p.Chip), "stm32")
}

// projectIsSTM32ArduinoChip reports whether the project can be exported as an
// Arduino IDE sketch. The bare-metal STM32 HAL template currently supports
// STM32F1 and STM32F4, which are both covered by the official STM32duino core.
func projectIsSTM32ArduinoChip(p *Project) bool {
	if p == nil {
		return false
	}
	up := strings.ToUpper(strings.TrimSpace(p.Chip))
	return strings.HasPrefix(up, "STM32F1") || strings.HasPrefix(up, "STM32F4")
}

func arduinoSTM32FamilyDefine(p *Project) string {
	if p == nil {
		return ""
	}
	chip := strings.ToUpper(strings.TrimSpace(p.Chip))
	switch {
	case strings.HasPrefix(chip, "STM32F4"):
		return "#ifndef BSP_FAMILY_F4\n#define BSP_FAMILY_F4 1\n#endif\n"
	case strings.HasPrefix(chip, "STM32F1"):
		return "#ifndef BSP_FAMILY_F1\n#define BSP_FAMILY_F1 1\n#endif\n"
	}
	return ""
}

// projectIsESP8266ArduinoChip reports whether the project targets the ESP8266
// Arduino core (esp8266:esp8266) instead of STM32duino. This is the native
// ESP8266 network layer, distinct from the UART AT layer and ESP-IDF layer.
func projectIsESP8266ArduinoChip(p *Project) bool {
	return projectIsESP8266Chip(p)
}

func projectIsESP8266Chip(p *Project) bool {
	if p == nil {
		return false
	}
	up := strings.ToUpper(strings.TrimSpace(p.Chip))
	switch up {
	case "ESP8266EX", "ESP8266", "ESP8266MOD", "ESP12", "ESP12E", "ESP12F", "NODEMCU":
		return true
	}
	return false
}

func projectIsArduinoChip(p *Project) bool {
	return projectIsSTM32ArduinoChip(p) || projectIsESP8266ArduinoChip(p)
}

// arduinoSketchName converts a project name into a valid Arduino sketch and
// folder name (letters/digits/underscore, must start with a letter or digit).
func arduinoSketchName(p *Project) string {
	name := ""
	if p != nil {
		name = sanitizeFileBase(p.Name)
	}
	name = strings.ReplaceAll(name, "-", "_")
	if name == "" {
		name = "tilemcu_sketch"
	}
	if len(name) > 0 {
		c := name[0]
		if !((c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9')) {
			name = "t_" + name
		}
	}
	if len(name) > 48 {
		name = name[:48]
	}
	return name
}

// platformIOProfile returns the PlatformIO platform/board/framework tuple for
// chips that have a first-class PlatformIO platform. ok=false means PlatformIO
// should not be offered for this chip (8051/STC/vendor-only compilers).

func platformIOProfile(p *Project) (platform, board, framework string, ok bool) {
	if p == nil || projectIs8051Chip(p) {
		return "", "", "", false
	}
	low := strings.ToLower(p.Chip)
	if strings.Contains(low, "stm32") || strings.Contains(low, "gd32") || strings.Contains(low, "at32") || strings.Contains(low, "apm32") || strings.Contains(low, "ch32f") {
		return "ststm32", "genericSTM32F103C8", "stm32cube", true
	}
	if projectIsAVRProject(p) {
		return "atmelavr", "uno", "", true
	}
	if strings.Contains(low, "msp430") {
		return "timsp430", "lpmsp430g2553", "", true
	}
	return "", "", "", false
}

// exportTargetUnavailableReason returns a user-facing explanation when the
// chosen target has no valid project generator for the current chip.

func exportTargetUnavailableReason(p *Project, target string) string {
	if p == nil {
		return ""
	}
	chipName := strings.TrimSpace(p.Chip)
	switch canonicalExportTarget(target) {
	case "mounriver":
		if !projectIsRISCVChip(p) {
			return "MounRiver Studio 工程仅支持 RISC-V 芯片（如 CH32V 系列）；当前芯片：" + chipName
		}
	case "microchipstudio":
		if !projectIsAVRProject(p) {
			return "Microchip Studio（Atmel Studio）工程仅支持 AVR 芯片（ATmega / ATtiny / ATxmega）；当前芯片：" + chipName
		}
	case "ses":
		if !projectIsCortexMProject(p) {
			return "SEGGER Embedded Studio 工程当前面向 ARM Cortex-M 芯片；当前芯片：" + chipName + "（RISC-V 请选择 MounRiver Studio / VS Code / Eclipse CDT）"
		}
	case "eclipse-cdt":
		if projectIs8051Chip(p) {
			return "Eclipse CDT Makefile 工程暂不支持 8051/STC 芯片，请选择 Keil C51 或 VS Code（Keil C51 构建任务）"
		}
	case "platformio":
		if _, _, _, ok := platformIOProfile(p); !ok {
			if projectIs8051Chip(p) {
				return "PlatformIO 暂不支持 8051/STC 芯片，请选择 Keil C51 或 VS Code（Keil C51 构建任务）"
			}
			return "PlatformIO 工程当前支持 STM32/GD32/AT32、AVR 与 MSP430 芯片；当前芯片：" + chipName + "，请选择 VS Code / Eclipse CDT 或厂商 IDE"
		}
	case "arduino":
		if !projectIsArduinoChip(p) {
			return "Arduino IDE 导出当前支持 STM32F1 / STM32F4（STM32duino）与 ESP8266EX（esp8266:esp8266）；当前芯片：" + chipName
		}
	}
	return ""
}

func extraTargetNeedsGNU(p *Project) bool {
	if p == nil || projectIs8051Chip(p) {
		return false
	}
	switch effectiveExportTargetKey(p) {
	case "vscode", "eclipse-cdt", "platformio", "ses", "arduino":
		return true
	}
	return false
}

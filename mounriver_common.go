package main

import "strings"

func chipIsRISCVCore(chip *ChipSpec) bool {
	if chip == nil {
		return false
	}
	s := strings.ToLower(chip.Core + " " + chip.Name + " " + chip.Vendor)
	return strings.Contains(s, "risc-v") || strings.Contains(s, "riscv") ||
		strings.Contains(s, "rv32") || strings.Contains(s, "rv64")
}

func projectIsRISCVChip(p *Project) bool {
	if p == nil {
		return false
	}
	return chipIsRISCVCore(ChipByName(p.Chip))
}

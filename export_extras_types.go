package main

import "strings"

// Shared export extras types. Kept separate from export_extras.go so the
// browser main module (which delegates report/device-tree/migration extras to
// the lazy codegen worker) still knows the request/response shapes.

// ExportOptions selects optional report and migration extras that are written
// alongside the primary project target.
type ExportOptions struct {
	PinClockTXT bool `json:"pinClockTXT"`
	PinClockPDF bool `json:"pinClockPDF"`
	DeviceTree  bool `json:"deviceTree"`
	WasmSim     bool `json:"wasmSim"`
	RTThread    bool `json:"rtThread"`
}

// ExportExtraFile is one optional output file (path is relative to the export root / project prefix).
type ExportExtraFile struct {
	Path string
	Data []byte
}

// DefaultExportOptions enables the report files that are safe and useful for
// every export. Migration extras stay opt-in because they generate larger
// secondary project trees.
func DefaultExportOptions() ExportOptions {
	return ExportOptions{
		PinClockTXT: true,
		PinClockPDF: true,
	}
}

// ExportOptionsForProject returns the default options, auto-enabling the
// STM32MP Linux device-tree fragments when the project targets an MPU.
func ExportOptionsForProject(p *Project) ExportOptions {
	opts := DefaultExportOptions()
	opts.DeviceTree = IsSTM32MPProject(p)
	return opts
}

func IsSTM32MPName(name string) bool {
	up := strings.ToUpper(strings.TrimSpace(name))
	return strings.HasPrefix(up, "STM32MP")
}

// IsSTM32MPProject reports whether the project targets an STM32MP series MPU.
func IsSTM32MPProject(p *Project) bool {
	if p == nil {
		return false
	}
	if IsSTM32MPName(p.Chip) {
		return true
	}
	if chip := ChipByName(p.Chip); chip != nil {
		if IsSTM32MPName(chip.Name) || IsSTM32MPName(chip.Family) {
			return true
		}
		if strings.Contains(strings.ToLower(chip.Core), "cortex-a") {
			return true
		}
	}
	return false
}
func projectedImported(p *Project) bool {
	return p.ImportedFrom != "" || len(p.ImportedFiles) > 0 || len(p.ImportedBin) > 0
}


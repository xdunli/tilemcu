//go:build !js

package main

import (
	"debug/elf"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// firmwareSizeReportFromELF parses allocatable sections. Sections with
// SHF_WRITE (such as .data) have both a Flash load image and a RAM runtime
// copy; SHT_NOBITS sections (.bss/.noinit/heap/stack) only consume RAM.
func firmwareSizeReportFromELF(path, chipName string, flashTotal, ramTotal int64) (*FirmwareSizeReport, error) {
	f, err := elf.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	rep := &FirmwareSizeReport{
		File:       path,
		Format:     "elf",
		ChipName:   chipName,
		FlashTotal: flashTotal,
		RAMTotal:   ramTotal,
	}
	seen := map[string]bool{}
	for _, s := range f.Sections {
		if s == nil || s.Size == 0 || s.Flags&elf.SHF_ALLOC == 0 {
			continue
		}
		name := strings.TrimSpace(s.Name)
		if name == "" {
			name = "(unnamed)"
		}
		flash, ram := false, false
		if s.Type == elf.SHT_NOBITS {
			ram = true
		} else {
			flash = true
			if s.Flags&elf.SHF_WRITE != 0 {
				ram = true
			}
		}
		if !flash && !ram {
			continue
		}
		// Linker scripts occasionally emit duplicate zero-sized bookkeeping
		// sections; zero sizes were skipped above and identical same-name
		// sections are extremely rare, but keep them separate if they occur.
		key := fmt.Sprintf("%s@%x", name, s.Addr)
		if seen[key] {
			continue
		}
		seen[key] = true
		rep.Sections = append(rep.Sections, FirmwareSectionUsage{Name: name, Bytes: int64(s.Size), Flash: flash, RAM: ram})
		if flash {
			rep.FlashUsed += int64(s.Size)
		}
		if ram {
			rep.RAMUsed += int64(s.Size)
		}
	}
	if !rep.HasUsage() {
		return nil, fmt.Errorf("ELF 中没有可统计的分配段")
	}
	rep.FlashPercent = firmwareSizePercent(rep.FlashUsed, rep.FlashTotal)
	rep.RAMPercent = firmwareSizePercent(rep.RAMUsed, rep.RAMTotal)
	rep.Warnings = firmwareSizeWarnings(rep)
	sort.SliceStable(rep.Sections, func(i, j int) bool {
		if rep.Sections[i].Bytes != rep.Sections[j].Bytes {
			return rep.Sections[i].Bytes > rep.Sections[j].Bytes
		}
		return rep.Sections[i].Name < rep.Sections[j].Name
	})
	return rep, nil
}

func firmwareSizeWarnings(rep *FirmwareSizeReport) []string {
	if rep == nil {
		return nil
	}
	out := []string{}
	add := func(used, total int64, label string, pct float64) {
		if total <= 0 {
			return
		}
		if used > total {
			out = append(out, fmt.Sprintf("%s 超出芯片容量 %s（已用 %s / %s）", label, firmwareSizeBytes(used-total), firmwareSizeBytes(used), firmwareSizeBytes(total)))
			return
		}
		if pct >= 90 {
			out = append(out, fmt.Sprintf("%s 已使用 %.1f%%，接近芯片上限", label, pct))
		} else if pct >= 75 {
			out = append(out, fmt.Sprintf("%s 已使用 %.1f%%，建议留意剩余空间", label, pct))
		}
	}
	add(rep.FlashUsed, rep.FlashTotal, "Flash", rep.FlashPercent)
	if rep.HasRAM() {
		add(rep.RAMUsed, rep.RAMTotal, "RAM", rep.RAMPercent)
	}
	return out
}

func firmwareSizeReportFromBin(path, chipName string, flashTotal, ramTotal int64) (*FirmwareSizeReport, error) {
	st, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	if st.Size() <= 0 {
		return nil, fmt.Errorf("BIN 文件为空")
	}
	rep := &FirmwareSizeReport{
		File:         path,
		Format:       "bin",
		ChipName:     chipName,
		FlashUsed:    st.Size(),
		FlashTotal:   flashTotal,
		RAMTotal:     ramTotal,
		FlashPercent: firmwareSizePercent(st.Size(), flashTotal),
		Note:         "没有可解析的 ELF，Flash 按 BIN 文件大小估算，未统计 RAM 段",
	}
	rep.Warnings = firmwareSizeWarnings(rep)
	return rep, nil
}

// AnalyzeFirmwareSizeFile analyzes an ELF/.axf file, or falls back to a BIN
// file size when no ELF is available. chipName is used only for capacity and
// percentages; pass "" to report raw sizes.
func AnalyzeFirmwareSizeFile(path, chipName string) (*FirmwareSizeReport, error) {
	path = strings.TrimSpace(path)
	if path == "" {
		return nil, fmt.Errorf("未指定固件文件")
	}
	flashTotal, ramTotal := firmwareChipCapacity(chipName)
	ext := strings.ToLower(filepath.Ext(path))
	if ext == ".bin" {
		return firmwareSizeReportFromBin(path, chipName, flashTotal, ramTotal)
	}
	rep, err := firmwareSizeReportFromELF(path, chipName, flashTotal, ramTotal)
	if err != nil {
		// Keil or vendor projects may leave only a flashable image; still give
		// the user a useful Flash estimate instead of failing outright.
		bin := strings.TrimSuffix(path, filepath.Ext(path)) + ".bin"
		if ext != ".bin" && fileExists(bin) {
			if binRep, binErr := firmwareSizeReportFromBin(bin, chipName, flashTotal, ramTotal); binErr == nil {
				return binRep, nil
			}
		}
		return nil, err
	}
	return rep, nil
}

// AnalyzeCompileResultSize finds the ELF/BIN artifact in a successful compile
// result and returns its Flash/RAM usage report.
func AnalyzeCompileResultSize(res *CompileResult) *FirmwareSizeReport {
	if res == nil || len(res.Firmware) == 0 {
		return nil
	}
	elfPath, binPath := "", ""
	for _, a := range res.Firmware {
		if a.Path == "" {
			continue
		}
		ext := strings.ToLower(filepath.Ext(a.Path))
		kind := strings.ToLower(strings.TrimSpace(a.Kind))
		if elfPath == "" && (kind == "elf" || ext == ".elf" || ext == ".axf" || ext == ".out") {
			elfPath = a.Path
		}
		if binPath == "" && (kind == "bin" || ext == ".bin") {
			binPath = a.Path
		}
	}
	chip := strings.TrimSpace(res.TargetChip)
	if elfPath != "" {
		if rep, err := AnalyzeFirmwareSizeFile(elfPath, chip); err == nil {
			return rep
		}
	}
	if binPath != "" {
		if rep, err := AnalyzeFirmwareSizeFile(binPath, chip); err == nil {
			return rep
		}
	}
	return nil
}

// FindLatestFirmwareELF returns the newest .elf/.axf file in a firmware
// output directory (recursively, in case a toolchain keeps a build/ folder).
func FindLatestFirmwareELF(dir string) string {
	dir = strings.TrimSpace(dir)
	if dir == "" {
		return ""
	}
	var best string
	var bestMod int64
	_ = filepath.WalkDir(dir, func(path string, d os.DirEntry, err error) error {
		if err != nil || d == nil || d.IsDir() {
			return nil
		}
		ext := strings.ToLower(filepath.Ext(path))
		if ext != ".elf" && ext != ".axf" && ext != ".out" {
			return nil
		}
		if info, statErr := d.Info(); statErr == nil {
			if m := info.ModTime().UnixNano(); best == "" || m > bestMod {
				best, bestMod = path, m
			}
		}
		return nil
	})
	return best
}

package main

import (
	"encoding/json"
	"fmt"
	"strings"
)

// FirmwareSectionUsage is one allocatable ELF section's contribution to
// Flash (load image) and/or RAM (runtime writable memory).
type FirmwareSectionUsage struct {
	Name  string `json:"name"`
	Bytes int64  `json:"bytes"`
	Flash bool   `json:"flash"`
	RAM   bool   `json:"ram"`
}

// FirmwareSizeReport summarizes how much Flash and RAM a built firmware uses
// against the active chip's capacity. It is derived directly from the ELF
// section table, so it works without invoking arm-none-eabi-size and also
// covers RISC-V, Keil .axf (ELF) and host builds.
type FirmwareSizeReport struct {
	File         string                 `json:"file,omitempty"`
	Format       string                 `json:"format"` // "elf" or "bin"
	ChipName     string                 `json:"chip,omitempty"`
	FlashUsed    int64                  `json:"flashUsed"`
	RAMUsed      int64                  `json:"ramUsed"`
	FlashTotal   int64                  `json:"flashTotal,omitempty"`
	RAMTotal     int64                  `json:"ramTotal,omitempty"`
	FlashPercent float64                `json:"flashPercent,omitempty"`
	RAMPercent   float64                `json:"ramPercent,omitempty"`
	Sections     []FirmwareSectionUsage `json:"sections,omitempty"`
	Warnings     []string               `json:"warnings,omitempty"`
	Note         string                 `json:"note,omitempty"`
}

// HasUsage reports whether the report has anything meaningful to display.
func (r *FirmwareSizeReport) HasUsage() bool {
	return r != nil && (r.FlashUsed > 0 || r.RAMUsed > 0)
}

// HasRAM reports whether RAM usage could be determined (ELF only).
func (r *FirmwareSizeReport) HasRAM() bool {
	return r != nil && r.Format == "elf"
}

func firmwareSizeBytes(n int64) string {
	if n < 0 {
		n = 0
	}
	if n < 1024 {
		return fmt.Sprintf("%d B", n)
	}
	if n < 1024*1024 {
		return fmt.Sprintf("%.1f KB", float64(n)/1024)
	}
	return fmt.Sprintf("%.2f MB", float64(n)/(1024*1024))
}

func firmwareSizePercent(used, total int64) float64 {
	if total <= 0 {
		return 0
	}
	return float64(used) * 100 / float64(total)
}

func firmwareSizeSeverity(pct float64) string {
	switch {
	case pct > 100:
		return "over"
	case pct >= 90:
		return "danger"
	case pct >= 75:
		return "warn"
	default:
		return "ok"
	}
}

func firmwareChipCapacity(chipName string) (flashBytes, ramBytes int64) {
	chip := ChipByName(chipName)
	if chip == nil {
		return 0, 0
	}
	if chip.FlashKB > 0 {
		flashBytes = int64(chip.FlashKB) * 1024
	}
	if chip.RAMKB > 0 {
		ramBytes = int64(chip.RAMKB) * 1024
	}
	return flashBytes, ramBytes
}

// SummaryLine is a compact one-line Flash/RAM summary for status text, CLI
// output and notifications.
func (r *FirmwareSizeReport) SummaryLine() string {
	if !r.HasUsage() {
		return ""
	}
	parts := []string{}
	flash := "Flash " + firmwareSizeBytes(r.FlashUsed)
	if r.FlashTotal > 0 {
		flash += fmt.Sprintf(" / %s（%.1f%%）", firmwareSizeBytes(r.FlashTotal), r.FlashPercent)
		if r.Format == "bin" {
			flash += "，按 BIN 估算"
		}
	}
	parts = append(parts, flash)
	if r.HasRAM() {
		ram := "RAM " + firmwareSizeBytes(r.RAMUsed)
		if r.RAMTotal > 0 {
			ram += fmt.Sprintf(" / %s（%.1f%%）", firmwareSizeBytes(r.RAMTotal), r.RAMPercent)
		}
		parts = append(parts, ram)
	}
	return strings.Join(parts, " · ")
}

// FormatFirmwareSizeReport renders a multi-line human-readable report used by
// the CLI, the copy button and build summaries.
func FormatFirmwareSizeReport(r *FirmwareSizeReport) string {
	if !r.HasUsage() {
		return "固件体积：暂无可用数据"
	}
	var b strings.Builder
	title := "固件体积"
	if r.ChipName != "" {
		title += "：" + r.ChipName
	}
	b.WriteString(title + "\n")
	if r.File != "" {
		fmt.Fprintf(&b, "文件：%s\n", r.File)
	}
	if r.FlashTotal > 0 {
		remaining := r.FlashTotal - r.FlashUsed
		fmt.Fprintf(&b, "Flash：%s / %s（%.1f%%），剩余 %s\n", firmwareSizeBytes(r.FlashUsed), firmwareSizeBytes(r.FlashTotal), r.FlashPercent, firmwareSizeBytes(remaining))
	} else {
		fmt.Fprintf(&b, "Flash：%s\n", firmwareSizeBytes(r.FlashUsed))
	}
	if r.HasRAM() {
		if r.RAMTotal > 0 {
			remaining := r.RAMTotal - r.RAMUsed
			fmt.Fprintf(&b, "RAM：%s / %s（%.1f%%），剩余 %s\n", firmwareSizeBytes(r.RAMUsed), firmwareSizeBytes(r.RAMTotal), r.RAMPercent, firmwareSizeBytes(remaining))
		} else {
			fmt.Fprintf(&b, "RAM：%s\n", firmwareSizeBytes(r.RAMUsed))
		}
	} else {
		b.WriteString("RAM：未统计（无 ELF 段信息）\n")
	}
	if len(r.Sections) > 0 {
		b.WriteString("主要段：\n")
		limit := len(r.Sections)
		if limit > 8 {
			limit = 8
		}
		for _, s := range r.Sections[:limit] {
			tags := []string{}
			if s.Flash {
				tags = append(tags, "Flash")
			}
			if s.RAM {
				tags = append(tags, "RAM")
			}
			fmt.Fprintf(&b, "  %-18s %10s  [%s]\n", s.Name, firmwareSizeBytes(s.Bytes), strings.Join(tags, "+"))
		}
	}
	for _, w := range r.Warnings {
		b.WriteString("提示：" + w + "\n")
	}
	if strings.TrimSpace(r.Note) != "" {
		b.WriteString("说明：" + r.Note + "\n")
	}
	return strings.TrimRight(b.String(), "\n")
}

// FormatFirmwareSizeJSON is used by CLI --json callers that already hold a
// report; kept here so both size and build outputs share the same shape.
func FormatFirmwareSizeJSON(r *FirmwareSizeReport) string {
	data, err := json.MarshalIndent(r, "", "  ")
	if err != nil {
		return "{}"
	}
	return string(data)
}
